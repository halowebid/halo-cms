package media

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"strings"

	"go.laravel.com/storage"
)

const maxThumbnailEdge = 240

// ThumbnailPath returns the deterministic storage key for an asset's generated thumbnail derivative.
func ThumbnailPath(assetID, sha string) string {
	prefix := strings.TrimSpace(sha)
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	if assetID == "" || prefix == "" {
		return ""
	}
	return "media/derivatives/" + assetID + "/" + prefix + "-thumb.png"
}

// buildThumbnailPNG downscales raster images exceeding maxThumbnailEdge using Go's stdlib image package.
// Small icons (<= maxThumbnailEdge on both sides) return nil so no redundant derivative is stored (M05 / Case 23).
func buildThumbnailPNG(data []byte, mimeType string) ([]byte, bool, error) {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(mimeType)), "image/") || strings.EqualFold(mimeType, "image/svg+xml") {
		return nil, false, nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false, nil
	}
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= maxThumbnailEdge && srcH <= maxThumbnailEdge {
		return nil, false, nil
	}
	dstW := maxThumbnailEdge
	dstH := (srcH * maxThumbnailEdge) / srcW
	if srcH > srcW {
		dstH = maxThumbnailEdge
		dstW = (srcW * maxThumbnailEdge) / srcH
	}
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}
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
		return nil, false, err
	}
	return out.Bytes(), true, nil
}

func stageThumbnail(ctx context.Context, assetID, sha, mimeType string, data []byte) (string, error) {
	thumbBytes, needed, err := buildThumbnailPNG(data, mimeType)
	if err != nil || !needed {
		return "", err
	}
	path := ThumbnailPath(assetID, sha)
	if path == "" {
		return "", nil
	}
	if err := storage.From(ctx).Put(ctx, path, thumbBytes); err != nil {
		return "", err
	}
	return path, nil
}
