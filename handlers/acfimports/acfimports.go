package acfimports

import (
	"errors"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type input struct {
	ACFJSON string `json:"acfJson"`
}

func (f *input) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ACFJSON, rule.Required, rule.Max(262144)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "acfJson") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	imported, err := posttypes.ParseACFJSON([]byte(form.ACFJSON))
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("acfJson", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	starters, err := posttypes.Starters()
	if err != nil {
		return web.Fail(err)
	}
	list, err := posttypes.List(r)
	if err != nil {
		return web.Fail(err)
	}
	typeOptions := make([]map[string]string, 0, len(list))
	for _, item := range list {
		typeOptions = append(typeOptions, map[string]string{"key": item.Key, "label": item.Label, "plural": item.Plural})
	}
	matchedID := imported.Compare(list)
	props := inertia.Props{
		"starters":           starters,
		"availableTypes":     typeOptions,
		"importedDefinition": imported.Definition,
		"importReport":       imported.Report,
	}
	if matchedID != "" {
		props["matchedTypeId"] = matchedID
	}
	return inertia.Render("post-types/create", props)
}
