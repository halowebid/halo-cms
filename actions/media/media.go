package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path/filepath"
	"strings"

	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

const (
	MaxUploadBytes = 16 << 20 // 16 MiB
	maxImageEdge   = 16000
	maxImagePixels = 64_000_000
)

var allowedMimeExtensions = map[string]string{
	"image/png":        "png",
	"image/jpeg":       "jpg",
	"image/gif":        "gif",
	"image/webp":       "webp",
	"application/pdf":  "pdf",
	"text/plain":       "txt",
	"text/csv":         "csv",
	"application/json": "json",
	"application/zip":  "zip",
}

func invalid(message string) error { return fmt.Errorf("%w: %s", models.ErrInvalid, message) }

func IsImageMime(mimeType string) bool {
	return mimeType == "image/png" || mimeType == "image/jpeg" || mimeType == "image/gif" || mimeType == "image/webp"
}

func hydrateAsset(asset models.MediaAsset) models.MediaAsset {
	asset.URL = "/dashboard/media/assets/" + asset.ID + "/file"
	asset.IsImage = IsImageMime(asset.MimeType)
	return asset
}

func ListFolders(ctx context.Context) ([]models.MediaFolder, error) {
	folders, err := db.Table("media_folders").
		Select("id", "name", "parent_id").
		OrderBy("name").OrderBy("id").
		Get[models.MediaFolder](ctx)
	if err != nil {
		return nil, err
	}
	if folders == nil {
		return []models.MediaFolder{}, nil
	}
	return folders, nil
}

func ListVisibleFolders(ctx context.Context, scope models.AccessScope) ([]models.MediaFolder, error) {
	folders, err := ListFolders(ctx)
	if err != nil || !scope.OwnContentOnly {
		return folders, err
	}
	if scope.Actor == "" {
		return []models.MediaFolder{}, nil
	}
	rows, err := db.Table("media_assets").Select("folder_id").WhereEq("creator", scope.Actor).Get[struct {
		FolderID string `db:"folder_id"`
	}](ctx)
	if err != nil {
		return nil, err
	}
	parents := make(map[string]string, len(folders))
	for _, folder := range folders {
		parents[folder.ID] = folder.ParentID
	}
	visible := map[string]bool{}
	for _, row := range rows {
		for id := row.FolderID; id != "" && !visible[id]; id = parents[id] {
			visible[id] = true
		}
	}
	result := make([]models.MediaFolder, 0, len(folders))
	for _, folder := range folders {
		if visible[folder.ID] {
			result = append(result, folder)
		}
	}
	return result, nil
}

func AuthorizeAsset(ctx context.Context, scope models.AccessScope, assetID string) error {
	asset, err := GetAsset(ctx, assetID)
	if err != nil {
		return err
	}
	if scope.OwnContentOnly && (scope.Actor == "" || asset.Creator != scope.Actor) {
		return models.ErrForbidden
	}
	return nil
}

func CreateFolder(ctx context.Context, name, parentID string) (models.MediaFolder, error) {
	name = strings.TrimSpace(name)
	parentID = strings.TrimSpace(parentID)
	if name == "" || len(name) > 120 {
		return models.MediaFolder{}, invalid("Folder name is required and must be at most 120 characters.")
	}
	if parentID != "" {
		exists, err := db.Table("media_folders").WhereEq("id", parentID).Exists(ctx)
		if err != nil {
			return models.MediaFolder{}, err
		}
		if !exists {
			return models.MediaFolder{}, invalid("Parent folder was not found.")
		}
	}
	id, err := nanoid.New()
	if err != nil {
		return models.MediaFolder{}, err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("media_folders").Insert(ctx, db.Values{
		"id":         id,
		"name":       name,
		"parent_id":  parentID,
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		return models.MediaFolder{}, err
	}
	return models.MediaFolder{ID: id, Name: name, ParentID: parentID}, nil
}

func DeleteFolder(ctx context.Context, folderID string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		exists, err := db.Table("media_folders").WhereEq("id", folderID).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return models.ErrNotFound
		}
		now := date.Now(ctx).UTC()
		if _, err := db.Table("media_assets").WhereEq("folder_id", folderID).Update(ctx, db.Values{"folder_id": "", "updated_at": now}); err != nil {
			return err
		}
		if _, err := db.Table("media_folders").WhereEq("parent_id", folderID).Update(ctx, db.Values{"parent_id": "", "updated_at": now}); err != nil {
			return err
		}
		_, err = db.Table("media_folders").WhereEq("id", folderID).Delete(ctx)
		return err
	})
}

// DeleteFolderRecursive validates authorization and publication locks across the ENTIRE subtree
// before deleting any asset or folder (Scenario 24).
func DeleteFolderRecursive(ctx context.Context, scope models.AccessScope, folderID string) (int, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return 0, models.ErrForbidden
	}
	var deletedPaths []struct{ path, id, sha string }
	var deletedCount int

	err := db.Transaction(ctx, func(ctx context.Context) error {
		exists, err := db.Table("media_folders").WhereEq("id", folderID).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return models.ErrNotFound
		}
		allFolders, err := db.Table("media_folders").Select("id", "parent_id").Get[struct {
			ID       string `db:"id"`
			ParentID string `db:"parent_id"`
		}](ctx)
		if err != nil {
			return err
		}
		children := map[string][]string{}
		for _, f := range allFolders {
			children[f.ParentID] = append(children[f.ParentID], f.ID)
		}
		subtreeFolderIDs := []string{folderID}
		for i := 0; i < len(subtreeFolderIDs); i++ {
			cur := subtreeFolderIDs[i]
			subtreeFolderIDs = append(subtreeFolderIDs, children[cur]...)
		}

		assets, err := db.Table("media_assets").
			Select("id", "storage_path", "sha256", "creator").
			WhereIn("folder_id", subtreeFolderIDs).
			Get[struct {
			ID          string `db:"id"`
			StoragePath string `db:"storage_path"`
			SHA256      string `db:"sha256"`
			Creator     string `db:"creator"`
		}](ctx)
		if err != nil {
			return err
		}

		// Pre-authorize EVERY asset in the entire subtree before deleting anything (Scenario 24).
		for _, a := range assets {
			if scope.OwnContentOnly && a.Creator != scope.Actor {
				return models.ErrForbidden
			}
			if err := protectPublishedAsset(ctx, a.ID); err != nil {
				return err
			}
		}

		if len(assets) > 0 {
			assetIDs := make([]string, 0, len(assets))
			for _, a := range assets {
				assetIDs = append(assetIDs, a.ID)
				deletedPaths = append(deletedPaths, struct{ path, id, sha string }{path: a.StoragePath, id: a.ID, sha: a.SHA256})
			}
			if _, err := db.Table("cms_media_ai_jobs").WhereIn("asset_id", assetIDs).Delete(ctx); err != nil {
				return err
			}
			if _, err := db.Table("revision_media_references").WhereIn("asset_id", assetIDs).Delete(ctx); err != nil {
				return err
			}
			if _, err := db.Table("media_assets").WhereIn("id", assetIDs).Delete(ctx); err != nil {
				return err
			}
			deletedCount = len(assets)
		}

		// Delete folders bottom-up so parent references clear cleanly.
		for i := len(subtreeFolderIDs) - 1; i >= 0; i-- {
			if _, err := db.Table("media_folders").WhereEq("id", subtreeFolderIDs[i]).Delete(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	disk := storage.From(ctx)
	for _, item := range deletedPaths {
		if item.path != "" {
			_ = disk.Delete(ctx, item.path)
		}
		deleteAllDerivatives(ctx, item.id, item.sha)
	}
	return deletedCount, nil
}

func ListAssets(ctx context.Context, folderID, search, kind string) ([]models.MediaAsset, error) {
	return listAssets(ctx, folderID, search, kind, nil)
}

func ListVisibleAssets(ctx context.Context, scope models.AccessScope, folderID, search, kind string) ([]models.MediaAsset, error) {
	return listAssets(ctx, folderID, search, kind, &scope)
}

func listAssets(ctx context.Context, folderID, search, kind string, scope *models.AccessScope) ([]models.MediaAsset, error) {
	query := db.Table("media_assets").Select(
		"id", "folder_id", "name", "filename", "storage_path", "mime_type",
		"size_bytes", "sha256", "width", "height", "alt_text", "caption", "creator",
	)
	if scope != nil && scope.OwnContentOnly {
		if scope.Actor == "" {
			return []models.MediaAsset{}, nil
		}
		query = query.WhereEq("creator", scope.Actor)
	}
	if folderID != "" {
		query = query.WhereEq("folder_id", folderID)
	}
	if search != "" {
		query = query.Where("name", "like", "%"+search+"%")
	}
	if kind == "image" {
		query = query.Where("mime_type", "like", "image/%")
	} else if kind == "file" {
		query = query.Where("mime_type", "not like", "image/%")
	}
	rows, err := query.OrderByDesc("created_at").OrderByDesc("id").Limit(100).Get[models.MediaAsset](ctx)
	if err != nil {
		return nil, err
	}
	counts, err := activeReferenceCounts(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]models.MediaAsset, 0, len(rows))
	for _, row := range rows {
		asset := hydrateAsset(row)
		asset.ReferenceCount = counts[asset.ID]
		result = append(result, asset)
	}
	return result, nil
}

type assetRefRow struct {
	AssetID          string `db:"asset_id"`
	SourceDocumentID string `db:"source_document_id"`
}

func activeReferenceCounts(ctx context.Context) (map[string]int, error) {
	rows, err := db.Table("revision_media_references").
		Join("document_variants", "document_variants.draft_id", "=", "revision_media_references.revision_id").
		Join("documents", "documents.id", "=", "revision_media_references.source_document_id").
		WhereEq("documents.status", "draft").
		Select("revision_media_references.asset_id", "revision_media_references.source_document_id").
		Get[assetRefRow](ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	counts := map[string]int{}
	for _, row := range rows {
		key := row.AssetID + ":" + row.SourceDocumentID
		if seen[key] {
			continue
		}
		seen[key] = true
		counts[row.AssetID]++
	}
	return counts, nil
}

func GetAsset(ctx context.Context, assetID string) (models.MediaAsset, error) {
	row, err := db.Table("media_assets").
		Select("id", "folder_id", "name", "filename", "storage_path", "mime_type", "size_bytes", "sha256", "width", "height", "alt_text", "caption", "creator").
		WhereEq("id", assetID).
		First[models.MediaAsset](ctx)
	if db.IsNotFound(err) {
		return models.MediaAsset{}, models.ErrNotFound
	}
	if err != nil {
		return models.MediaAsset{}, err
	}
	return hydrateAsset(row), nil
}

type inspectedUpload struct {
	data     []byte
	mimeType string
	ext      string
	sha256   string
	width    int
	height   int
}

func inspectUpload(upload *web.Upload) (inspectedUpload, error) {
	if upload == nil {
		return inspectedUpload{}, invalid("Choose a file to upload.")
	}
	if upload.Size <= 0 {
		return inspectedUpload{}, invalid("Uploaded file is empty.")
	}
	if upload.Size > MaxUploadBytes {
		return inspectedUpload{}, invalid("Uploaded file exceeds the 16 MiB limit.")
	}
	mimeType := normalizeDetectedMime(upload.ContentType())
	ext, allowed := allowedMimeExtensions[mimeType]
	if !allowed {
		return inspectedUpload{}, invalid("Unsupported file type: " + mimeType + ".")
	}
	f, err := upload.Open()
	if err != nil {
		return inspectedUpload{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxUploadBytes+1))
	if err != nil {
		return inspectedUpload{}, err
	}
	if len(data) == 0 || int64(len(data)) > MaxUploadBytes {
		return inspectedUpload{}, invalid("Uploaded file size is invalid.")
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
			return inspectedUpload{}, invalid("Image file could not be decoded.")
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageEdge || cfg.Height > maxImageEdge || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
			return inspectedUpload{}, invalid("Image dimensions exceed allowed limits.")
		}
		result.width = cfg.Width
		result.height = cfg.Height
	}
	return result, nil
}

func normalizeDetectedMime(raw string) string {
	mimeType, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), ";")
	return strings.TrimSpace(mimeType)
}

func defaultDisplayName(filename string) string {
	base := filepath.Base(strings.TrimSpace(filename))
	ext := filepath.Ext(base)
	stem := strings.TrimSpace(strings.TrimSuffix(base, ext))
	if stem == "" {
		return "Untitled asset"
	}
	if len(stem) > 255 {
		return stem[:255]
	}
	return stem
}

type UploadInput struct {
	File     *web.Upload
	Name     string
	AltText  string
	Caption  string
	FolderID string
	Actor    string
}

func UploadAsset(ctx context.Context, input UploadInput) (models.MediaAsset, error) {
	inspected, err := inspectUpload(input.File)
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
			return models.MediaAsset{}, invalid("Selected folder was not found.")
		}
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
	stagedDerivs, err := stageDerivatives(ctx, id, inspected.sha256, inspected.mimeType, inspected.data)
	if err != nil {
		_ = disk.Delete(ctx, storagePath)
		return models.MediaAsset{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = defaultDisplayName(input.File.Name)
	}
	if len(name) > 255 {
		name = name[:255]
	}
	filename := filepath.Base(strings.TrimSpace(input.File.Name))
	if filename == "" || filename == "." {
		filename = objectKey + "." + inspected.ext
	}
	if len(filename) > 255 {
		filename = filename[:255]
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
		"creator":      input.Actor,
		"created_at":   now,
		"updated_at":   now,
	})
	if err != nil {
		_ = disk.Delete(ctx, storagePath)
		for _, dp := range stagedDerivs {
			_ = disk.Delete(ctx, dp)
		}
		return models.MediaAsset{}, err
	}
	return GetAsset(ctx, id)
}

type UpdateMetadataInput struct {
	Name     string
	AltText  string
	Caption  string
	FolderID string
}

func UpdateMetadata(ctx context.Context, assetID string, input UpdateMetadataInput) (models.MediaAsset, error) {
	if _, err := GetAsset(ctx, assetID); err != nil {
		return models.MediaAsset{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 255 {
		return models.MediaAsset{}, invalid("Asset name is required and must be at most 255 characters.")
	}
	folderID := strings.TrimSpace(input.FolderID)
	if folderID != "" {
		exists, err := db.Table("media_folders").WhereEq("id", folderID).Exists(ctx)
		if err != nil {
			return models.MediaAsset{}, err
		}
		if !exists {
			return models.MediaAsset{}, invalid("Selected folder was not found.")
		}
	}
	_, err := db.Table("media_assets").WhereEq("id", assetID).Update(ctx, db.Values{
		"name":       name,
		"alt_text":   strings.TrimSpace(input.AltText),
		"caption":    strings.TrimSpace(input.Caption),
		"folder_id":  folderID,
		"updated_at": date.Now(ctx).UTC(),
	})
	if err != nil {
		return models.MediaAsset{}, err
	}
	return GetAsset(ctx, assetID)
}

func lockAsset(ctx context.Context, id string) (models.MediaAsset, error) {
	asset, err := db.Table("media_assets").Select("id", "storage_path", "size_bytes", "sha256").
		WhereEq("id", id).LockForUpdate().First[models.MediaAsset](ctx)
	if db.IsNotFound(err) {
		return models.MediaAsset{}, models.ErrNotFound
	}
	return asset, err
}

// Hold the asset lock until the published revision pointer commits.
func VerifyForPublication(ctx context.Context, id, expectedHash string) error {
	asset, err := lockAsset(ctx, id)
	if err == models.ErrNotFound {
		return invalid("A media asset was deleted. Review the draft before publishing.")
	}
	if err != nil {
		return err
	}
	if asset.SHA256 != expectedHash {
		return invalid("A media asset changed. Review the draft before publishing.")
	}
	_, matches, err := verifyFile(ctx, asset.StoragePath, asset.SizeBytes, asset.SHA256)
	if err != nil {
		return err
	}
	if !matches {
		return invalid("A media file is missing or damaged. Restore it before publishing.")
	}
	return nil
}

func ReplaceFile(ctx context.Context, assetID string, file *web.Upload) (models.MediaAsset, error) {
	inspected, err := inspectUpload(file)
	if err != nil {
		return models.MediaAsset{}, err
	}
	objectKey, err := nanoid.New()
	if err != nil {
		return models.MediaAsset{}, err
	}
	newPath := "media/" + objectKey + "." + inspected.ext
	disk := storage.From(ctx)
	if err := disk.Put(ctx, newPath, inspected.data); err != nil {
		return models.MediaAsset{}, err
	}
	newDerivs, err := stageDerivatives(ctx, assetID, inspected.sha256, inspected.mimeType, inspected.data)
	if err != nil {
		_ = disk.Delete(ctx, newPath)
		return models.MediaAsset{}, err
	}
	filename := filepath.Base(strings.TrimSpace(file.Name))
	if filename == "" || filename == "." {
		filename = objectKey + "." + inspected.ext
	}
	if len(filename) > 255 {
		filename = filename[:255]
	}
	var oldPath, oldSHA string
	err = db.Transaction(ctx, func(ctx context.Context) error {
		existing, err := lockAsset(ctx, assetID)
		if err != nil {
			return err
		}
		if err := protectPublishedAsset(ctx, assetID); err != nil {
			return err
		}
		oldPath = existing.StoragePath
		oldSHA = existing.SHA256
		_, err = db.Table("media_assets").WhereEq("id", assetID).Update(ctx, db.Values{
			"filename":     filename,
			"storage_path": newPath,
			"mime_type":    inspected.mimeType,
			"size_bytes":   int64(len(inspected.data)),
			"sha256":       inspected.sha256,
			"width":        inspected.width,
			"height":       inspected.height,
			"updated_at":   date.Now(ctx).UTC(),
		})
		return err
	})
	if err != nil {
		_ = disk.Delete(ctx, newPath)
		for _, dp := range newDerivs {
			_ = disk.Delete(ctx, dp)
		}
		return models.MediaAsset{}, err
	}
	if oldPath != "" && oldPath != newPath {
		_ = disk.Delete(ctx, oldPath)
	}
	// Remove obsolete thumbnail and responsive derivatives after switching references (M05 / Case 23).
	if oldSHA != "" && oldSHA != inspected.sha256 {
		deleteAllDerivatives(ctx, assetID, oldSHA)
	}
	return GetAsset(ctx, assetID)
}

func protectPublishedAsset(ctx context.Context, assetID string) error {
	exists, err := db.Table("revision_media_references").
		Join("document_variants", "document_variants.published_id", "=", "revision_media_references.revision_id").
		WhereEq("revision_media_references.asset_id", assetID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		return invalid("Media used by published content cannot be replaced or deleted.")
	}
	return nil
}

func DeleteAsset(ctx context.Context, assetID string) error {
	var oldPath, oldSHA string
	err := db.Transaction(ctx, func(ctx context.Context) error {
		existing, err := lockAsset(ctx, assetID)
		if err != nil {
			return err
		}
		if err := protectPublishedAsset(ctx, assetID); err != nil {
			return err
		}
		if _, err := db.Table("cms_media_ai_jobs").WhereEq("asset_id", assetID).Delete(ctx); err != nil {
			return err
		}
		if _, err := db.Table("revision_media_references").WhereEq("asset_id", assetID).Delete(ctx); err != nil {
			return err
		}
		count, err := db.Table("media_assets").WhereEq("id", assetID).Delete(ctx)
		if err != nil {
			return err
		}
		if count == 0 {
			return models.ErrNotFound
		}
		oldPath = existing.StoragePath
		oldSHA = existing.SHA256
		return nil
	})
	if err != nil {
		return err
	}
	if oldPath != "" {
		_ = storage.From(ctx).Delete(ctx, oldPath)
	}
	if oldSHA != "" {
		deleteAllDerivatives(ctx, assetID, oldSHA)
	}
	return nil
}

// DeleteAssets atomically deletes multiple media assets if none are referenced by published content (U16).
func DeleteAssets(ctx context.Context, assetIDs []string) error {
	seen := make(map[string]bool, len(assetIDs))
	unique := make([]string, 0, len(assetIDs))
	for _, raw := range assetIDs {
		id := strings.TrimSpace(raw)
		if id != "" && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return invalid("Select at least one media asset to delete.")
	}
	type cleanupTarget struct {
		id   string
		path string
		sha  string
	}
	var cleanups []cleanupTarget
	err := db.Transaction(ctx, func(ctx context.Context) error {
		for _, id := range unique {
			existing, err := lockAsset(ctx, id)
			if err != nil {
				return err
			}
			if err := protectPublishedAsset(ctx, id); err != nil {
				return err
			}
			cleanups = append(cleanups, cleanupTarget{id: id, path: existing.StoragePath, sha: existing.SHA256})
		}
		for _, item := range cleanups {
			if _, err := db.Table("cms_media_ai_jobs").WhereEq("asset_id", item.id).Delete(ctx); err != nil {
				return err
			}
			if _, err := db.Table("revision_media_references").WhereEq("asset_id", item.id).Delete(ctx); err != nil {
				return err
			}
			if _, err := db.Table("media_assets").WhereEq("id", item.id).Delete(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	disk := storage.From(ctx)
	for _, item := range cleanups {
		if item.path != "" {
			_ = disk.Delete(ctx, item.path)
		}
		if item.sha != "" {
			deleteAllDerivatives(ctx, item.id, item.sha)
		}
	}
	return nil
}
