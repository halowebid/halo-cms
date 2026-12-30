package taxonomies

import (
	"errors"
	"net/http"

	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type vocabularyForm struct {
	Key      string `json:"key"`
	Singular string `json:"singular"`
	Plural   string `json:"plural"`
	MaxDepth int    `json:"maxDepth"`
}

func (f *vocabularyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Max(64)),
		rule.Field(&f.Singular, rule.Required, rule.Max(120)),
		rule.Field(&f.Plural, rule.Required, rule.Max(120)),
	)
}

type termForm struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	ParentID string `json:"parentId"`
}

func (f *termForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(160)),
		rule.Field(&f.Slug, rule.Required, rule.Max(120)),
		rule.Field(&f.ParentID, rule.Max(21)),
	)
}

type vocabularyWithTerms struct {
	taxonomies.Vocabulary
	Terms []taxonomies.Term `json:"terms"`
}

func Index(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	vocabularies, err := taxonomies.ListVocabularies(r, scope)
	if err != nil {
		return failure(err)
	}
	items := make([]vocabularyWithTerms, 0, len(vocabularies))
	for _, v := range vocabularies {
		terms, err := taxonomies.ListTerms(r, scope, v.ID)
		if err != nil {
			return failure(err)
		}
		if terms == nil {
			terms = []taxonomies.Term{}
		}
		items = append(items, vocabularyWithTerms{Vocabulary: v, Terms: terms})
	}
	return inertia.Render("taxonomies/index", inertia.Props{"vocabularies": items})
}

func Store(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if !scope.FullAdmin {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[vocabularyForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "key", "singular", "plural", "maxDepth") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	_, err = taxonomies.CreateVocabulary(r, scope, taxonomies.VocabularyInput{Key: form.Key, Singular: form.Singular, Plural: form.Plural, MaxDepth: form.MaxDepth})
	if err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}

func StoreTerm(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if !scope.FullAdmin {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[termForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "name", "slug", "parentId") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	_, err = taxonomies.CreateTerm(r, scope, r.PathValue("vocabulary"), taxonomies.TermInput{Name: form.Name, Slug: form.Slug, ParentID: form.ParentID})
	if err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	switch {
	case errors.Is(err, models.ErrForbidden):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, models.ErrNotFound):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, models.ErrInvalid), errors.Is(err, models.ErrConflict):
		return web.Invalid("form", err.Error())
	default:
		return web.Fail(err)
	}
}
