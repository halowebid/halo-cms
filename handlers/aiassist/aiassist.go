package aiassist

import (
	"errors"
	"net/http"
	"strings"

	aiactions "github.com/halowebid/halo-cms/actions/aiassist"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type submitTranslationJobForm struct {
	TargetLocalesCSV string `json:"targetLocalesCsv"`
}

func (f *submitTranslationJobForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.TargetLocalesCSV, rule.Required, rule.Max(512)))
}

func ListTranslationJobs(r *web.Request) *web.Response {
	jobs, err := aiactions.ListTranslationJobs(r, r.PathValue("document"))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"jobs": jobs}).WithHeader("Cache-Control", "no-store")
}

func SubmitTranslationJob(r *web.Request) *web.Response {
	form, err := r.Validate[submitTranslationJobForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	var targets []string
	for _, p := range strings.Split(form.TargetLocalesCSV, ",") {
		if v := strings.TrimSpace(p); v != "" {
			targets = append(targets, v)
		}
	}
	job, err := aiactions.SubmitTranslationJob(r, scope, r.PathValue("type"), r.PathValue("document"), targets)
	if err != nil {
		return respondError(err)
	}
	return web.JSON(map[string]any{"job": job}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func respondError(err error) *web.Response {
	var valErr *models.ValidationError
	if errors.As(err, &valErr) {
		return web.JSON(map[string]any{"message": valErr.Message, "errors": valErr.Fields}).WithStatus(http.StatusUnprocessableEntity)
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, models.ErrConflict) {
		return web.JSON(map[string]any{"message": "An active translation job already exists for this document."}).WithStatus(http.StatusConflict)
	}
	return web.Fail(err)
}
