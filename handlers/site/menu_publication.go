package site

import (
	siteactions "github.com/halowebid/halo-cms/actions/site"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"net/http"
)

type menuPublication struct {
	Revision string `json:"revision"`
	Locale   string `json:"locale"`
}

func (f *menuPublication) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Revision, rule.Required, rule.Max(64)), rule.Field(&f.Locale, rule.Max(64)))
}
func PublishMenu(r *web.Request) *web.Response {
	form, err := r.Validate[menuPublication]()
	if err != nil {
		return web.Fail(err)
	}
	if err := siteactions.PublishMenu(r, r.PathValue("menu"), form.Revision, form.Locale); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/menus").WithStatus(http.StatusSeeOther)
}
