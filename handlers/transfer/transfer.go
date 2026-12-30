package transfer

import (
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/portability"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/web"
)

func requireTransferScope(r *web.Request, scope string) (models.APIToken, *web.Response) {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return models.APIToken{}, web.JSON(map[string]string{"error": "Missing Bearer transfer token."}).WithStatus(http.StatusUnauthorized).WithHeader("Cache-Control", "no-store")
	}
	raw := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	tok, err := integrations.AuthenticateTokenForAudience(r, raw, models.TokenAudienceTransfer, scope)
	if errors.Is(err, models.ErrForbidden) {
		return models.APIToken{}, web.JSON(map[string]string{"error": "Transfer token lacks required scope: " + scope}).WithStatus(http.StatusForbidden).WithHeader("Cache-Control", "no-store")
	}
	if err != nil {
		return models.APIToken{}, web.JSON(map[string]string{"error": "Invalid, expired, or revoked transfer token."}).WithStatus(http.StatusUnauthorized).WithHeader("Cache-Control", "no-store")
	}
	return tok, nil
}

type pullRequest struct {
	Stages   []string `json:"stages"`
	TypeKeys []string `json:"typeKeys"`
	Locales  []string `json:"locales"`
}

func Pull(r *web.Request) *web.Response {
	if _, denied := requireTransferScope(r, "transfer:pull"); denied != nil {
		return denied
	}
	req, _ := r.JSON[pullRequest]()
	bundle, err := portability.Export(r, portability.ExportScope{
		Stages:   req.Stages,
		TypeKeys: req.TypeKeys,
		Locales:  req.Locales,
	})
	if err != nil {
		var ve *models.ValidationError
		if errors.As(err, &ve) {
			return web.JSON(map[string]any{"error": ve.Message, "fields": ve.Fields}).WithStatus(http.StatusBadRequest)
		}
		return web.Fail(err)
	}
	return web.JSON(bundle).WithHeader("Cache-Control", "no-store")
}

type pushRequest struct {
	Bundle         portability.ScopedBundle `json:"bundle"`
	Stages         []string                 `json:"stages"`
	ConfirmReplace bool                     `json:"confirmReplace"`
	DryRun         bool                     `json:"dryRun"`
}

func Push(r *web.Request) *web.Response {
	tok, denied := requireTransferScope(r, "transfer:push")
	if denied != nil {
		return denied
	}
	req, err := r.JSON[pushRequest]()
	if err != nil {
		return web.JSON(map[string]string{"error": "Submit a valid transfer push payload."}).WithStatus(http.StatusBadRequest)
	}
	if req.DryRun {
		preview, err := portability.PreviewRestore(r, req.Bundle, req.Stages)
		if err != nil {
			return pushError(err)
		}
		return web.JSON(preview).WithHeader("Cache-Control", "no-store")
	}
	result, err := portability.ApplyRestore(r, req.Bundle, portability.RestoreOptions{
		ConfirmReplace: req.ConfirmReplace,
		Stages:         req.Stages,
	}, "transfer:"+tok.ID)
	if err != nil {
		return pushError(err)
	}
	return web.JSON(result).WithHeader("Cache-Control", "no-store")
}

func pushError(err error) *web.Response {
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		return web.JSON(map[string]any{"error": ve.Message, "fields": ve.Fields}).WithStatus(http.StatusBadRequest).WithHeader("Cache-Control", "no-store")
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadRequest).WithHeader("Cache-Control", "no-store")
	}
	return web.Fail(err)
}
