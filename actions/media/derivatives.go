package media

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"strings"

	"go.laravel.com/storage"
)

const (
	ThumbnailMaxWidth  = 245
	ThumbnailMaxHeight = 156
)

// ResponsiveBreakpoint defines a named bounding square for responsive image derivatives (Scenario 23).
type ResponsiveBreakpoint struct {
	Name string
	Size int
}

var DefaultResponsiveBreakpoints = []ResponsiveBreakpoint{
	{Name: "small", Size: 500},
	{Name: "medium", Size: 750},
	{Name: "large", Size: 1000},
}

// DerivativeSpec describes a planned responsive derivative's target bounding-box dimensions and path.
type DerivativeSpec struct {
	Name       string `json:"name"`
	Breakpoint int    `json:"breakpoint"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Path       string `json:"path"`
}

// FitBoundingBox computes aspect-preserving dimensions fitting strictly within maxW x maxH.
func FitBoundingBox(srcW, srcH, maxW, maxH int) (int, int) {
	if srcW <= 0 || srcH <= 0 || maxW <= 0 || maxH <= 0 {
		return 0, 0
	}
	scaleW := float64(maxW) / float64(srcW)
	scaleH := float64(maxH) / float64(srcH)
	scale := math.Min(scaleW, scaleH)
	dstW := int(math.Round(float64(srcW) * scale))
	dstH := int(math.Round(float64(srcH) * scale))
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}
	if dstW > maxW {
		dstW = maxW
	}
	if dstH > maxH {
		dstH = maxH
	}
	return dstW, dstH
}

// ThumbnailPath returns the deterministic storage key for an asset's generated thumbnail derivative.
func ThumbnailPath(assetID, sha string) string {
	prefix := shortSHA(sha)
	if assetID == "" || prefix == "" {
		return ""
	}
	return "media/derivatives/" + assetID + "/" + prefix + "-thumb.png"
}

// ResponsiveDerivativePath returns the deterministic storage key for a named responsive derivative.
func ResponsiveDerivativePath(assetID, sha, name string) string {
	prefix := shortSHA(sha)
	if assetID == "" || prefix == "" || name == "" {
		return ""
	}
	return "media/derivatives/" + assetID + "/" + prefix + "-" + name + ".png"
}

func shortSHA(sha string) string {
	prefix := strings.TrimSpace(sha)
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	return prefix
}

// ResponsiveDerivativeSpecs returns every responsive breakpoint qualified by srcW x srcH (Scenario 23).
// A breakpoint qualifies only when either source dimension is strictly larger than the breakpoint.
func ResponsiveDerivativeSpecs(assetID, sha string, srcW, srcH int) []DerivativeSpec {
	var specs []DerivativeSpec
	for _, bp := range DefaultResponsiveBreakpoints {
		if srcW <= bp.Size && srcH <= bp.Size {
			continue
		}
		w, h := FitBoundingBox(srcW, srcH, bp.Size, bp.Size)
		specs = append(specs, DerivativeSpec{
			Name:       bp.Name,
			Breakpoint: bp.Size,
			Width:      w,
			Height:     h,
			Path:       ResponsiveDerivativePath(assetID, sha, bp.Name),
		})
	}
	return specs
}

func scaleImageToPNG(src image.Image, dstW, dstH int) ([]byte, error) {
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy := bounds.Min.Y + (y*srcH)/dstH
		for x := 0; x < dstW; x++ {
			sx := bounds.Min.X + (x*srcW)/dstW
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// stageDerivatives stages the 245x156 thumbnail and qualifying 500/750/1000 responsive PNGs (Scenario 23).
func stageDerivatives(ctx context.Context, assetID, sha, mimeType string, data []byte) ([]string, error) {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(mimeType)), "image/") || strings.EqualFold(mimeType, "image/svg+xml") {
		return nil, nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil
	}
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()

	disk := storage.From(ctx)
	var staged []string
	cleanup := func() {
		for _, p := range staged {
			_ = disk.Delete(ctx, p)
		}
	}

	if srcW > ThumbnailMaxWidth || srcH > ThumbnailMaxHeight {
		tw, th := FitBoundingBox(srcW, srcH, ThumbnailMaxWidth, ThumbnailMaxHeight)
		if path := ThumbnailPath(assetID, sha); path != "" {
			raw, encErr := scaleImageToPNG(src, tw, th)
			if encErr != nil {
				cleanup()
				return nil, encErr
			}
			if putErr := disk.Put(ctx, path, raw); putErr != nil {
				cleanup()
				return nil, putErr
			}
			staged = append(staged, path)
		}
	}

	for _, spec := range ResponsiveDerivativeSpecs(assetID, sha, srcW, srcH) {
		if spec.Path == "" {
			continue
		}
		raw, encErr := scaleImageToPNG(src, spec.Width, spec.Height)
		if encErr != nil {
			cleanup()
			return nil, encErr
		}
		if putErr := disk.Put(ctx, spec.Path, raw); putErr != nil {
			cleanup()
			return nil, putErr
		}
		staged = append(staged, spec.Path)
	}
	return staged, nil
}

// stageThumbnail kept as thin helper for existing callers.
func stageThumbnail(ctx context.Context, assetID, sha, mimeType string, data []byte) (string, error) {
	staged, err := stageDerivatives(ctx, assetID, sha, mimeType, data)
	if err != nil || len(staged) == 0 {
		return "", err
	}
	return staged[0], nil
}

// deleteAllDerivatives removes the thumbnail and all responsive derivative files for an asset revision.
func deleteAllDerivatives(ctx context.Context, assetID, sha string) {
	if assetID == "" || strings.TrimSpace(sha) == "" {
		return
	}
	disk := storage.From(ctx)
	if p := ThumbnailPath(assetID, sha); p != "" {
		_ = disk.Delete(ctx, p)
	}
	for _, bp := range DefaultResponsiveBreakpoints {
		if p := ResponsiveDerivativePath(assetID, sha, bp.Name); p != "" {
			_ = disk.Delete(ctx, p)
		}
	}
}
