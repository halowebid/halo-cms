package locales

import (
	"errors"
	"net/http"
	"strings"

	localeactions "github.com/halowebid/halo-cms/actions/locales"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type createLocaleInput struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	MakeDefault bool   `json:"makeDefault"`
}

func (f *createLocaleInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required, rule.Max(35)),
		rule.Field(&f.Name, rule.Max(80)),
	)
}

func Index(r *web.Request) *web.Response {
	items, err := localeactions.List(r)
	if err != nil {
		return web.Fail(err)
	}
	def, err := localeactions.DefaultCode(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"locales":       items,
		"defaultLocale": def,
	})
}

func Workspace(r *web.Request) *web.Response {
	items, err := localeactions.List(r)
	if err != nil {
		return web.Fail(err)
	}
	def, err := localeactions.DefaultCode(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("locales/index", inertia.Props{
		"locales":       items,
		"defaultLocale": def,
	})
}

func isInertiaRequest(r *web.Request) bool {
	return r.Header.Get("X-Inertia") != ""
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[createLocaleInput]()
	if err != nil {
		return web.Fail(err)
	}
	item, err := localeactions.Create(r, accounts.Actor(r), input.Code, input.Name, input.MakeDefault)
	if err != nil {
		return respondError(r, err)
	}
	if isInertiaRequest(r) {
		return web.Redirect("/dashboard/settings/locales").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(map[string]any{"locale": item}).WithStatus(http.StatusCreated)
}

func MakeDefault(r *web.Request) *web.Response {
	code := strings.TrimSpace(r.PathValue("code"))
	item, err := localeactions.SetDefault(r, accounts.Actor(r), code)
	if err != nil {
		return respondError(r, err)
	}
	if isInertiaRequest(r) {
		return web.Redirect("/dashboard/settings/locales").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(map[string]any{"locale": item})
}

func Impact(r *web.Request) *web.Response {
	code := strings.TrimSpace(r.PathValue("code"))
	impact, err := localeactions.PreviewDelete(r, code)
	if err != nil {
		return respondError(r, err)
	}
	return web.JSON(map[string]any{"impact": impact})
}

func Destroy(r *web.Request) *web.Response {
	code := strings.TrimSpace(r.PathValue("code"))
	confirm := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("confirm")), "true")
	impact, err := localeactions.Delete(r, accounts.Actor(r), code, confirm)
	if err != nil {
		return respondError(r, err)
	}
	if isInertiaRequest(r) {
		return web.Redirect("/dashboard/settings/locales").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(map[string]any{"deleted": code, "impact": impact})
}

func respondError(r *web.Request, err error) *web.Response {
	var valErr *models.ValidationError
	if errors.As(err, &valErr) {
		if isInertiaRequest(r) {
			for k, msgs := range valErr.Fields {
				if len(msgs) > 0 {
					return web.Invalid(k, msgs[0])
				}
			}
			return web.Invalid("form", valErr.Message)
		}
		return web.JSON(map[string]any{
			"message": valErr.Message,
			"errors":  valErr.Fields,
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	return web.Fail(err)
}
