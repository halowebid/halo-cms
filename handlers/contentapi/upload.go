package contentapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/halowebid/halo-cms/actions/entries"
	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type apiUploadForm struct {
	Files   *web.Upload `json:"files"`
	File    *web.Upload `json:"file"`
	Name    string      `json:"name"`
	AltText string      `json:"altText"`
	Caption string      `json:"caption"`
}

func (f *apiUploadForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.AltText, rule.Max(500)),
		rule.Field(&f.Caption, rule.Max(1000)),
	)
}

func requireMediaToken(r *web.Request, write bool) (*models.APIToken, *web.Response) {
	caller, denied := resolveDeliveryCaller(r)
	if denied != nil {
		return nil, denied
	}
	if caller.Anonymous || caller.Token == nil {
		return nil, apiError(http.StatusUnauthorized, "UnauthorizedError", "Bearer API token is required.", nil)
	}
	if write {
		if !slices.Contains(caller.Token.Scopes, "media:write") && !slices.Contains(caller.Token.Scopes, "content:write") {
			return nil, apiError(http.StatusForbidden, "ForbiddenError", "Token lacks media:write or content:write scope.", nil)
		}
	} else {
		if !slices.Contains(caller.Token.Scopes, "media:read") &&
			!slices.Contains(caller.Token.Scopes, "media:write") &&
			!slices.Contains(caller.Token.Scopes, "content:read") &&
			!slices.Contains(caller.Token.Scopes, "content:write") {
			return nil, apiError(http.StatusForbidden, "ForbiddenError", "Token lacks media:read scope.", nil)
		}
	}
	return caller.Token, nil
}

func UploadStore(r *web.Request) *web.Response {
	tok, denied := requireMediaToken(r, true)
	if denied != nil {
		return denied
	}
	form, err := r.Validate[apiUploadForm]()
	if err != nil {
		return apiError(http.StatusBadRequest, "ValidationError", "Invalid multipart upload payload.", nil)
	}
	upload := form.Files
	if upload == nil {
		upload = form.File
	}
	if upload == nil {
		return apiError(http.StatusBadRequest, "ValidationError", "Submit a file in the files field.", map[string]any{"field": "files"})
	}
	replaceID := strings.TrimSpace(r.URL.Query().Get("id"))
	if replaceID != "" {
		asset, err := mediaactions.ReplaceFile(r, replaceID, upload)
		if errors.Is(err, models.ErrNotFound) {
			return apiError(http.StatusNotFound, "NotFoundError", "Media asset not found.", nil)
		}
		if errors.Is(err, models.ErrInvalid) {
			return apiError(http.StatusBadRequest, "ValidationError", err.Error(), nil)
		}
		if err != nil {
			return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to replace media asset.", nil)
		}
		return web.JSON(map[string]any{"data": asset}).WithHeader("Cache-Control", "no-store")
	}
	asset, err := mediaactions.UploadAsset(r, mediaactions.UploadInput{
		File:    upload,
		Name:    form.Name,
		AltText: form.AltText,
		Caption: form.Caption,
		Actor:   "token:" + tok.ID,
	})
	if errors.Is(err, models.ErrInvalid) {
		return apiError(http.StatusBadRequest, "ValidationError", err.Error(), nil)
	}
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to upload media asset.", nil)
	}
	return web.JSON(map[string]any{"data": asset}).
		WithStatus(http.StatusCreated).
		WithHeader("Cache-Control", "no-store")
}

func UploadList(r *web.Request) *web.Response {
	if _, denied := requireMediaToken(r, false); denied != nil {
		return denied
	}
	q := r.URL.Query()
	assets, err := mediaactions.ListAssets(r, strings.TrimSpace(q.Get("folder")), strings.TrimSpace(q.Get("search")), strings.TrimSpace(q.Get("kind")))
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to list media assets.", nil)
	}
	return web.JSON(map[string]any{"data": assets}).WithHeader("Cache-Control", "no-store")
}

func UploadShow(r *web.Request) *web.Response {
	if _, denied := requireMediaToken(r, false); denied != nil {
		return denied
	}
	asset, err := mediaactions.GetAsset(r, r.PathValue("id"))
	if errors.Is(err, models.ErrNotFound) {
		return apiError(http.StatusNotFound, "NotFoundError", "Media asset not found.", nil)
	}
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to fetch media asset.", nil)
	}
	return web.JSON(map[string]any{"data": asset}).WithHeader("Cache-Control", "no-store")
}

type attachMediaInput struct {
	TypeKey    string `json:"typeKey"`
	DocumentID string `json:"documentId"`
	FieldKey   string `json:"fieldKey"`
	Locale     string `json:"locale"`
}

func (f *attachMediaInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TypeKey, rule.Required, rule.Max(64)),
		rule.Field(&f.DocumentID, rule.Required, rule.Max(64)),
		rule.Field(&f.FieldKey, rule.Required, rule.Max(64)),
		rule.Field(&f.Locale, rule.Max(35)),
	)
}

func UploadThumbnail(r *web.Request) *web.Response {
	if _, denied := requireMediaToken(r, false); denied != nil {
		return denied
	}
	asset, err := mediaactions.GetAsset(r, r.PathValue("id"))
	if errors.Is(err, models.ErrNotFound) {
		return apiError(http.StatusNotFound, "NotFoundError", "Media asset not found.", nil)
	}
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to fetch media asset.", nil)
	}
	if !strings.HasPrefix(strings.ToLower(asset.MimeType), "image/") {
		return apiError(http.StatusNotFound, "NotFoundError", "Thumbnail is only available for image assets.", nil)
	}
	disk := storage.From(r)
	thumbPath := mediaactions.ThumbnailPath(asset.ID, asset.SHA256)
	if thumbPath != "" {
		if exists, _ := disk.Exists(r, thumbPath); exists {
			return web.DiskFile(disk, thumbPath).
				WithHeader("Content-Type", "image/png").
				WithHeader("X-Content-Type-Options", "nosniff").
				WithHeader("Cache-Control", "private, no-store")
		}
	}
	return web.DiskFile(disk, asset.StoragePath).
		WithHeader("Content-Type", asset.MimeType).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", "private, no-store")
}

// UploadAttach attaches a media asset to an existing document's media field using exact
// full-string identifier matching (M06).
func UploadAttach(r *web.Request) *web.Response {
	tok, denied := requireMediaToken(r, true)
	if denied != nil {
		return denied
	}
	assetID := strings.TrimSpace(r.PathValue("id"))
	asset, err := mediaactions.GetAsset(r, assetID)
	if errors.Is(err, models.ErrNotFound) {
		return apiError(http.StatusNotFound, "NotFoundError", "Media asset not found.", nil)
	}
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to load media asset.", nil)
	}
	input, err := r.Validate[attachMediaInput]()
	if err != nil {
		return apiError(http.StatusBadRequest, "ValidationError", "Specify typeKey, documentId, and fieldKey.", nil)
	}
	allTypes, err := posttypes.List(r)
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to resolve content type.", nil)
	}
	var targetType *models.PostType
	for i := range allTypes {
		if allTypes[i].Key == input.TypeKey && allTypes[i].ActiveID != "" {
			pt, getErr := posttypes.Get(r, allTypes[i].ID, true)
			if getErr == nil {
				targetType = &pt
			}
			break
		}
	}
	if targetType == nil {
		return apiError(http.StatusNotFound, "NotFoundError", "Content type not found.", nil)
	}
	var targetField *models.Field
	for i := range targetType.Fields {
		if targetType.Fields[i].Key == input.FieldKey {
			targetField = &targetType.Fields[i]
			break
		}
	}
	if targetField == nil || targetField.Kind != "media" {
		return apiError(http.StatusBadRequest, "ValidationError", "Target field must be an active media field.", nil)
	}
	scope := models.FullAccess("token:" + tok.ID)
	entry, err := entries.Get(r, scope, targetType.ID, input.DocumentID, input.Locale)
	if errors.Is(err, models.ErrNotFound) {
		return apiError(http.StatusNotFound, "NotFoundError", "Target document not found.", nil)
	}
	if err != nil {
		return apiError(http.StatusBadRequest, "ValidationError", err.Error(), nil)
	}
	changes, _ := json.Marshal(map[string]any{targetField.ID: asset.ID})
	opID, _ := nanoid.New()
	if _, err := entries.Write(r, scope, targetType.ID, entry.ID, "update", entries.Input{
		SchemaRevision: targetType.ActiveID,
		ExpectedDraft:  entry.DraftID,
		OperationID:    "attach-" + opID,
		Locale:         entry.Locale,
		ChangesJSON:    string(changes),
		ClearJSON:      "[]",
	}); err != nil {
		return apiError(http.StatusBadRequest, "ValidationError", err.Error(), nil)
	}
	return web.JSON(map[string]any{
		"data": map[string]string{
			"assetId":    asset.ID,
			"documentId": entry.ID,
			"typeKey":    targetType.Key,
			"fieldKey":   targetField.Key,
		},
	}).WithHeader("Cache-Control", "no-store")
}

func UploadDestroy(r *web.Request) *web.Response {
	if _, denied := requireMediaToken(r, true); denied != nil {
		return denied
	}
	err := mediaactions.DeleteAsset(r, r.PathValue("id"))
	if errors.Is(err, models.ErrNotFound) {
		return apiError(http.StatusNotFound, "NotFoundError", "Media asset not found.", nil)
	}
	if errors.Is(err, models.ErrInvalid) {
		return apiError(http.StatusConflict, "ConflictError", err.Error(), nil)
	}
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to delete media asset.", nil)
	}
	return web.NoContent().WithHeader("Cache-Control", "no-store")
}
