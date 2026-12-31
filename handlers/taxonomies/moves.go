package taxonomies

import (
	"net/http"

	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type moveForm struct {
	ParentID string `json:"parentId"`
}

func (f *moveForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ParentID, rule.Max(21)))
}

type mergePreviewForm struct {
	TargetID string `json:"targetId"`
}

func (f *mergePreviewForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.TargetID, rule.Required, rule.Max(21)))
}

func PreviewMove(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if !scope.FullAdmin {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[moveForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "parentId") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	impact, err := taxonomies.PreviewTermMove(r, scope, r.PathValue("vocabulary"), r.PathValue("term"), form.ParentID)
	if err != nil {
		return failure(err)
	}
	return web.JSON(impact)
}
func MoveTerm(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if !scope.FullAdmin {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[moveForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "parentId") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	if err := taxonomies.MoveTerm(r, scope, r.PathValue("vocabulary"), r.PathValue("term"), form.ParentID); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}
func PreviewMerge(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if !scope.FullAdmin {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[mergePreviewForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "targetId") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	impact, err := taxonomies.PreviewTermMerge(r, scope, r.PathValue("vocabulary"), r.PathValue("term"), form.TargetID)
	if err != nil {
		return failure(err)
	}
	return web.JSON(impact)
}
func MergeTerm(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[mergePreviewForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "targetId") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	if _, err := taxonomies.MergeTerm(r, scope, r.PathValue("vocabulary"), r.PathValue("term"), form.TargetID); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}
