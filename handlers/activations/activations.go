package activations

import (
	"encoding/json/v2"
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
	CandidateID         string `json:"candidateId"`
	ActiveID            string `json:"activeId"`
	LinkedRevisionsJSON string `json:"linkedRevisionsJson"`
}

func (f *input) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CandidateID, rule.Required, rule.Max(255)), rule.Field(&f.ActiveID, rule.Max(255)), rule.Field(&f.LinkedRevisionsJSON, rule.Max(262144)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "activeId", "candidateId", "linkedRevisionsJson") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	var linked map[string]string
	if form.LinkedRevisionsJSON != "" {
		if err := json.Unmarshal([]byte(form.LinkedRevisionsJSON), &linked); err != nil || linked == nil {
			return web.Invalid("form", "The linked revisions are invalid.")
		}
	}
	id := r.PathValue("type")
	if err := posttypes.Activate(r, accounts.Actor(r), id, form.CandidateID, form.ActiveID, linked); err != nil {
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
