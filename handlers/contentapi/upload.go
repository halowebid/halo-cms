package contentapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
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
