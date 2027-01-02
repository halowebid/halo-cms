package entries

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type RenderedField struct {
	Key   string          `json:"key"`
	Label string          `json:"label"`
	Kind  string          `json:"kind"`
	Value json.RawMessage `json:"value"`
	HTML  string          `json:"html,omitempty"`
}

type RenderedDocument struct {
	DocumentID       string          `json:"documentId"`
	TypeID           string          `json:"typeId"`
	TypeKey          string          `json:"typeKey"`
	TypeLabel        string          `json:"typeLabel"`
	TypePlural       string          `json:"typePlural"`
	Title            string          `json:"title"`
	Slug             string          `json:"slug"`
	Locale           string          `json:"locale"`
	Status           string          `json:"status"`
	PublicationState string          `json:"publicationState"`
	IsPreview        bool            `json:"isPreview"`
	Description      string          `json:"description,omitempty"`
	SEOTitle         string          `json:"seoTitle,omitempty"`
	SEODescription   string          `json:"seoDescription,omitempty"`
	Fields           []RenderedField `json:"fields"`
}

type PublishedSummary struct {
	DocumentID  string `json:"documentId"`
	Title       string `json:"title"`
	Slug        string `json:"slug"`
	Locale      string `json:"locale"`
	Description string `json:"description,omitempty"`
}

func loadRevisionValues(ctx context.Context, variantID, revID string) (map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if revID == "" {
		return values, nil
	}
	r, err := db.Table("content_revisions").WhereEq("id", revID).WhereEq("variant_id", variantID).First[revision](ctx)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(r.Payload), &values); err != nil {
		return nil, err
	}
	return values, nil
}

type PublicationInput struct {
	Input
	ExpectedPublished string
}

func Publish(ctx context.Context, scope models.AccessScope, typeID, docID string, input PublicationInput) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		return PublishInTx(ctx, scope, typeID, docID, input)
	})
}

func CheckPublishGate(ctx context.Context, typeID, docID, locale string) error {
	binding, err := db.Table("editorial_workflow_types").
		Select("workflow_id").
		WhereEq("type_id", typeID).
		First[struct {
		WorkflowID string `db:"workflow_id"`
	}](ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	wf, err := db.Table("editorial_workflows").
		Select("id", "required_publish_stage").
		WhereEq("id", binding.WorkflowID).
		First[struct {
		ID                   string `db:"id"`
		RequiredPublishStage string `db:"required_publish_stage"`
	}](ctx)
	if db.IsNotFound(err) || wf.RequiredPublishStage == "" {
		return nil
	}
	if err != nil {
		return err
	}
	rev, err := db.Table("editorial_reviews").
		Select("workflow_id", "stage").
		WhereEq("document_id", docID).
		WhereEq("locale", locale).
		First[struct {
		WorkflowID string `db:"workflow_id"`
		Stage      string `db:"stage"`
	}](ctx)
	if db.IsNotFound(err) {
		return invalid("This entry must reach the required review stage before publishing.")
	}
	if err != nil {
		return err
	}
	if rev.Stage != wf.RequiredPublishStage || (rev.WorkflowID != "" && rev.WorkflowID != wf.ID) {
		return invalid("This entry must reach the required review stage before publishing.")
	}
	return nil
}

func PublishInTx(ctx context.Context, scope models.AccessScope, typeID, docID string, input PublicationInput) error {
	if !scope.CanPublishContent {
		return models.ErrForbidden
	}
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return err
	}
	referenceScope := scope
	scope, allowed := scope.ForContentAction(pt.Key, "publish")
	if !allowed {
		return models.ErrForbidden
	}
	if input.SchemaRevision == "" || input.SchemaRevision != pt.ActiveID {
		return conflict("The active schema has changed.")
	}
	if err := lockPublicationSchema(ctx, typeID, pt.ActiveID); err != nil {
		return err
	}
	row, err := findDocument(ctx, typeID, docID)
	if err != nil {
		return err
	}
	scope = scope.ForCreator(row.Creator)
	if scope.OwnContentOnly && row.Creator != scope.Actor {
		return models.ErrNotFound
	}
	if row.Status != "draft" {
		return invalid("Restore this entry from trash before publishing.")
	}
	locale, isDefault, err := resolveLocale(pt, input.Locale)
	if err != nil {
		return err
	}
	if !scope.CanAccessLocale(pt.Key, locale) {
		return models.ErrForbidden
	}
	v, err := findVariant(ctx, docID, locale)
	if err != nil {
		return err
	}
	if v.DraftID == "" {
		return invalid("Save a draft before publishing this locale.")
	}
	if input.ExpectedVersion != "" && input.ExpectedVersion != strconv.Itoa(v.Version) {
		return conflict("The entry has changed.")
	}
	if input.ExpectedDraft == "" || input.ExpectedDraft != v.DraftID {
		return conflict("The draft has changed.")
	}
	if input.ExpectedPublished != v.PublishedID {
		return conflict("The published revision has changed.")
	}
	if err := CheckPublishGate(ctx, typeID, docID, locale); err != nil {
		return err
	}
	values, err := loadRevisionValues(ctx, v.ID, v.DraftID)
	if err != nil {
		return err
	}
	sharedPublishedID := ""
	if !isDefault {
		def, err := findVariant(ctx, docID, defaultLocaleFor(pt))
		if err != nil {
			return err
		}
		if def.PublishedID == "" {
			return invalid("Publish the default locale before publishing a translation.")
		}
		published, err := loadRevisionValues(ctx, def.ID, def.PublishedID)
		if err != nil {
			return err
		}
		draft, err := loadRevisionValues(ctx, def.ID, def.DraftID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(mergeSharedAndLocalized(pt.Fields, draft, nil), mergeSharedAndLocalized(pt.Fields, published, nil)) {
			return conflict("Publish shared changes in the default locale first.")
		}
		sharedPublishedID = def.PublishedID
		values = mergeSharedAndLocalized(pt.Fields, published, values)
	}
	fieldErrors := models.FieldErrors{}
	if err := savePasswords(ctx, pt.Fields, docID, nil); err != nil {
		return err
	}
	if err := (fieldValidator{}).validateScope(pt.Fields, values, "", fieldErrors, true); err != nil {
		return err
	}
	if len(fieldErrors) > 0 {
		return &models.ValidationError{Message: "Fix the highlighted fields and try again.", Fields: fieldErrors}
	}
	if err := checkPublishedRouteOwnership(ctx, pt, docID, locale, isDefault, slugFor(pt.Fields, values, docID)); err != nil {
		return err
	}
	_, refs, err := validateAndCollectReferences(ctx, referenceScope, pt.Fields, values)
	if err != nil {
		return err
	}
	if hasMediaField(pt.Fields) {
		hashes := make(map[string]string, len(refs))
		for _, ref := range refs {
			hashes[ref.AssetID] = ref.SHA256
		}
		// Lock shared assets in the same order for concurrent publications.
		for _, id := range slices.Sorted(maps.Keys(hashes)) {
			if err := mediaactions.VerifyForPublication(ctx, id, hashes[id]); err != nil {
				return err
			}
		}
	}
	now := date.Now(ctx).UTC()
	pubUpdate := db.Values{
		"published_id":        v.DraftID,
		"shared_published_id": sharedPublishedID,
		"published_at":        now,
		"version":             v.Version + 1,
	}
	if v.FirstPublishedAt == nil {
		pubUpdate["first_published_at"] = now
	}
	count, err := db.Table("document_variants").
		WhereEq("id", v.ID).
		WhereEq("draft_id", v.DraftID).
		WhereEq("published_id", v.PublishedID).
		WhereEq("version", v.Version).
		Update(ctx, pubUpdate)
	if err != nil {
		return err
	}
	if count != 1 {
		return conflict("The draft has changed.")
	}
	if input.SkipHistory && v.PublishedID != "" && v.PublishedID != v.DraftID {
		if err := pruneSupersededRevisionInTx(ctx, v.ID, docID, v.PublishedID); err != nil {
			return err
		}
	}
	_, err = db.Table("documents").WhereEq("id", docID).Update(ctx, db.Values{"updated_at": now})
	return err
}

func checkPublishedRouteOwnership(ctx context.Context, pt models.PostType, docID, locale string, isDefault bool, slug string) error {
	docs, err := db.Table("documents").WhereEq("type_id", pt.ID).WhereEq("status", "draft").LockForUpdate().Get[document](ctx)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if doc.ID == docID {
			continue
		}
		v, err := db.Table("document_variants").WhereEq("document_id", doc.ID).WhereEq("locale", locale).LockForUpdate().First[variant](ctx)
		if db.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if v.PublishedID == "" {
			continue
		}
		published, err := db.Table("content_revisions").WhereEq("id", v.PublishedID).WhereEq("variant_id", v.ID).LockForUpdate().First[revision](ctx)
		if err != nil {
			return err
		}
		values := map[string]json.RawMessage{}
		if err := json.Unmarshal([]byte(published.Payload), &values); err != nil {
			return err
		}
		if !isDefault {
			if v.SharedPublishedID == "" {
				continue
			}
			def, err := db.Table("document_variants").WhereEq("document_id", doc.ID).WhereEq("locale", defaultLocaleFor(pt)).LockForUpdate().First[variant](ctx)
			if db.IsNotFound(err) {
				continue
			}
			if err != nil {
				return err
			}
			sharedRevision, err := db.Table("content_revisions").WhereEq("id", v.SharedPublishedID).WhereEq("variant_id", def.ID).LockForUpdate().First[revision](ctx)
			if db.IsNotFound(err) {
				continue
			}
			if err != nil {
				return err
			}
			shared := map[string]json.RawMessage{}
			if err := json.Unmarshal([]byte(sharedRevision.Payload), &shared); err != nil {
				return err
			}
			values = mergeSharedAndLocalized(pt.Fields, shared, values)
		}
		siblingSlug := slugFor(pt.Fields, values, doc.ID)
		if strings.ToLower(slug) == strings.ToLower(siblingSlug) || slug == doc.ID || docID == siblingSlug {
			return conflict("This published route is already in use.")
		}
	}
	return nil
}

func lockPublicationSchema(ctx context.Context, typeID, activeID string) error {
	_, err := db.Table("post_types").WhereEq("id", typeID).WhereEq("active_id", activeID).Update(ctx, db.Values{"active_id": activeID})
	if err != nil {
		return err
	}
	current, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return err
	}
	if current.ActiveID != activeID {
		return conflict("The active schema has changed.")
	}
	return nil
}

func Unpublish(ctx context.Context, scope models.AccessScope, typeID, docID, mode string, input PublicationInput) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		return UnpublishInTx(ctx, scope, typeID, docID, mode, input)
	})
}

func UnpublishInTx(ctx context.Context, scope models.AccessScope, typeID, docID, mode string, input PublicationInput) error {
	if !scope.CanPublishContent {
		return models.ErrForbidden
	}
	if mode == "" {
		mode = "keep_draft"
	}
	if mode != "keep_draft" && mode != "replace_with_published" {
		return invalid("Invalid unpublish mode.")
	}
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return err
	}
	referenceScope := scope
	scope, allowed := scope.ForContentAction(pt.Key, "publish")
	if !allowed {
		return models.ErrForbidden
	}
	row, err := findDocument(ctx, typeID, docID)
	if err != nil {
		return err
	}
	scope = scope.ForCreator(row.Creator)
	if scope.OwnContentOnly && row.Creator != scope.Actor {
		return models.ErrNotFound
	}
	locale, isDefault, err := resolveLocale(pt, input.Locale)
	if err != nil {
		return err
	}
	if !scope.CanAccessLocale(pt.Key, locale) {
		return models.ErrForbidden
	}
	v, err := findVariant(ctx, docID, locale)
	if err != nil {
		return err
	}
	if v.PublishedID == "" {
		return invalid("This entry is not currently published.")
	}
	if input.ExpectedVersion != "" && input.ExpectedVersion != strconv.Itoa(v.Version) {
		return conflict("The entry has changed.")
	}
	if input.ExpectedDraft == "" || input.ExpectedDraft != v.DraftID {
		return conflict("The draft has changed.")
	}
	if input.SchemaRevision == "" || input.SchemaRevision != pt.ActiveID {
		return conflict("The active schema has changed.")
	}
	if err := lockPublicationSchema(ctx, typeID, pt.ActiveID); err != nil {
		return err
	}
	if input.ExpectedPublished != v.PublishedID {
		return conflict("The published revision has changed.")
	}
	now := date.Now(ctx).UTC()
	nextDraftID := v.DraftID
	if mode == "replace_with_published" && v.DraftID != v.PublishedID {
		pubValues, err := loadRevisionValues(ctx, v.ID, v.PublishedID)
		if err != nil {
			return err
		}
		claimFields := pt.Fields
		if !isDefault {
			claimFields = localizedFieldsOnly(pt.Fields)
		}
		refs, mediaRefs, err := validateAndCollectReferences(ctx, referenceScope, claimFields, pubValues)
		if err != nil {
			return err
		}
		if err := syncUniqueClaims(ctx, typeID, docID, locale, claimFields, pubValues); err != nil {
			return err
		}
		newRevID, err := nanoid.New()
		if err != nil {
			return err
		}
		payload, _ := json.Marshal(pubValues)
		if err := db.Table("content_revisions").Insert(ctx, db.Values{
			"id":         newRevID,
			"variant_id": v.ID,
			"schema_id":  pt.ActiveID,
			"parent_id":  v.DraftID,
			"payload":    string(payload),
			"origin":     "unpublish_replace",
			"actor":      scope.Actor,
			"created_at": now,
		}); err != nil {
			return err
		}
		if err := posttypes.ProjectRevision(ctx, pt, newRevID, pubValues); err != nil {
			return err
		}
		if err := writeRevisionReferences(ctx, newRevID, docID, refs, mediaRefs); err != nil {
			return err
		}
		nextDraftID = newRevID
		if isDefault {
			if _, err := db.Table("documents").WhereEq("id", docID).Update(ctx, db.Values{
				"title":      titleFor(pt.Fields, pubValues),
				"updated_at": now,
			}); err != nil {
				return err
			}
		}
	}
	count, err := db.Table("document_variants").
		WhereEq("id", v.ID).
		WhereEq("draft_id", v.DraftID).
		WhereEq("published_id", v.PublishedID).
		WhereEq("version", v.Version).
		Update(ctx, db.Values{
			"draft_id":            nextDraftID,
			"published_id":        "",
			"shared_published_id": "",
			"published_at":        nil,
			"version":             v.Version + 1,
		})
	if err != nil {
		return err
	}
	if count != 1 {
		return conflict("The draft has changed.")
	}
	return nil
}

func DiscardDraft(ctx context.Context, scope models.AccessScope, typeID, docID string, input Input) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		scope, allowed := scope.ForContentAction(pt.Key, "update")
		if !allowed {
			return models.ErrForbidden
		}
		row, err := findDocument(ctx, typeID, docID)
		if err != nil {
			return err
		}
		scope = scope.ForCreator(row.Creator)
		if scope.OwnContentOnly && row.Creator != scope.Actor {
			return models.ErrNotFound
		}
		locale, isDefault, err := resolveLocale(pt, input.Locale)
		if err != nil {
			return err
		}
		if !scope.CanAccessLocale(pt.Key, locale) {
			return models.ErrForbidden
		}
		v, err := findVariant(ctx, docID, locale)
		if err != nil {
			return err
		}
		if v.PublishedID == "" {
			return invalid("Only published entries can discard uncommitted draft changes.")
		}
		if input.ExpectedDraft != "" && input.ExpectedDraft != v.DraftID {
			return conflict("The draft has changed.")
		}
		if v.DraftID == v.PublishedID {
			return nil
		}
		pubValues, err := loadRevisionValues(ctx, v.ID, v.PublishedID)
		if err != nil {
			return err
		}
		claimFields := pt.Fields
		if !isDefault {
			claimFields = localizedFieldsOnly(pt.Fields)
		}
		if err := syncUniqueClaims(ctx, typeID, docID, locale, claimFields, pubValues); err != nil {
			return err
		}
		count, err := db.Table("document_variants").
			WhereEq("id", v.ID).
			WhereEq("version", v.Version).
			Update(ctx, db.Values{
				"draft_id": v.PublishedID,
				"version":  v.Version + 1,
			})
		if err != nil {
			return err
		}
		if count != 1 {
			return conflict("The draft has changed.")
		}
		if isDefault {
			_, err = db.Table("documents").WhereEq("id", docID).Update(ctx, db.Values{
				"title":      titleFor(pt.Fields, pubValues),
				"updated_at": date.Now(ctx).UTC(),
			})
			return err
		}
		return nil
	})
}

type DiscardLocalesResult struct {
	DiscardedLocales []string `json:"discardedLocales"`
	SkippedLocales   []string `json:"skippedLocales"`
}

// DiscardLocales discards uncommitted drafts across one or more locales (Scenario 21).
// Refuses when none of the requested locales has a published counterpart; on mixed requests,
// resets only locales with a live version and preserves draft-only translations untouched.
func DiscardLocales(ctx context.Context, scope models.AccessScope, typeID, docID, schemaRevision string, requestedLocales []string) (DiscardLocalesResult, error) {
	result := DiscardLocalesResult{
		DiscardedLocales: []string{},
		SkippedLocales:   []string{},
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		scope, allowed := scope.ForContentAction(pt.Key, "update")
		if !allowed {
			return models.ErrForbidden
		}
		if schemaRevision != "" && schemaRevision != pt.ActiveID {
			return conflict("The active schema has changed.")
		}
		row, err := findDocument(ctx, typeID, docID)
		if err != nil {
			return err
		}
		scope = scope.ForCreator(row.Creator)
		if scope.OwnContentOnly && row.Creator != scope.Actor {
			return models.ErrNotFound
		}

		targets := make([]string, 0, len(requestedLocales))
		if len(requestedLocales) == 0 {
			if len(pt.Locales) > 0 {
				targets = append(targets, pt.Locales...)
			} else {
				targets = append(targets, "")
			}
		} else {
			for _, raw := range requestedLocales {
				loc, _, err := resolveLocale(pt, strings.TrimSpace(raw))
				if err != nil {
					return err
				}
				if !slices.Contains(targets, loc) {
					targets = append(targets, loc)
				}
			}
		}

		type candidate struct {
			locale    string
			isDefault bool
			v         variant
		}
		var discardable []candidate
		defLoc := defaultLocaleFor(pt)

		for _, loc := range targets {
			v, vErr := findVariant(ctx, docID, loc)
			if vErr != nil {
				if vErr == models.ErrNotFound {
					result.SkippedLocales = append(result.SkippedLocales, loc)
					continue
				}
				return vErr
			}
			if v.PublishedID == "" {
				result.SkippedLocales = append(result.SkippedLocales, loc)
				continue
			}
			discardable = append(discardable, candidate{
				locale:    loc,
				isDefault: len(pt.Locales) == 0 || loc == defLoc,
				v:         v,
			})
		}

		if len(discardable) == 0 {
			return invalid("None of the requested locales have a published version to restore.")
		}

		now := date.Now(ctx).UTC()
		for _, c := range discardable {
			if c.v.DraftID != c.v.PublishedID {
				pubValues, err := loadRevisionValues(ctx, c.v.ID, c.v.PublishedID)
				if err != nil {
					return err
				}
				claimFields := pt.Fields
				if !c.isDefault {
					claimFields = localizedFieldsOnly(pt.Fields)
				}
				if err := syncUniqueClaims(ctx, typeID, docID, c.locale, claimFields, pubValues); err != nil {
					return err
				}
				count, err := db.Table("document_variants").
					WhereEq("id", c.v.ID).
					WhereEq("version", c.v.Version).
					Update(ctx, db.Values{
						"draft_id": c.v.PublishedID,
						"version":  c.v.Version + 1,
					})
				if err != nil {
					return err
				}
				if count != 1 {
					return conflict("The draft has changed.")
				}
				if c.isDefault {
					if _, err := db.Table("documents").WhereEq("id", docID).Update(ctx, db.Values{
						"title":      titleFor(pt.Fields, pubValues),
						"updated_at": now,
					}); err != nil {
						return err
					}
				}
			}
			result.DiscardedLocales = append(result.DiscardedLocales, c.locale)
		}
		return nil
	})
	return result, err
}

func slugFor(fields []models.Field, values map[string]json.RawMessage, fallbackID string) string {
	for _, f := range fields {
		if f.Kind == "slug" || f.Key == "slug" {
			var s string
			if json.Unmarshal(values[f.ID], &s) == nil && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return fallbackID
}

func seoTextFor(fields []models.Field, values map[string]json.RawMessage, key string) string {
	for _, f := range fields {
		if f.Key == key && (f.Kind == "text" || f.Kind == "textarea") {
			var value string
			if json.Unmarshal(values[f.ID], &value) == nil {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

func publicBodyFields(fields []models.Field) []models.Field {
	return slices.DeleteFunc(slices.Clone(fields), func(f models.Field) bool {
		return f.Key == "seo_title" || f.Key == "seo_description"
	})
}

func descriptionFor(fields []models.Field, values map[string]json.RawMessage) string {
	for _, f := range fields {
		if f.Key != "summary" && f.Key != "excerpt" && f.Key != "description" && f.Key != "seo_description" {
			continue
		}
		var value string
		if f.Kind == "richtext" {
			var doc LexicalDocument
			if json.Unmarshal(values[f.ID], &doc) == nil && doc.Root.Type == "root" {
				var text strings.Builder
				var walk func(LexicalNode, int)
				walk = func(node LexicalNode, depth int) {
					if depth > maxRichTextDepth {
						return
					}
					switch node.Type {
					case "text", "code-highlight":
						text.WriteString(node.Text)
					case "linebreak":
						text.WriteByte(' ')
					default:
						if node.Type != "root" && node.Type != "link" {
							text.WriteByte(' ')
						}
						for _, child := range node.Children {
							walk(child, depth+1)
						}
						if node.Type != "root" && node.Type != "link" {
							text.WriteByte(' ')
						}
					}
				}
				walk(doc.Root, 0)
				value = strings.Join(strings.Fields(text.String()), " ")
			}
		} else if json.Unmarshal(values[f.ID], &value) != nil {
			continue
		}
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func renderFields(fields []models.Field, values map[string]json.RawMessage) []RenderedField {
	out := make([]RenderedField, 0, len(fields))
	for _, f := range fields {
		raw, ok := values[f.ID]
		if !ok || len(raw) == 0 || string(raw) == "null" {
			continue
		}
		rf := RenderedField{
			Key:   f.Key,
			Label: f.Label,
			Kind:  f.Kind,
			Value: raw,
		}
		if f.Kind == "richtext" {
			if htmlOut, err := RenderLexicalHTML(raw); err == nil {
				rf.HTML = htmlOut
			}
		}
		out = append(out, rf)
	}
	return out
}

func BuildDraftPreview(ctx context.Context, scope models.AccessScope, typeID, docID, requestedLocale, revisionID string) (RenderedDocument, error) {
	if revisionID == "" || !scope.CanManageContent {
		return RenderedDocument{}, models.ErrNotFound
	}
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return RenderedDocument{}, err
	}
	entry, err := Get(ctx, scope, typeID, docID, requestedLocale)
	if err != nil {
		return RenderedDocument{}, err
	}
	if entry.DraftID != revisionID {
		return RenderedDocument{}, models.ErrNotFound
	}
	visible := FilterPostTypeForScope(pt, scope)
	bodyFields := publicBodyFields(visible.Fields)
	title := titleFor(visible.Fields, entry.Values)
	if title == "" {
		title = entry.ID
	}
	return RenderedDocument{
		DocumentID:       entry.ID,
		TypeID:           pt.ID,
		TypeKey:          pt.Key,
		TypeLabel:        pt.Label,
		TypePlural:       pt.Plural,
		Title:            title,
		Slug:             slugFor(visible.Fields, entry.Values, entry.ID),
		Locale:           entry.Locale,
		Status:           entry.Status,
		PublicationState: entry.PublicationState,
		IsPreview:        true,
		Description:      descriptionFor(bodyFields, entry.Values),
		SEOTitle:         seoTextFor(visible.Fields, entry.Values, "seo_title"),
		SEODescription:   seoTextFor(visible.Fields, entry.Values, "seo_description"),
		Fields:           renderFields(bodyFields, entry.Values),
	}, nil
}

func resolveActiveTypeByKey(ctx context.Context, typeKey string) (models.PostType, error) {
	row, err := db.Table("post_types").WhereEq("type_key", typeKey).First[targetTypeRow](ctx)
	if db.IsNotFound(err) {
		return models.PostType{}, models.ErrNotFound
	}
	if err != nil {
		return models.PostType{}, err
	}
	return posttypes.Get(ctx, row.ID, true)
}

func ListPublishedByType(ctx context.Context, typeKey, requestedLocale string) (models.PostType, []PublishedSummary, error) {
	pt, err := resolveActiveTypeByKey(ctx, typeKey)
	if err != nil {
		return models.PostType{}, nil, err
	}
	items, err := publishedSummaries(ctx, pt, requestedLocale, 100)
	return pt, items, err
}

func PublishedSlugs(ctx context.Context, pt models.PostType, locale string) ([]string, error) {
	items, err := publishedSummaries(ctx, pt, locale, 0)
	if err != nil {
		return nil, err
	}
	slugs := make([]string, len(items))
	for i, item := range items {
		slugs[i] = item.Slug
	}
	return slugs, nil
}

func publishedSummaries(ctx context.Context, pt models.PostType, requestedLocale string, limit int) ([]PublishedSummary, error) {
	locale, isDefault, err := resolveLocale(pt, requestedLocale)
	if err != nil {
		return nil, err
	}
	defLocale := defaultLocaleFor(pt)
	query := db.Table("documents").
		WhereEq("type_id", pt.ID).
		WhereEq("status", "draft").
		OrderByDesc("updated_at").OrderBy("id")
	if limit > 0 {
		query = query.Limit(limit)
	}
	docs, err := query.Get[document](ctx)
	if err != nil {
		return nil, err
	}
	items := []PublishedSummary{}
	for _, doc := range docs {
		v, err := findVariant(ctx, doc.ID, locale)
		if err != nil || v.PublishedID == "" {
			continue
		}
		vals, err := loadRevisionValues(ctx, v.ID, v.PublishedID)
		if err != nil {
			continue
		}
		if !isDefault {
			defV, err := findVariant(ctx, doc.ID, defLocale)
			if err != nil || v.SharedPublishedID == "" {
				continue
			}
			defVals, err := loadRevisionValues(ctx, defV.ID, v.SharedPublishedID)
			if err != nil {
				continue
			}
			vals = mergeSharedAndLocalized(pt.Fields, defVals, vals)
		}
		t := titleFor(pt.Fields, vals)
		if t == "" {
			t = doc.ID
		}
		items = append(items, PublishedSummary{
			DocumentID:  doc.ID,
			Title:       t,
			Slug:        slugFor(pt.Fields, vals, doc.ID),
			Locale:      locale,
			Description: descriptionFor(pt.Fields, vals),
		})
	}
	return items, nil
}

func GetPublishedBySlug(ctx context.Context, typeKey, slugOrID, requestedLocale string) (RenderedDocument, error) {
	pt, err := resolveActiveTypeByKey(ctx, typeKey)
	if err != nil {
		return RenderedDocument{}, err
	}
	locale, isDefault, err := resolveLocale(pt, requestedLocale)
	if err != nil {
		return RenderedDocument{}, err
	}
	defLocale := defaultLocaleFor(pt)
	docs, err := db.Table("documents").
		WhereEq("type_id", pt.ID).
		WhereEq("status", "draft").
		OrderByDesc("updated_at").OrderBy("id").
		Get[document](ctx)
	if err != nil {
		return RenderedDocument{}, err
	}
	for _, doc := range docs {
		v, err := findVariant(ctx, doc.ID, locale)
		if err != nil || v.PublishedID == "" {
			continue
		}
		vals, err := loadRevisionValues(ctx, v.ID, v.PublishedID)
		if err != nil {
			continue
		}
		if !isDefault {
			defV, err := findVariant(ctx, doc.ID, defLocale)
			if err != nil || v.SharedPublishedID == "" {
				continue
			}
			defVals, err := loadRevisionValues(ctx, defV.ID, v.SharedPublishedID)
			if err != nil {
				continue
			}
			vals = mergeSharedAndLocalized(pt.Fields, defVals, vals)
		}
		slug := slugFor(pt.Fields, vals, doc.ID)
		if slug == slugOrID || doc.ID == slugOrID {
			t := titleFor(pt.Fields, vals)
			if t == "" {
				t = doc.ID
			}
			bodyFields := publicBodyFields(pt.Fields)
			return RenderedDocument{
				DocumentID:       doc.ID,
				TypeID:           pt.ID,
				TypeKey:          pt.Key,
				TypeLabel:        pt.Label,
				TypePlural:       pt.Plural,
				Title:            t,
				Slug:             slug,
				Locale:           locale,
				Status:           doc.Status,
				PublicationState: "published",
				IsPreview:        false,
				Description:      descriptionFor(bodyFields, vals),
				SEOTitle:         seoTextFor(pt.Fields, vals, "seo_title"),
				SEODescription:   seoTextFor(pt.Fields, vals, "seo_description"),
				Fields:           renderFields(bodyFields, vals),
			}, nil
		}
	}
	return RenderedDocument{}, models.ErrNotFound
}
