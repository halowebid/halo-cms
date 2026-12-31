package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"
)

type URLIngestInput struct {
	URL          string
	Name         string
	AltText      string
	Caption      string
	FolderID     string
	Actor        string
	AllowedHosts []string
	AllowPrivate bool
	MaxBytes     int64
	HTTPClient   *http.Client
}

func validateAssetName(name string) error {
	if name == "" {
		return nil
	}
	if len(name) > 255 {
		return &models.ValidationError{
			Message: "Asset name must be 255 characters or fewer.",
			Fields:  map[string][]string{"name": {"Keep asset names within 255 characters."}},
		}
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return &models.ValidationError{
			Message: "Asset name contains invalid path characters.",
			Fields:  map[string][]string{"name": {"Do not include slashes or relative path segments in asset names."}},
		}
	}
	for _, r := range name {
		if r < 32 || r == 127 {
			return &models.ValidationError{
				Message: "Asset name contains control characters.",
				Fields:  map[string][]string{"name": {"Remove control characters from the asset name."}},
			}
		}
	}
	return nil
}

func isPrivateOrLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func validateIngestURL(rawURL string, allowedHosts []string, allowPrivate bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return nil, &models.ValidationError{
			Message: "Enter a valid HTTP or HTTPS media URL.",
			Fields:  map[string][]string{"url": {"Provide a valid http:// or https:// URL."}},
		}
	}
	host := strings.ToLower(parsed.Hostname())

	if len(allowedHosts) == 0 {
		if envHosts := strings.TrimSpace(os.Getenv("HALO_MEDIA_ALLOWED_HOSTS")); envHosts != "" {
			for _, h := range strings.Split(envHosts, ",") {
				if trimmed := strings.ToLower(strings.TrimSpace(h)); trimmed != "" {
					allowedHosts = append(allowedHosts, trimmed)
				}
			}
		}
	}

	if len(allowedHosts) > 0 {
		matched := false
		for _, allowed := range allowedHosts {
			a := strings.ToLower(strings.TrimSpace(allowed))
			if a == "" {
				continue
			}
			if host == a || strings.HasSuffix(host, "."+a) {
				matched = true
				break
			}
		}
		if !matched {
			return nil, &models.ValidationError{
				Message: "Media URL host is not on the approved allowlist.",
				Fields:  map[string][]string{"url": {"This host is not approved for URL media ingest."}},
			}
		}
	} else if !allowPrivate && isPrivateOrLoopbackHost(host) {
		return nil, &models.ValidationError{
			Message: "Private or loopback media URLs are blocked unless explicitly approved.",
			Fields:  map[string][]string{"url": {"Private or loopback hosts are not allowed."}},
		}
	}
	return parsed, nil
}

func inspectRawBytes(data []byte, maxBytes int64) (inspectedUpload, error) {
	if maxBytes <= 0 || maxBytes > MaxUploadBytes {
		maxBytes = MaxUploadBytes
	}
	if len(data) == 0 {
		return inspectedUpload{}, &models.ValidationError{
			Message: "Downloaded file is empty (0 bytes).",
			Fields:  map[string][]string{"url": {"The remote file is empty."}},
		}
	}
	if int64(len(data)) > maxBytes {
		return inspectedUpload{}, &models.ValidationError{
			Message: "File exceeds the maximum upload size limit.",
			Fields:  map[string][]string{"url": {"The remote file exceeds the allowed size limit."}},
		}
	}
	mimeType := normalizeDetectedMime(http.DetectContentType(data))
	ext, allowed := allowedMimeExtensions[mimeType]
	if !allowed {
		return inspectedUpload{}, &models.ValidationError{
			Message: "Unsupported file type: " + mimeType + ".",
			Fields:  map[string][]string{"url": {"Unsupported file type: " + mimeType + "."}},
		}
	}
	sum := sha256.Sum256(data)
	result := inspectedUpload{
		data:     data,
		mimeType: mimeType,
		ext:      ext,
		sha256:   hex.EncodeToString(sum[:]),
	}
	if IsImageMime(mimeType) && mimeType != "image/webp" {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return inspectedUpload{}, &models.ValidationError{
				Message: "Image file could not be decoded.",
				Fields:  map[string][]string{"url": {"Image file is corrupt or unreadable."}},
			}
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageEdge || cfg.Height > maxImageEdge || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
			return inspectedUpload{}, &models.ValidationError{
				Message: "Image dimensions exceed allowed limits.",
				Fields:  map[string][]string{"url": {"Image dimensions exceed allowed limits."}},
			}
		}
		result.width = cfg.Width
		result.height = cfg.Height
	}
	return result, nil
}

// IngestFromURL fetches a remote file from an approved URL, validates bytes/MIME/dimensions/name,
// stages object storage and thumbnail atomically, and rolls back any stored object on DB error (M01).
func IngestFromURL(ctx context.Context, input URLIngestInput) (models.MediaAsset, error) {
	if err := validateAssetName(strings.TrimSpace(input.Name)); err != nil {
		return models.MediaAsset{}, err
	}
	parsed, err := validateIngestURL(input.URL, input.AllowedHosts, input.AllowPrivate)
	if err != nil {
		return models.MediaAsset{}, err
	}
	folderID := strings.TrimSpace(input.FolderID)
	if folderID != "" {
		exists, err := db.Table("media_folders").WhereEq("id", folderID).Exists(ctx)
		if err != nil {
			return models.MediaAsset{}, err
		}
		if !exists {
			return models.MediaAsset{}, &models.ValidationError{
				Message: "Selected folder was not found.",
				Fields:  map[string][]string{"folderId": {"Selected folder does not exist."}},
			}
		}
	}

	maxBytes := input.MaxBytes
	if maxBytes <= 0 || maxBytes > MaxUploadBytes {
		maxBytes = MaxUploadBytes
	}

	var httpClient *http.Client
	if input.HTTPClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	} else {
		cloned := *input.HTTPClient
		httpClient = &cloned
	}
	origCheckRedirect := httpClient.CheckRedirect
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return invalid("Too many redirects while fetching media URL.")
		}
		if _, vErr := validateIngestURL(req.URL.String(), input.AllowedHosts, input.AllowPrivate); vErr != nil {
			return vErr
		}
		if origCheckRedirect != nil {
			return origCheckRedirect(req, via)
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return models.MediaAsset{}, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return models.MediaAsset{}, &models.ValidationError{
			Message: "Unable to fetch media from the provided URL.",
			Fields:  map[string][]string{"url": {"Remote media fetch failed."}},
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return models.MediaAsset{}, &models.ValidationError{
			Message: "Remote media URL returned a non-success HTTP status.",
			Fields:  map[string][]string{"url": {"Remote server returned an error response."}},
		}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return models.MediaAsset{}, err
	}
	inspected, err := inspectRawBytes(data, maxBytes)
	if err != nil {
		return models.MediaAsset{}, err
	}

	id, err := nanoid.New()
	if err != nil {
		return models.MediaAsset{}, err
	}
	objectKey, err := nanoid.New()
	if err != nil {
		return models.MediaAsset{}, err
	}
	storagePath := "media/" + objectKey + "." + inspected.ext
	disk := storage.From(ctx)
	if err := disk.Put(ctx, storagePath, inspected.data); err != nil {
		return models.MediaAsset{}, err
	}
	thumbPath, err := stageThumbnail(ctx, id, inspected.sha256, inspected.mimeType, inspected.data)
	if err != nil {
		_ = disk.Delete(ctx, storagePath)
		return models.MediaAsset{}, err
	}

	baseName := path.Base(parsed.Path)
	if baseName == "" || baseName == "." || baseName == "/" {
		baseName = objectKey + "." + inspected.ext
	}
	filename := filepath.Base(baseName)
	if len(filename) > 255 {
		filename = filename[:255]
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = defaultDisplayName(filename)
	}

	now := date.Now(ctx).UTC()
	err = db.Table("media_assets").Insert(ctx, db.Values{
		"id":           id,
		"folder_id":    folderID,
		"name":         name,
		"filename":     filename,
		"storage_path": storagePath,
		"mime_type":    inspected.mimeType,
		"size_bytes":   int64(len(inspected.data)),
		"sha256":       inspected.sha256,
		"width":        inspected.width,
		"height":       inspected.height,
		"alt_text":     strings.TrimSpace(input.AltText),
		"caption":      strings.TrimSpace(input.Caption),
		"creator":      strings.TrimSpace(input.Actor),
		"created_at":   now,
		"updated_at":   now,
	})
	if err != nil {
		_ = disk.Delete(ctx, storagePath)
		if thumbPath != "" {
			_ = disk.Delete(ctx, thumbPath)
		}
		return models.MediaAsset{}, err
	}
	return GetAsset(ctx, id)
}

// MoveFolder relocates a media folder under newParentID ("" for root) while rejecting unknown
// parents, self-parenting, ancestor cycles, and case-insensitive sibling collisions (M02).
func MoveFolder(ctx context.Context, folderID, newParentID string) (models.MediaFolder, error) {
	folderID = strings.TrimSpace(folderID)
	newParentID = strings.TrimSpace(newParentID)
	if folderID == "" {
		return models.MediaFolder{}, models.ErrNotFound
	}
	if folderID == newParentID {
		return models.MediaFolder{}, &models.ValidationError{
			Message: "A folder cannot be moved into itself.",
			Fields:  map[string][]string{"parentId": {"Choose a different parent folder."}},
		}
	}

	var moved models.MediaFolder
	err := db.Transaction(ctx, func(ctx context.Context) error {
		folders, err := db.Table("media_folders").
			Select("id", "name", "parent_id").
			Get[models.MediaFolder](ctx)
		if err != nil {
			return err
		}
		byID := make(map[string]models.MediaFolder, len(folders))
		for _, f := range folders {
			byID[f.ID] = f
		}
		target, ok := byID[folderID]
		if !ok {
			return models.ErrNotFound
		}
		if newParentID != "" {
			if _, ok := byID[newParentID]; !ok {
				return &models.ValidationError{
					Message: "Destination parent folder was not found.",
					Fields:  map[string][]string{"parentId": {"Choose an existing parent folder."}},
				}
			}
			// Walk upward from newParentID to detect cycles (moving a parent into its own descendant).
			cursor := newParentID
			visited := map[string]bool{}
			for cursor != "" {
				if cursor == folderID {
					return &models.ValidationError{
						Message: "A folder cannot be moved into one of its own descendants.",
						Fields:  map[string][]string{"parentId": {"Destination folder is a descendant of the folder being moved."}},
					}
				}
				if visited[cursor] {
					break
				}
				visited[cursor] = true
				cursor = byID[cursor].ParentID
			}
		}
		// Reject case-insensitive sibling collision in the destination parent.
		for _, sibling := range folders {
			if sibling.ID != folderID && sibling.ParentID == newParentID && strings.EqualFold(sibling.Name, target.Name) {
				return &models.ValidationError{
					Message: "A folder with this name already exists in the destination.",
					Fields:  map[string][]string{"name": {"Choose a unique folder name in the destination parent."}},
				}
			}
		}
		if _, err := db.Table("media_folders").WhereEq("id", folderID).Update(ctx, db.Values{
			"parent_id":  newParentID,
			"updated_at": date.Now(ctx).UTC(),
		}); err != nil {
			return err
		}
		target.ParentID = newParentID
		moved = target
		return nil
	})
	if err != nil {
		return models.MediaFolder{}, err
	}
	return moved, nil
}
