package wpmigrations

import (
	wpactions "github.com/halowebid/halo-cms/actions/wpmigrations"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"net/http"
)

type navigationForm wpactions.NavigationImport

func (f *navigationForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Required, rule.Max(64)), rule.Field(&f.Name, rule.Required, rule.Max(120)), rule.Field(&f.Location, rule.Required, rule.In("header", "footer")), rule.Field(&f.Classic, rule.Max(32768)), rule.Field(&f.Blocks, rule.Max(32768)))
}
func ImportNavigation(r *web.Request) *web.Response {
	form, err := r.Validate[navigationForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := wpactions.ImportNavigation(r, r.PathValue("site"), wpactions.NavigationImport(form)); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/menus").WithStatus(http.StatusSeeOther)
}
