package posttypes

import (
	"encoding/json/v2"
	"errors"

	"net/http"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type input struct {
	StarterKey     string `json:"starterKey"`
	ACFGroupKey    string `json:"acfGroupKey"`
	Label          string `json:"label"`
	Plural         string `json:"plural"`
	Key            string `json:"key"`
	Kind           string `json:"kind"`
	DraftsDisabled bool   `json:"draftsDisabled"`
	LocalesJSON    string `json:"localesJson"`
	DefaultLocale  string `json:"defaultLocale"`
	FieldsJSON     string `json:"fieldsJson"`
	CandidateID    string `json:"candidateId"`
	ActiveID       string `json:"activeId"`
}

func (f *input) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.StarterKey, rule.Max(64)),
		rule.Field(&f.ACFGroupKey, rule.Max(128)),
		rule.Field(&f.Label, rule.Required, rule.Max(255)),
		rule.Field(&f.Plural, rule.Required, rule.Max(255)),
		rule.Field(&f.Key, rule.Required, rule.Max(255)),
		rule.Field(&f.Kind, rule.Required, rule.In("collection", "singleton")),
		rule.Field(&f.LocalesJSON, rule.Max(2048)),
		rule.Field(&f.DefaultLocale, rule.Max(64)),
		rule.Field(&f.FieldsJSON, rule.Required, rule.Max(262144)),
	)
}

func Index(r *web.Request) *web.Response {
	types, err := posttypes.List(r)
	if err != nil {
		return failure(err)
	}
	if types == nil {
		types = []models.PostType{}
	}
	return inertia.Render("post-types/index", inertia.Props{"types": types})
}

type typeOption struct {
	Key             string `json:"key"`
	Label           string `json:"label"`
	Plural          string `json:"plural"`
	DraftRevisionID string `json:"draftRevisionId,omitempty"`
}

func availableTypes(r *web.Request) ([]typeOption, error) {
	list, err := posttypes.List(r)
	if err != nil {
		return nil, err
	}
	revisions, err := posttypes.DraftRevisions(r)
	if err != nil {
		return nil, err
	}
	options := make([]typeOption, 0, len(list))
	for _, item := range list {
		options = append(options, typeOption{Key: item.Key, Label: item.Label, Plural: item.Plural, DraftRevisionID: revisions[item.Key]})
	}
	return options, nil
}

type createQuery struct {
	Duplicate string `json:"duplicate"`
}

func (f *createQuery) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Duplicate, rule.Max(64)))
}

func Create(r *web.Request) *web.Response {
	query, err := r.Query[createQuery]()
	if err != nil {
		return web.Fail(err)
	}
	starters, err := posttypes.Starters()
	if err != nil {
		return failure(err)
	}
	options, err := availableTypes(r)
	if err != nil {
		return failure(err)
	}
	roles, err := models.ListRoles(r)
	if err != nil {
		return failure(err)
	}
	customFields, err := posttypes.CustomFields(r)
	if err != nil {
		return failure(err)
	}
	props := inertia.Props{"customFields": customFields, "starters": starters, "availableTypes": options, "roles": roles}
	if query.Duplicate != "" {
		dup, err := posttypes.DuplicateTemplate(r, query.Duplicate)
		if err != nil {
			return failure(err)
		}
		props["importedDefinition"] = dup
	}
	return inertia.Render("post-types/create", props)
}

func Edit(r *web.Request) *web.Response {
	id := r.PathValue("type")
	postType, err := posttypes.Get(r, id, false)
	if err != nil {
		return failure(err)
	}
	options, err := availableTypes(r)
	if err != nil {
		return failure(err)
	}
	roles, err := models.ListRoles(r)
	if err != nil {
		return failure(err)
	}
	customFields, err := posttypes.CustomFields(r)
	if err != nil {
		return failure(err)
	}
	props := inertia.Props{"customFields": customFields, "postType": postType, "availableTypes": options, "roles": roles}
	if postType.ActiveID != "" {
		active, err := posttypes.Get(r, id, true)
		if err != nil {
			return failure(err)
		}
		props["activePostType"] = active
	}
	preview, err := posttypes.MigrationPreview(r, id)
	if err != nil {
		return failure(err)
	}
	props["migrationPreview"] = preview
	return inertia.Render("post-types/edit", props)
}

func Store(r *web.Request) *web.Response  { return save(r, "") }
func Update(r *web.Request) *web.Response { return save(r, r.PathValue("type")) }

func save(r *web.Request, id string) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "starterKey", "acfGroupKey", "label", "plural", "key", "kind", "draftsDisabled", "localesJson", "defaultLocale", "fieldsJson", "candidateId", "activeId") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	var locales []string
	if form.LocalesJSON != "" {
		if err := json.Unmarshal([]byte(form.LocalesJSON), &locales); err != nil {
			return web.Invalid("form", "The locales list is invalid.")
		}
	}
	var fields []models.Field
	if err := json.Unmarshal([]byte(form.FieldsJSON), &fields, json.RejectUnknownMembers(true)); err != nil || fields == nil {
		return web.Invalid("form", "The field definitions are invalid.")
	}
	postType := models.PostType{
		ACFGroupKey: form.ACFGroupKey, Label: form.Label, Plural: form.Plural, Key: form.Key, Kind: form.Kind,
		DraftsDisabled: form.DraftsDisabled, Locales: locales, DefaultLocale: form.DefaultLocale,
		Fields: fields, CandidateID: form.CandidateID, ActiveID: form.ActiveID,
	}
	id, err = posttypes.Save(r, accounts.Actor(r), id, postType, form.StarterKey)
	if err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/post-types/" + id + "/edit").WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
