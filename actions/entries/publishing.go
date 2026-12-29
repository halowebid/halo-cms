package entries

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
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

func Publish(ctx context.Context, scope models.AccessScope, typeID, docID string, input Input) error {
	if !scope.CanPublishContent {
		return models.ErrForbidden
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		if !scope.CanAccessType(pt.Key) {
			return models.ErrForbidden
		}
		if input.SchemaRevision != "" && input.SchemaRevision != pt.ActiveID {
			return conflict("The active schema has changed.")
		}
		row, err := findDocument(ctx, typeID, docID)
		if err != nil {
			return err
		}
		if scope.OwnContentOnly && row.Creator != scope.Actor {
			return models.ErrNotFound
		}
		if row.Status != "draft" {
			return invalid("Restore this entry from trash before publishing.")
		}
		locale, _, err := resolveLocale(pt, input.Locale)
		if err != nil {
			return err
		}
		v, err := findVariant(ctx, docID, locale)
		if err != nil {
			return err
		}
		if v.DraftID == "" {
			return invalid("Save a draft before publishing this locale.")
		}
		if input.ExpectedDraft != "" && input.ExpectedDraft != v.DraftID {
			return conflict("The draft has changed.")
		}
		if hasMediaField(pt.Fields) {
			values, err := loadRevisionValues(ctx, v.ID, v.DraftID)
			if err != nil {
				return err
			}
			_, refs, err := validateAndCollectReferences(ctx, scope, pt.Fields, values)
			if err != nil {
				return err
			}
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
		count, err := db.Table("document_variants").
			WhereEq("id", v.ID).
			WhereEq("draft_id", v.DraftID).
			WhereEq("version", v.Version).
			Update(ctx, db.Values{
				"published_id": v.DraftID,
				"version":      v.Version + 1,
			})
		if err != nil {
			return err
		}
		if count != 1 {
			return conflict("The draft has changed.")
		}
		_, err = db.Table("documents").WhereEq("id", docID).Update(ctx, db.Values{"updated_at": date.Now(ctx).UTC()})
		return err
	})
}

func Unpublish(ctx context.Context, scope models.AccessScope, typeID, docID, mode string, input Input) error {
	if !scope.CanPublishContent {
		return models.ErrForbidden
	}
	if mode == "" {
		mode = "keep_draft"
	}
	if mode != "keep_draft" && mode != "replace_with_published" {
		return invalid("Invalid unpublish mode.")
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		if !scope.CanAccessType(pt.Key) {
			return models.ErrForbidden
		}
		row, err := findDocument(ctx, typeID, docID)
		if err != nil {
			return err
		}
		if scope.OwnContentOnly && row.Creator != scope.Actor {
			return models.ErrNotFound
		}
		locale, isDefault, err := resolveLocale(pt, input.Locale)
		if err != nil {
			return err
		}
		v, err := findVariant(ctx, docID, locale)
		if err != nil {
			return err
		}
		if v.PublishedID == "" {
			return invalid("This entry is not currently published.")
		}
		if input.ExpectedDraft != "" && input.ExpectedDraft != v.DraftID {
			return conflict("The draft has changed.")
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
			refs, mediaRefs, err := validateAndCollectReferences(ctx, scope, claimFields, pubValues)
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
			WhereEq("version", v.Version).
			Update(ctx, db.Values{
				"draft_id":     nextDraftID,
				"published_id": "",
				"version":      v.Version + 1,
			})
		if err != nil {
			return err
		}
		if count != 1 {
			return conflict("The draft has changed.")
		}
		return nil
	})
}

func DiscardDraft(ctx context.Context, scope models.AccessScope, typeID, docID string, input Input) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		if !scope.CanAccessType(pt.Key) {
			return models.ErrForbidden
		}
		row, err := findDocument(ctx, typeID, docID)
		if err != nil {
			return err
		}
		if scope.OwnContentOnly && row.Creator != scope.Actor {
			return models.ErrNotFound
		}
		locale, isDefault, err := resolveLocale(pt, input.Locale)
		if err != nil {
			return err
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

func descriptionFor(fields []models.Field, values map[string]json.RawMessage) string {
	for _, f := range fields {
		if f.Key == "summary" || f.Key == "excerpt" || f.Key == "description" || f.Key == "seo_description" {
			var s string
			if json.Unmarshal(values[f.ID], &s) == nil && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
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

func BuildDraftPreview(ctx context.Context, scope models.AccessScope, typeID, docID, requestedLocale string) (RenderedDocument, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return RenderedDocument{}, err
	}
	entry, err := Get(ctx, scope, typeID, docID, requestedLocale)
	if err != nil {
		return RenderedDocument{}, err
	}
	visible := FilterPostTypeForScope(pt, scope)
	title := titleFor(visible.Fields, entry.Values)
	if title == "" {
		title = entry.Title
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
		Description:      descriptionFor(visible.Fields, entry.Values),
		Fields:           renderFields(visible.Fields, entry.Values),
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
	locale, isDefault, err := resolveLocale(pt, requestedLocale)
	if err != nil {
		return models.PostType{}, nil, err
	}
	defLocale := defaultLocaleFor(pt)
	docs, err := db.Table("documents").
		WhereEq("type_id", pt.ID).
		WhereEq("status", "draft").
		OrderByDesc("updated_at").OrderBy("id").
		Limit(100).
		Get[document](ctx)
	if err != nil {
		return models.PostType{}, nil, err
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
			if defV, err := findVariant(ctx, doc.ID, defLocale); err == nil && defV.PublishedID != "" {
				if defVals, err := loadRevisionValues(ctx, defV.ID, defV.PublishedID); err == nil {
					vals = mergeSharedAndLocalized(pt.Fields, defVals, vals)
				}
			}
		}
		t := titleFor(pt.Fields, vals)
		if t == "" {
			t = doc.Title
		}
		items = append(items, PublishedSummary{
			DocumentID:  doc.ID,
			Title:       t,
			Slug:        slugFor(pt.Fields, vals, doc.ID),
			Locale:      locale,
			Description: descriptionFor(pt.Fields, vals),
		})
	}
	return pt, items, nil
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
		Limit(200).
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
			if defV, err := findVariant(ctx, doc.ID, defLocale); err == nil && defV.PublishedID != "" {
				if defVals, err := loadRevisionValues(ctx, defV.ID, defV.PublishedID); err == nil {
					vals = mergeSharedAndLocalized(pt.Fields, defVals, vals)
				}
			}
		}
		slug := slugFor(pt.Fields, vals, doc.ID)
		if slug == slugOrID || doc.ID == slugOrID {
			t := titleFor(pt.Fields, vals)
			if t == "" {
				t = doc.Title
			}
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
				Description:      descriptionFor(pt.Fields, vals),
				Fields:           renderFields(pt.Fields, vals),
			}, nil
		}
	}
	return RenderedDocument{}, models.ErrNotFound
}
