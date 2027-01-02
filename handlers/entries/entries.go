package entries

import (
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/date"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/editorial"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/posttypes"
	relactions "github.com/halowebid/halo-cms/actions/releases"
	siteactions "github.com/halowebid/halo-cms/actions/site"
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
	ExpectedVersion string `json:"expectedVersion"`
	SchemaRevision  string `json:"schemaRevision"`
	ExpectedDraft   string `json:"expectedDraft"`
	OperationID     string `json:"operationId"`
	Locale          string `json:"locale"`
	ChangesJSON     string `json:"changesJson"`
	ClearJSON       string `json:"clearJson"`
}

func (f *input) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SchemaRevision, rule.Required, rule.Max(255)),
		rule.Field(&f.ExpectedDraft, rule.Max(255)),
		rule.Field(&f.ExpectedVersion, rule.Max(20)),
		rule.Field(&f.OperationID, rule.Required, rule.Max(255)),
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.ChangesJSON, rule.Max(262144)),
		rule.Field(&f.ClearJSON, rule.Max(262144)),
	)
}

func readOnlyFieldIDs(pt models.PostType, scope models.AccessScope, locale string) []string {
	ids := []string{}
	for _, field := range pt.Fields {
		if !scope.CanEditFieldInLocale(pt.Key, field.Key, locale) {
			ids = append(ids, field.ID)
		}
	}
	return ids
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
		mediaAssets, err := entries.MediaOptions(r, scope, visibleType.Fields)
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
			edProps, err := loadEditorialProps(r, scope, id, entry.ID, entry.Locale)
			if err != nil {
				return failure(err)
			}
			allowPreview(r, entry.DraftID)
			props := inertia.Props{
				"contentActions":    scope.ActionsForType(visibleType.Key),
				"postType":          visibleType,
				"readOnlyFieldIds":  readOnlyFieldIDs(visibleType, scope, entry.Locale),
				"entry":             entry,
				"relationOptions":   relOptions,
				"mediaAssets":       mediaAssets,
				"inverseReferences": inverse,
				"inverseRelations":  inverseRelations,
				"revisions":         revisions,
			}
			for k, v := range edProps {
				props[k] = v
			}
			return inertia.Render("entries/edit", props)
		}
		return inertia.Render("entries/create", inertia.Props{"contentActions": scope.ActionsForType(visibleType.Key), "postType": visibleType, "readOnlyFieldIds": readOnlyFieldIDs(visibleType, scope, visibleType.DefaultLocale), "relationOptions": relOptions, "mediaAssets": mediaAssets})
	}
	items, hasMore, err := entries.List(r, scope, id, query.Search, query.Status, query.Page)
	if err != nil {
		return failure(err)
	}
	if items == nil {
		items = []models.Entry{}
	}
	matches, tooMany, err := entries.BulkMatches(r, scope, postType, query.Search, query.Status)
	if err != nil {
		return failure(err)
	}
	return inertia.Render("entries/index", inertia.Props{"bulkMatches": matches, "bulkLimitExceeded": tooMany, "contentActions": scope.ActionsForType(visibleType.Key), "postType": visibleType, "entries": items, "search": query.Search, "status": query.Status, "page": query.Page, "hasMore": hasMore})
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
	if _, allowed := scope.ForContentAction(postType.Key, "create"); !allowed {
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
	mediaAssets, err := entries.MediaOptions(r, scope, visibleType.Fields)
	if err != nil {
		return failure(err)
	}
	return inertia.Render("entries/create", inertia.Props{"contentActions": scope.ActionsForType(visibleType.Key), "postType": visibleType, "readOnlyFieldIds": readOnlyFieldIDs(visibleType, scope, visibleType.DefaultLocale), "relationOptions": relOptions, "mediaAssets": mediaAssets})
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
	mediaAssets, err := entries.MediaOptions(r, scope, visibleType.Fields)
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
	edProps, err := loadEditorialProps(r, scope, typeID, entry.ID, entry.Locale)
	if err != nil {
		return failure(err)
	}
	allowPreview(r, entry.DraftID)
	props := inertia.Props{
		"contentActions":    scope.ActionsForType(visibleType.Key),
		"postType":          visibleType,
		"readOnlyFieldIds":  readOnlyFieldIDs(visibleType, scope, entry.Locale),
		"entry":             entry,
		"relationOptions":   relOptions,
		"mediaAssets":       mediaAssets,
		"inverseReferences": inverse,
		"inverseRelations":  inverseRelations,
		"revisions":         revisions,
	}
	for k, v := range edProps {
		props[k] = v
	}
	return inertia.Render("entries/edit", props)
}

type pendingReleaseSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mode string `json:"mode"`
}

func loadEditorialProps(r *web.Request, scope models.AccessScope, typeID, docID, locale string) (inertia.Props, error) {
	review, err := editorial.GetReviewForType(r, typeID, docID, locale)
	if err != nil {
		return nil, err
	}
	comments, err := editorial.ListComments(r, docID, locale)
	if err != nil {
		return nil, err
	}
	wf, hasWorkflow, err := editorial.GetWorkflowForType(r, typeID)
	if err != nil {
		return nil, err
	}
	stages := editorial.DefaultStages()
	var workflowProp any
	if hasWorkflow {
		stages = wf.Stages
		workflowProp = wf
	}
	staff, err := editorial.ListAssignableStaff(r)
	if err != nil {
		return nil, err
	}
	allReleases, err := relactions.List(r, scope)
	if err != nil {
		return nil, err
	}
	pending := make([]pendingReleaseSummary, 0, len(allReleases))
	for _, rel := range allReleases {
		if rel.Status == models.ReleaseStatusPending {
			pending = append(pending, pendingReleaseSummary{ID: rel.ID, Name: rel.Name, Mode: rel.Mode})
		}
	}
	return inertia.Props{
		"editorialReview":   review,
		"editorialComments": comments,
		"editorialWorkflow": workflowProp,
		"editorialStages":   stages,
		"assignableStaff":   staff,
		"pendingReleases":   pending,
	}, nil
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

func Store(r *web.Request) *web.Response     { return write(r, "create") }
func Update(r *web.Request) *web.Response    { return write(r, "update") }
func Duplicate(r *web.Request) *web.Response { return write(r, "duplicate") }
func Trash(r *web.Request) *web.Response     { return write(r, "trash") }
func Restore(r *web.Request) *web.Response   { return write(r, "restore") }

type pruneRevisionsForm struct {
	RetentionDays int `json:"retentionDays"`
}

func (f *pruneRevisionsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.RetentionDays, rule.Required))
}

func PruneRevisions(r *web.Request) *web.Response {
	form, err := r.Validate[pruneRevisionsForm]()
	if err != nil {
		return web.Fail(err)
	}
	pruned, err := entries.PruneExpiredRevisions(r, accounts.Actor(r), form.RetentionDays)
	if err != nil {
		return failure(err)
	}
	return web.JSON(map[string]any{
		"pruned":        pruned,
		"retentionDays": form.RetentionDays,
	}).WithHeader("Cache-Control", "no-store")
}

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
	SchemaRevision    string `json:"schemaRevision"`
	ExpectedDraft     string `json:"expectedDraft"`
	ExpectedPublished string `json:"expectedPublished"`
	Locale            string `json:"locale"`
	Mode              string `json:"mode"`
}

func (f *publishInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SchemaRevision, rule.Max(255)),
		rule.Field(&f.ExpectedDraft, rule.Max(255)),
		rule.Field(&f.ExpectedPublished, rule.Max(255)),
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.Mode, rule.In("keep_draft", "replace_with_published")),
	)
}

func hasExpectedPublished(r *web.Request) bool {
	if r.IsJSON() {
		fields, err := r.JSON[map[string]json.RawMessage]()
		if err != nil {
			return false
		}
		value, ok := fields["expectedPublished"]
		if !ok || string(value) == "null" {
			return false
		}
		var revision string
		return json.Unmarshal(value, &revision) == nil
	}
	_, ok := r.PostForm["expectedPublished"]
	return ok
}

func Publish(r *web.Request) *web.Response {
	form, err := r.Validate[publishInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "schemaRevision", "expectedDraft", "expectedPublished", "locale", "mode") || !hasExpectedPublished(r) {
		return web.Invalid("form", "Submit the expected published revision.")
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	var prevSlug, prevTypeKey, prevDefLocale string
	if form.ExpectedPublished != "" {
		if pt, ptErr := posttypes.Get(r, typeID, true); ptErr == nil {
			prevTypeKey = pt.Key
			prevDefLocale = pt.DefaultLocale
			if oldDoc, oldErr := entries.GetPublishedBySlug(r, pt.Key, docID, form.Locale); oldErr == nil {
				prevSlug = oldDoc.Slug
			}
		}
	}
	if err := entries.Publish(r, scope, typeID, docID, entries.PublicationInput{
		ExpectedPublished: form.ExpectedPublished,
		Input: entries.Input{
			SchemaRevision: form.SchemaRevision,
			ExpectedDraft:  form.ExpectedDraft,
			Locale:         form.Locale,
		},
	}); err != nil {
		return failure(err)
	}
	if prevSlug != "" && prevTypeKey != "" {
		if newDoc, newErr := entries.GetPublishedBySlug(r, prevTypeKey, docID, form.Locale); newErr == nil && newDoc.Slug != "" && newDoc.Slug != prevSlug {
			oldPublicPath := siteactions.LocalizedPath("/content/"+url.PathEscape(prevTypeKey)+"/"+url.PathEscape(prevSlug), form.Locale, prevDefLocale)
			newPublicPath := siteactions.LocalizedPath("/content/"+url.PathEscape(prevTypeKey)+"/"+url.PathEscape(newDoc.Slug), form.Locale, prevDefLocale)
			_ = siteactions.RecordSlugRedirect(r, oldPublicPath, newPublicPath)
		}
	}
	payload := map[string]any{
		"typeId":     typeID,
		"documentId": docID,
		"locale":     form.Locale,
	}
	integrations.DispatchEvent(r, "content.published", payload, nil)
	integrations.DispatchEvent(r, "entry.publish", payload, nil)
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if form.Locale != "" {
		path += "?locale=" + form.Locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func TrashTranslation(r *web.Request) *web.Response {
	return changeTranslationTrash(r, true)
}

func RestoreTranslation(r *web.Request) *web.Response {
	return changeTranslationTrash(r, false)
}

func changeTranslationTrash(r *web.Request, trash bool) *web.Response {
	form, err := r.Validate[publishInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "schemaRevision", "expectedDraft", "expectedPublished", "locale") || !hasExpectedPublished(r) {
		return web.Invalid("form", "Submit the expected published revision.")
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID, docID := r.PathValue("type"), r.PathValue("document")
	input := entries.PublicationInput{ExpectedPublished: form.ExpectedPublished, Input: entries.Input{SchemaRevision: form.SchemaRevision, ExpectedDraft: form.ExpectedDraft, Locale: form.Locale}}
	if trash {
		err = entries.TrashTranslation(r, scope, typeID, docID, input)
	} else {
		err = entries.RestoreTranslation(r, scope, typeID, docID, input)
	}
	if err != nil {
		return failure(err)
	}
	if trash && form.ExpectedPublished != "" {
		dispatchUnpublished(r, typeID, docID, form.Locale)
	}
	return web.Redirect("/dashboard/content/" + typeID + "/" + docID + "/edit?locale=" + url.QueryEscape(form.Locale)).WithStatus(http.StatusSeeOther)
}

func Unpublish(r *web.Request) *web.Response {
	form, err := r.Validate[publishInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "schemaRevision", "expectedDraft", "expectedPublished", "locale", "mode") || !hasExpectedPublished(r) {
		return web.Invalid("form", "Submit the expected published revision.")
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	if err := entries.Unpublish(r, scope, typeID, docID, form.Mode, entries.PublicationInput{
		ExpectedPublished: form.ExpectedPublished,
		Input: entries.Input{
			SchemaRevision: form.SchemaRevision,
			ExpectedDraft:  form.ExpectedDraft,
			Locale:         form.Locale,
		},
	}); err != nil {
		return failure(err)
	}
	dispatchUnpublished(r, typeID, docID, form.Locale)
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if form.Locale != "" {
		path += "?locale=" + form.Locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func dispatchUnpublished(r *web.Request, typeID, docID, locale string) {
	payload := map[string]any{
		"typeId":     typeID,
		"documentId": docID,
		"locale":     locale,
	}
	integrations.DispatchEvent(r, "content.unpublished", payload, nil)
	integrations.DispatchEvent(r, "entry.unpublish", payload, nil)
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
	payload := map[string]any{"typeId": typeID, "documentId": docID, "locale": form.Locale}
	if pt, ptErr := posttypes.Get(r, typeID, true); ptErr == nil {
		payload["typeKey"] = pt.Key
	}
	integrations.DispatchEvent(r, "entry.discard", payload, nil)
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if form.Locale != "" {
		path += "?locale=" + form.Locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

type discardLocalesForm struct {
	SchemaRevision string `json:"schemaRevision"`
	LocalesCSV     string `json:"localesCsv"`
}

func (f *discardLocalesForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SchemaRevision, rule.Max(64)),
		rule.Field(&f.LocalesCSV, rule.Max(512)),
	)
}

func DiscardLocales(r *web.Request) *web.Response {
	form, err := r.Validate[discardLocalesForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	var locales []string
	for _, part := range strings.Split(form.LocalesCSV, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			locales = append(locales, trimmed)
		}
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	res, err := entries.DiscardLocales(r, scope, typeID, docID, form.SchemaRevision, locales)
	if err != nil {
		return failure(err)
	}
	payload := map[string]any{"typeId": typeID, "documentId": docID, "discardedLocales": res.DiscardedLocales, "skippedLocales": res.SkippedLocales}
	if pt, ptErr := posttypes.Get(r, typeID, true); ptErr == nil {
		payload["typeKey"] = pt.Key
	}
	integrations.DispatchEvent(r, "entry.discard", payload, nil)
	if r.IsJSON() || strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json") {
		return web.JSON(res).WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect("/dashboard/content/" + typeID + "/" + docID + "/edit").WithStatus(http.StatusSeeOther)
}

type previewQuery struct {
	Locale   string `json:"locale"`
	Revision string `json:"revision"`
}

func (f *previewQuery) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Locale, rule.Max(64)), rule.Field(&f.Revision, rule.Max(255)))
}

type previewGrant struct {
	Revision string
	Expires  int64
}

func allowPreview(r *web.Request, revision string) {
	r.Session().Put("draftPreview", previewGrant{Revision: revision, Expires: date.Now(r).Add(10 * time.Minute).Unix()})
}

func isCrossOriginPreview(r *web.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		return true
	}
	reqHost := strings.TrimSpace(r.Host)
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Host == "" {
			return true
		}
		if reqHost != "" && !strings.EqualFold(parsed.Host, reqHost) {
			return true
		}
	}
	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" && reqHost != "" {
		if parsed, err := url.Parse(referer); err == nil && parsed.Host != "" && !strings.EqualFold(parsed.Host, reqHost) {
			return true
		}
	}
	return false
}

func previewEditPath(typeID, docID, locale string) string {
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if locale != "" {
		path += "?locale=" + url.QueryEscape(locale)
	}
	return path
}

func Preview(r *web.Request) *web.Response {
	if isCrossOriginPreview(r) {
		return web.Abort(http.StatusForbidden).
			WithHeader("Cache-Control", "private, no-store").
			WithHeader("X-Robots-Tag", "noindex, nofollow")
	}
	query, err := r.Query[previewQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	grant, ok := r.Session().Value[previewGrant]("draftPreview")
	if !ok || query.Revision == "" || grant.Revision != query.Revision || grant.Expires <= date.Now(r).Unix() {
		return web.Abort(http.StatusNotFound).
			WithHeader("Cache-Control", "private, no-store").
			WithHeader("X-Robots-Tag", "noindex, nofollow")
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	doc, err := entries.BuildDraftPreview(r, scope, typeID, docID, query.Locale, query.Revision)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) || errors.Is(err, models.ErrInvalid) {
			return inertia.Render("entries/preview", inertia.Props{
				"document":     nil,
				"previewError": "This preview route or locale is not available yet. Return to the editor to create or save it.",
				"editPath":     previewEditPath(typeID, docID, ""),
			}).WithStatus(http.StatusNotFound).
				WithHeader("Cache-Control", "private, no-store").
				WithHeader("X-Robots-Tag", "noindex, nofollow")
		}
		return failure(err)
	}
	return inertia.Render("entries/preview", inertia.Props{
		"document": doc,
		"editPath": previewEditPath(typeID, docID, doc.Locale),
	}).WithHeader("Cache-Control", "private, no-store").WithHeader("X-Robots-Tag", "noindex, nofollow")
}

func LivePreview(r *web.Request) *web.Response {
	if isCrossOriginPreview(r) {
		return web.JSON(map[string]any{
			"error":       "Cross-origin preview requests are not permitted.",
			"code":        "CROSS_ORIGIN_FORBIDDEN",
			"recoverable": false,
		}).WithStatus(http.StatusForbidden).
			WithHeader("Cache-Control", "private, no-store").
			WithHeader("X-Robots-Tag", "noindex, nofollow")
	}
	query, err := r.Query[previewQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	editPath := previewEditPath(typeID, docID, query.Locale)
	grant, ok := r.Session().Value[previewGrant]("draftPreview")
	if !ok || query.Revision == "" || grant.Revision != query.Revision {
		return web.JSON(map[string]any{
			"error":       "Preview session is not active for this revision.",
			"code":        "PREVIEW_UNAVAILABLE",
			"recoverable": true,
			"editPath":    editPath,
		}).WithStatus(http.StatusNotFound).
			WithHeader("Cache-Control", "private, no-store").
			WithHeader("X-Robots-Tag", "noindex, nofollow")
	}
	if grant.Expires <= date.Now(r).Unix() {
		return web.JSON(map[string]any{
			"error":       "Preview session expired. Reopen preview from the editor.",
			"code":        "PREVIEW_EXPIRED",
			"recoverable": true,
			"editPath":    editPath,
		}).WithStatus(http.StatusNotFound).
			WithHeader("Cache-Control", "private, no-store").
			WithHeader("X-Robots-Tag", "noindex, nofollow")
	}
	doc, err := entries.BuildDraftPreview(r, scope, typeID, docID, query.Locale, query.Revision)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) || errors.Is(err, models.ErrInvalid) {
			return web.JSON(map[string]any{
				"error":       "Preview target or locale is not available.",
				"code":        "PREVIEW_ROUTE_MISSING",
				"recoverable": true,
				"editPath":    previewEditPath(typeID, docID, ""),
			}).WithStatus(http.StatusNotFound).
				WithHeader("Cache-Control", "private, no-store").
				WithHeader("X-Robots-Tag", "noindex, nofollow")
		}
		return failure(err)
	}
	return web.JSON(map[string]any{"document": doc}).
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Robots-Tag", "noindex, nofollow")
}

func ClosePreview(r *web.Request) *web.Response {
	r.Session().Forget("draftPreview")
	if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json") {
		return web.JSON(map[string]any{"closed": true}).
			WithHeader("Cache-Control", "private, no-store")
	}
	return web.Redirect("/dashboard/content/"+r.PathValue("type")).
		WithStatus(http.StatusSeeOther).
		WithHeader("Cache-Control", "private, no-store")
}

type bulkActionForm struct {
	ExpectedVersionsJSON string `json:"expectedVersionsJson"`
	Action               string `json:"action"`
	Locale               string `json:"locale"`
	DocumentIDsCSV       string `json:"documentIdsCsv"`
}

func (f *bulkActionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Action, rule.Required, rule.In("publish", "unpublish", "trash", "restore")),
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.DocumentIDsCSV, rule.Required, rule.Max(4096)),
		rule.Field(&f.ExpectedVersionsJSON, rule.Max(8192)),
	)
}

func Bulk(r *web.Request) *web.Response {
	form, err := r.Validate[bulkActionForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	var ids []string
	for _, part := range strings.Split(form.DocumentIDsCSV, ",") {
		if id := strings.TrimSpace(part); id != "" {
			ids = append(ids, id)
		}
	}
	var versions map[string]int64
	if form.ExpectedVersionsJSON != "" {
		var submitted map[string]*int64
		if err := json.Unmarshal([]byte(form.ExpectedVersionsJSON), &submitted); err != nil || submitted == nil || len(submitted) != len(ids) {
			return web.Invalid("form", "Refresh the list and select the entries again.")
		}
		versions = make(map[string]int64, len(ids))
		for _, id := range ids {
			version := submitted[id]
			if version == nil || *version < 0 {
				return web.Invalid("form", "Refresh the list and select the entries again.")
			}
			versions[id] = *version
		}
	}
	res, err := entries.BulkExecute(r, scope, r.PathValue("type"), entries.BulkInput{
		ExpectedVersions: versions,
		Action:           form.Action,
		Locale:           form.Locale,
		DocumentIDs:      ids,
	})
	if err != nil {
		return failure(err)
	}
	if r.Header.Get("X-Inertia") != "" {
		stale := 0
		for _, outcome := range res.Outcomes {
			if outcome.Status == "stale" {
				stale++
			}
		}
		inertia.Flash(r, "bulkResult", fmt.Sprintf("Entries: %d updated, %d stale, %d failed.", res.Succeeded, stale, res.Failed-stale))
		return web.Redirect("/dashboard/content/"+r.PathValue("type")).WithStatus(http.StatusSeeOther).WithHeader("Cache-Control", "no-store")
	}
	return web.JSON(res).WithHeader("Cache-Control", "no-store")
}

type fillLocaleQuery struct {
	SourceLocale string `json:"sourceLocale"`
	TargetLocale string `json:"targetLocale"`
}

func (q *fillLocaleQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.SourceLocale, rule.Required, rule.Max(64)),
		rule.Field(&q.TargetLocale, rule.Required, rule.Max(64)),
	)
}

func FillFromLocale(r *web.Request) *web.Response {
	query, err := r.Query[fillLocaleQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	preview, err := entries.FillFromLocale(r, scope, r.PathValue("type"), r.PathValue("document"), query.SourceLocale, query.TargetLocale)
	if err != nil {
		return failure(err)
	}
	return web.JSON(preview).WithHeader("Cache-Control", "no-store")
}

type permanentDeleteForm struct {
	ConfirmID string `json:"confirmId"`
}

func (f *permanentDeleteForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ConfirmID, rule.Required, rule.Max(64)))
}

func PermanentDelete(r *web.Request) *web.Response {
	confirmID := strings.TrimSpace(r.URL.Query().Get("confirmId"))
	if confirmID == "" {
		if form, err := r.Validate[permanentDeleteForm](); err == nil {
			confirmID = form.ConfirmID
		}
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := entries.PermanentDelete(r, scope, r.PathValue("type"), r.PathValue("document"), confirmID); err != nil {
		return failure(err)
	}
	return web.NoContent().WithHeader("Cache-Control", "no-store")
}

func DuplicatePlan(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	plan, err := entries.InspectDuplication(r, scope, r.PathValue("type"), r.PathValue("document"), r.URL.Query().Get("locale"))
	if err != nil {
		return failure(err)
	}
	return web.JSON(plan).WithHeader("Cache-Control", "no-store")
}

type guidedDuplicateForm struct {
	Locale        string `json:"locale"`
	Auto          bool   `json:"auto"`
	OverridesJSON string `json:"overridesJson"`
	ClearCSV      string `json:"clearCsv"`
	OperationID   string `json:"operationId"`
}

func (f *guidedDuplicateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.OverridesJSON, rule.Max(65536)),
		rule.Field(&f.ClearCSV, rule.Max(2048)),
		rule.Field(&f.OperationID, rule.Max(128)),
	)
}

func GuidedDuplicate(r *web.Request) *web.Response {
	form, err := r.Validate[guidedDuplicateForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	overrides := map[string]json.RawMessage{}
	if strings.TrimSpace(form.OverridesJSON) != "" {
		if err := json.Unmarshal([]byte(form.OverridesJSON), &overrides); err != nil {
			return web.Invalid("overridesJson", "Submit valid JSON object for overrides.")
		}
	}
	var clearFields []string
	if strings.TrimSpace(form.ClearCSV) != "" {
		for _, p := range strings.Split(form.ClearCSV, ",") {
			if k := strings.TrimSpace(p); k != "" {
				clearFields = append(clearFields, k)
			}
		}
	}
	newID, err := entries.GuidedDuplicate(r, scope, r.PathValue("type"), r.PathValue("document"), entries.GuidedDuplicateInput{
		Locale:      form.Locale,
		Auto:        form.Auto,
		Overrides:   overrides,
		ClearFields: clearFields,
		OperationID: form.OperationID,
	})
	if err != nil {
		return failure(err)
	}
	return web.JSON(map[string]any{"documentId": newID}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func Autosave(r *web.Request) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.JSON(map[string]any{"error": "Invalid autosave payload."}).WithStatus(http.StatusUnprocessableEntity)
	}
	if !rules.ContentFields(r, "schemaRevision", "expectedDraft", "expectedVersion", "operationId", "locale", "changesJson", "clearJson") {
		return web.JSON(map[string]any{"error": "Submit only the listed fields, once each."}).WithStatus(http.StatusUnprocessableEntity)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	result, err := entries.Autosave(r, scope, r.PathValue("type"), r.PathValue("document"), entries.Input{
		SchemaRevision:  form.SchemaRevision,
		ExpectedDraft:   form.ExpectedDraft,
		ExpectedVersion: form.ExpectedVersion,
		OperationID:     form.OperationID,
		Locale:          form.Locale,
		ChangesJSON:     form.ChangesJSON,
		ClearJSON:       form.ClearJSON,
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
	allowPreview(r, result.DraftID)
	return web.JSON(result)
}

func write(r *web.Request, operation string) *web.Response {
	form, err := r.Validate[input]()
	if err != nil {
		return web.Fail(err)
	}
	fields := []string{"schemaRevision", "expectedDraft", "operationId", "locale", "changesJson", "clearJson"}
	lifecycle := operation == "trash" || operation == "restore"
	if lifecycle {
		fields = append(fields, "expectedVersion")
	}
	if !rules.ContentFields(r, fields...) {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	id, err := entries.Write(r, scope, typeID, r.PathValue("document"), operation, entries.Input{
		SchemaRevision: form.SchemaRevision, ExpectedDraft: form.ExpectedDraft, ExpectedVersion: form.ExpectedVersion, OperationID: form.OperationID,
		Locale: form.Locale, ChangesJSON: form.ChangesJSON, ClearJSON: form.ClearJSON,
	})
	if err != nil {
		if lifecycle && errors.Is(err, models.ErrConflict) {
			return web.Abort(http.StatusConflict)
		}
		return failure(err)
	}
	if operation == "create" || operation == "update" {
		payload := map[string]any{"typeId": typeID, "documentId": id, "locale": form.Locale}
		if pt, ptErr := posttypes.Get(r, typeID, true); ptErr == nil {
			payload["typeKey"] = pt.Key
		}
		integrations.DispatchEvent(r, "entry."+operation, payload, nil)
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
