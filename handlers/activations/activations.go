package activations

import (
	"errors"
	"net/http"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type input struct {
	CandidateID string `json:"candidateId"`
	ActiveID    string `json:"activeId"`
}

func (f *input) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CandidateID, rule.Required, rule.Max(255)), rule.Field(&f.ActiveID, rule.Max(255)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "activeId", "candidateId") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	id := r.PathValue("type")
	if err := posttypes.Activate(r, accounts.Actor(r), id, form.CandidateID, form.ActiveID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return web.Abort(http.StatusNotFound)
		}
		if errors.Is(err, models.ErrInvalid) {
			return web.Invalid("form", err.Error())
		}
		return web.Fail(err)
	}
	return web.Redirect("/dashboard/content/" + id).WithStatus(http.StatusSeeOther)
}
