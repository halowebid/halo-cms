package entries

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/editorial"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type filters struct {
	Search string `json:"search"`
	Status string `json:"status"`
	Locale string `json:"locale"`
	Page   int    `json:"page"`
}

func (f *filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Search, rule.Max(255)),
		rule.Field(&f.Status, rule.In("draft", "in_trash")),
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.Page, rule.Min(1)),
	)
}

type input struct {
	SchemaRevision string `json:"schemaRevision"`
	ExpectedDraft  string `json:"expectedDraft"`
	OperationID    string `json:"operationId"`
	Locale         string `json:"locale"`
	ChangesJSON    string `json:"changesJson"`
	ClearJSON      string `json:"clearJson"`
}

func (f *input) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SchemaRevision, rule.Required, rule.Max(255)),
		rule.Field(&f.ExpectedDraft, rule.Max(255)),
		rule.Field(&f.OperationID, rule.Required, rule.Max(255)),
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.ChangesJSON, rule.Max(262144)),
		rule.Field(&f.ClearJSON, rule.Max(262144)),
	)
}

func Index(r *web.Request) *web.Response {
	query, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	if query.Page < 1 {
		query.Page = 1
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("type")
	postType, err := posttypes.Get(r, id, true)
	if err != nil {
		return failure(err)
	}
	if !scope.CanAccessType(postType.Key) {
		return web.Abort(http.StatusForbidden)
	}
	visibleType := entries.FilterPostTypeForScope(postType, scope)
	if postType.Kind == "singleton" {
		entry, exists, err := entries.FindSingleton(r, scope, id, query.Locale)
		if err != nil {
			return failure(err)
		}
		relOptions, err := entries.RelationOptions(r, scope, visibleType.Fields)
		if err != nil {
			return failure(err)
		}
		mediaAssets, err := entries.MediaOptions(r, visibleType.Fields)
		if err != nil {
			return failure(err)
		}
		if exists {
			inverse, err := entries.InverseReferences(r, scope, entry.ID)
			if err != nil {
				return failure(err)
			}
			if len(scope.DeniedFields) > 0 && !scope.FullAdmin {
				inverse = []entries.InverseReference{}
			}
			inverseRelations, err := entries.InverseOptions(r, scope, postType.Key, entry.ID)
			if err != nil {
				return failure(err)
			}
			revisions, err := entries.ListRevisions(r, scope, id, entry.ID, query.Locale)
			if err != nil {
				return failure(err)
			}
			return inertia.Render("entries/edit", inertia.Props{
				"postType":          visibleType,
				"entry":             entry,
				"relationOptions":   relOptions,
				"mediaAssets":       mediaAssets,
				"inverseReferences": inverse,
				"inverseRelations":  inverseRelations,
				"revisions":         revisions,
			})
		}
		return inertia.Render("entries/create", inertia.Props{"postType": visibleType, "relationOptions": relOptions, "mediaAssets": mediaAssets})
	}
	items, hasMore, err := entries.List(r, scope, id, query.Search, query.Status, query.Page)
	if err != nil {
		return failure(err)
	}
	if items == nil {
		items = []models.Entry{}
	}
	return inertia.Render("entries/index", inertia.Props{"postType": visibleType, "entries": items, "search": query.Search, "status": query.Status, "page": query.Page, "hasMore": hasMore})
}

func Create(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("type")
	postType, err := posttypes.Get(r, id, true)
	if err != nil {
		return failure(err)
	}
	if !scope.CanAccessType(postType.Key) {
		return web.Abort(http.StatusForbidden)
	}
	visibleType := entries.FilterPostTypeForScope(postType, scope)
	if postType.Kind == "singleton" {
		entry, exists, err := entries.FindSingleton(r, scope, id, "")
		if err != nil {
			return failure(err)
		}
		if exists {
			return web.Redirect("/dashboard/content/" + id + "/" + entry.ID + "/edit").WithStatus(http.StatusSeeOther)
		}
	}
	relOptions, err := entries.RelationOptions(r, scope, visibleType.Fields)
	if err != nil {
		return failure(err)
	}
	mediaAssets, err := entries.MediaOptions(r, visibleType.Fields)
	if err != nil {
		return failure(err)
	}
	return inertia.Render("entries/create", inertia.Props{"postType": visibleType, "relationOptions": relOptions, "mediaAssets": mediaAssets})
}

func Edit(r *web.Request) *web.Response {
	query, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	postType, err := posttypes.Get(r, typeID, true)
	if err != nil {
		return failure(err)
	}
	if !scope.CanAccessType(postType.Key) {
		return web.Abort(http.StatusForbidden)
	}
	visibleType := entries.FilterPostTypeForScope(postType, scope)
	entry, err := entries.Get(r, scope, typeID, r.PathValue("document"), query.Locale)
	if err != nil {
		return failure(err)
	}
	relOptions, err := entries.RelationOptions(r, scope, visibleType.Fields)
	if err != nil {
		return failure(err)
	}
	mediaAssets, err := entries.MediaOptions(r, visibleType.Fields)
	if err != nil {
		return failure(err)
	}
	inverse, err := entries.InverseReferences(r, scope, entry.ID)
	if err != nil {
		return failure(err)
	}
	if len(scope.DeniedFields) > 0 && !scope.FullAdmin {
		inverse = []entries.InverseReference{}
	}
	inverseRelations, err := entries.InverseOptions(r, scope, postType.Key, entry.ID)
	if err != nil {
		return failure(err)
	}
	revisions, err := entries.ListRevisions(r, scope, typeID, entry.ID, query.Locale)
	if err != nil {
		return failure(err)
	}
	entryTaxonomies, err := taxonomies.ListForPostType(r, postType.Key)
	if err != nil {
		return failure(err)
	}
	assignedTermIDs, err := taxonomies.DocumentTermIDs(r, entry.ID)
	if err != nil {
		return failure(err)
	}
	review, err := editorial.GetReview(r, entry.ID, entry.Locale)
	if err != nil {
		return failure(err)
	}
	comments, err := editorial.ListComments(r, entry.ID, entry.Locale)
	if err != nil {
		return failure(err)
	}
	return inertia.Render("entries/edit", inertia.Props{
		"postType":          visibleType,
		"entry":             entry,
		"relationOptions":   relOptions,
		"mediaAssets":       mediaAssets,
		"inverseReferences": inverse,
		"inverseRelations":  inverseRelations,
		"revisions":         revisions,
		"taxonomies":        entryTaxonomies,
		"assignedTermIds":   assignedTermIDs,
		"editorialReview":   review,
		"editorialComments": comments,
	})
}

type inverseInput struct {
	SourceTypeID    string `json:"sourceTypeId"`
	FieldID         string `json:"fieldId"`
	SourceIDsJSON   string `json:"sourceIdsJson"`
	ExpectedIDsJSON string `json:"expectedIdsJson"`
}

func (f *inverseInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SourceTypeID, rule.Required, rule.Max(255)),
		rule.Field(&f.FieldID, rule.Required, rule.Max(255)),
		rule.Field(&f.SourceIDsJSON, rule.Required, rule.Max(262144)),
		rule.Field(&f.ExpectedIDsJSON, rule.Required, rule.Max(262144)),
	)
}

func UpdateInverse(r *web.Request) *web.Response {
	form, err := r.Validate[inverseInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "sourceTypeId", "fieldId", "sourceIdsJson", "expectedIdsJson") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	var sourceIDs, expectedIDs []string
	if err := json.Unmarshal([]byte(form.SourceIDsJSON), &sourceIDs); err != nil || sourceIDs == nil {
		return web.Invalid("sourceIdsJson", "Submit a valid array of source IDs.")
	}
	if err := json.Unmarshal([]byte(form.ExpectedIDsJSON), &expectedIDs); err != nil || expectedIDs == nil {
		return web.Invalid("expectedIdsJson", "Submit a valid array of expected IDs.")
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID, documentID := r.PathValue("type"), r.PathValue("document")
	if _, err := entries.Get(r, scope, typeID, documentID, ""); err != nil {
		return failure(err)
	}
	if err := entries.UpdateInverse(r, scope, entries.InverseUpdate{
		TargetDocumentID: documentID, SourceTypeID: form.SourceTypeID, FieldID: form.FieldID,
		SourceDocumentIDs: sourceIDs, ExpectedIDs: expectedIDs,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/content/" + typeID + "/" + documentID + "/edit").WithStatus(http.StatusSeeOther)
}

type syncTermsInput struct {
	TermIDsJSON string `json:"termIdsJson"`
	Locale      string `json:"locale"`
}

func (f *syncTermsInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TermIDsJSON, rule.Max(16384)),
		rule.Field(&f.Locale, rule.Max(64)),
	)
}

func SyncTerms(r *web.Request) *web.Response {
	form, err := r.Validate[syncTermsInput]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	if _, err := entries.Get(r, scope, typeID, docID, form.Locale); err != nil {
		return failure(err)
	}
	var ids []string
	if strings.TrimSpace(form.TermIDsJSON) != "" {
		if err := json.Unmarshal([]byte(form.TermIDsJSON), &ids); err != nil {
			return web.Invalid("termIds", "Submitted term IDs must be valid JSON.")
		}
	}
	if err := taxonomies.SetDocumentTerms(r, docID, ids); err != nil {
		return failure(err)
	}
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if form.Locale != "" {
		path += "?locale=" + form.Locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func Store(r *web.Request) *web.Response     { return write(r, "create") }
func Update(r *web.Request) *web.Response    { return write(r, "update") }
func Duplicate(r *web.Request) *web.Response { return write(r, "duplicate") }
func Trash(r *web.Request) *web.Response     { return write(r, "trash") }
func Restore(r *web.Request) *web.Response   { return write(r, "restore") }

func RestoreRevision(r *web.Request) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "schemaRevision", "expectedDraft", "operationId", "locale", "changesJson", "clearJson") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	revisionID := r.PathValue("revision")
	id, err := entries.RestoreRevision(r, scope, typeID, docID, revisionID, entries.Input{
		SchemaRevision: form.SchemaRevision,
		ExpectedDraft:  form.ExpectedDraft,
		OperationID:    form.OperationID,
		Locale:         form.Locale,
	})
	if err != nil {
		return failure(err)
	}
	path := "/dashboard/content/" + typeID + "/" + id + "/edit"
	if form.Locale != "" {
		path += "?locale=" + form.Locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

type publishInput struct {
	SchemaRevision string `json:"schemaRevision"`
	ExpectedDraft  string `json:"expectedDraft"`
	Locale         string `json:"locale"`
	Mode           string `json:"mode"`
}

func (f *publishInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SchemaRevision, rule.Max(255)),
		rule.Field(&f.ExpectedDraft, rule.Max(255)),
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.Mode, rule.In("keep_draft", "replace_with_published")),
	)
}

func Publish(r *web.Request) *web.Response {
	form, err := r.Validate[publishInput]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	if err := entries.Publish(r, scope, typeID, docID, entries.Input{
		SchemaRevision: form.SchemaRevision,
		ExpectedDraft:  form.ExpectedDraft,
		Locale:         form.Locale,
	}); err != nil {
		return failure(err)
	}
	integrations.DispatchEvent(r, "content.published", map[string]any{
		"typeId":     typeID,
		"documentId": docID,
		"locale":     form.Locale,
	}, nil)
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if form.Locale != "" {
		path += "?locale=" + form.Locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func Unpublish(r *web.Request) *web.Response {
	form, err := r.Validate[publishInput]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	if err := entries.Unpublish(r, scope, typeID, docID, form.Mode, entries.Input{
		SchemaRevision: form.SchemaRevision,
		ExpectedDraft:  form.ExpectedDraft,
		Locale:         form.Locale,
	}); err != nil {
		return failure(err)
	}
	integrations.DispatchEvent(r, "content.unpublished", map[string]any{
		"typeId":     typeID,
		"documentId": docID,
		"locale":     form.Locale,
	}, nil)
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if form.Locale != "" {
		path += "?locale=" + form.Locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func Discard(r *web.Request) *web.Response {
	form, err := r.Validate[publishInput]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	if err := entries.DiscardDraft(r, scope, typeID, docID, entries.Input{
		SchemaRevision: form.SchemaRevision,
		ExpectedDraft:  form.ExpectedDraft,
		Locale:         form.Locale,
	}); err != nil {
		return failure(err)
	}
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if form.Locale != "" {
		path += "?locale=" + form.Locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func Preview(r *web.Request) *web.Response {
	query, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	doc, err := entries.BuildDraftPreview(r, scope, r.PathValue("type"), r.PathValue("document"), query.Locale)
	if err != nil {
		return failure(err)
	}
	return inertia.Render("entries/preview", inertia.Props{
		"document": doc,
	})
}

func Autosave(r *web.Request) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.JSON(map[string]any{"error": "Invalid autosave payload."}).WithStatus(http.StatusUnprocessableEntity)
	}
	if !rules.ContentFields(r, "schemaRevision", "expectedDraft", "operationId", "locale", "changesJson", "clearJson") {
		return web.JSON(map[string]any{"error": "Submit only the listed fields, once each."}).WithStatus(http.StatusUnprocessableEntity)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	result, err := entries.Autosave(r, scope, r.PathValue("type"), r.PathValue("document"), entries.Input{
		SchemaRevision: form.SchemaRevision,
		ExpectedDraft:  form.ExpectedDraft,
		OperationID:    form.OperationID,
		Locale:         form.Locale,
		ChangesJSON:    form.ChangesJSON,
		ClearJSON:      form.ClearJSON,
	})
	if err != nil {
		if errors.Is(err, models.ErrForbidden) {
			return web.JSON(map[string]any{"error": "Forbidden."}).WithStatus(http.StatusForbidden)
		}
		if errors.Is(err, models.ErrNotFound) {
			return web.JSON(map[string]any{"error": "Entry not found."}).WithStatus(http.StatusNotFound)
		}
		if errors.Is(err, models.ErrConflict) {
			return web.JSON(map[string]any{"error": err.Error(), "conflict": true}).WithStatus(http.StatusConflict)
		}
		var ve *models.ValidationError
		if errors.As(err, &ve) {
			return web.JSON(map[string]any{"error": ve.Message, "fields": ve.Fields}).WithStatus(http.StatusUnprocessableEntity)
		}
		if errors.Is(err, models.ErrInvalid) {
			return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
		}
		return web.Fail(err)
	}
	return web.JSON(result)
}

func write(r *web.Request, operation string) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "schemaRevision", "expectedDraft", "operationId", "locale", "changesJson", "clearJson") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	id, err := entries.Write(r, scope, typeID, r.PathValue("document"), operation, entries.Input{
		SchemaRevision: form.SchemaRevision, ExpectedDraft: form.ExpectedDraft, OperationID: form.OperationID,
		Locale: form.Locale, ChangesJSON: form.ChangesJSON, ClearJSON: form.ClearJSON,
	})
	if err != nil {
		return failure(err)
	}
	path := "/dashboard/content/" + typeID
	if operation != "trash" && operation != "restore" {
		path += "/" + id + "/edit"
		if form.Locale != "" {
			path += "?locale=" + form.Locale
		}
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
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
	if errors.Is(err, models.ErrConflict) || errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
