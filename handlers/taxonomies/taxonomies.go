package taxonomies

import (
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	taxactions "github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type createTaxonomyForm struct {
	Key          string `json:"key"`
	Singular     string `json:"singular"`
	Plural       string `json:"plural"`
	Hierarchical bool   `json:"hierarchical"`
	RouteBase    string `json:"routeBase"`
	PostTypesCSV string `json:"postTypesCsv"`
}

func (f *createTaxonomyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Max(64)),
		rule.Field(&f.Singular, rule.Required, rule.Max(120)),
		rule.Field(&f.Plural, rule.Required, rule.Max(120)),
		rule.Field(&f.RouteBase, rule.Max(120)),
		rule.Field(&f.PostTypesCSV, rule.Max(500)),
	)
}

type createTermForm struct {
	ParentID    string `json:"parentId"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
}

func (f *createTermForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ParentID, rule.Max(64)),
		rule.Field(&f.Name, rule.Required, rule.Max(160)),
		rule.Field(&f.Slug, rule.Max(160)),
		rule.Field(&f.Description, rule.Max(1000)),
	)
}

type mergeTermForm struct {
	TargetTermID string `json:"targetTermId"`
}

func (f *mergeTermForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TargetTermID, rule.Required, rule.Max(64)),
	)
}

func Index(r *web.Request) *web.Response {
	items, err := taxactions.List(r)
	if err != nil {
		return web.Fail(err)
	}
	types, err := posttypes.List(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("taxonomies/index", inertia.Props{
		"taxonomies": items,
		"postTypes":  types,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[createTaxonomyForm]()
	if err != nil {
		return web.Fail(err)
	}
	var attached []string
	for _, part := range strings.Split(form.PostTypesCSV, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			attached = append(attached, trimmed)
		}
	}
	if _, err := taxactions.CreateTaxonomy(r, taxactions.CreateTaxonomyInput{
		Key:          form.Key,
		Singular:     form.Singular,
		Plural:       form.Plural,
		Hierarchical: form.Hierarchical,
		RouteBase:    form.RouteBase,
		PostTypes:    attached,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}

func Destroy(r *web.Request) *web.Response {
	if err := taxactions.DeleteTaxonomy(r, r.PathValue("taxonomy")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}

func StoreTerm(r *web.Request) *web.Response {
	form, err := r.Validate[createTermForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := taxactions.CreateTerm(r, r.PathValue("taxonomy"), taxactions.CreateTermInput{
		ParentID:    form.ParentID,
		Name:        form.Name,
		Slug:        form.Slug,
		Description: form.Description,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}

func MergeTerm(r *web.Request) *web.Response {
	form, err := r.Validate[mergeTermForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := taxactions.MergeTerm(r, r.PathValue("taxonomy"), r.PathValue("term"), form.TargetTermID); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}

func DestroyTerm(r *web.Request) *web.Response {
	if err := taxactions.DeleteTerm(r, r.PathValue("taxonomy"), r.PathValue("term")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/taxonomies").WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		var invalid validation.Errors
		invalid.Add("form", ve.Message)
		for field, messages := range ve.Fields {
			for _, message := range messages {
				invalid.Add(field, message)
			}
		}
		return web.InvalidErrors(invalid)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
