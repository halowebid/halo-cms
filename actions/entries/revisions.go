package entries

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type AutosaveResult struct {
	Version    string `json:"version"`
	DocumentID string `json:"documentId"`
	DraftID    string `json:"draftId"`
	SavedAt    string `json:"savedAt"`
}

func Autosave(ctx context.Context, scope models.AccessScope, typeID, docID string, input Input) (AutosaveResult, error) {
	id, err := Write(ctx, scope, typeID, docID, "autosave", input)
	if err != nil {
		return AutosaveResult{}, err
	}
	entry, err := Get(ctx, scope, typeID, id, input.Locale)
	if err != nil {
		return AutosaveResult{}, err
	}
	return AutosaveResult{
		Version:    entry.Version,
		DocumentID: id,
		DraftID:    entry.DraftID,
		SavedAt:    date.Now(ctx).UTC().Format(time.RFC3339),
	}, nil
}

type revisionRow struct {
	ID        string    `db:"id"`
	ParentID  string    `db:"parent_id"`
	Payload   string    `db:"payload"`
	Origin    string    `db:"origin"`
	Actor     string    `db:"actor"`
	CreatedAt time.Time `db:"created_at"`
}

func ListRevisions(ctx context.Context, scope models.AccessScope, typeID, docID, requestedLocale string) ([]models.EntryRevision, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return nil, err
	}
	scope, allowed := scope.ForContentAction(pt.Key, "read")
	if !allowed {
		return nil, models.ErrForbidden
	}
	row, err := findDocument(ctx, typeID, docID)
	if err != nil {
		return nil, err
	}
	if scope.OwnContentOnly && row.Creator != scope.Actor {
		return nil, models.ErrNotFound
	}
	scope = scope.ForCreator(row.Creator)
	locale, _, err := resolveLocale(pt, requestedLocale)
	if err != nil {
		return nil, err
	}
	if locale != "" && !scope.CanAccessLocale(pt.Key, locale) {
		return nil, models.ErrForbidden
	}
	v, err := findVariant(ctx, docID, locale)
	if err == models.ErrNotFound {
		return []models.EntryRevision{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.Table("content_revisions").
		WhereEq("variant_id", v.ID).
		OrderByDesc("created_at").OrderByDesc("id").
		Limit(30).
		Get[revisionRow](ctx)
	if err != nil {
		return nil, err
	}
	result := make([]models.EntryRevision, 0, len(rows))
	for _, item := range rows {
		vals := map[string]json.RawMessage{}
		if item.Payload != "" {
			_ = json.Unmarshal([]byte(item.Payload), &vals)
		}
		result = append(result, models.EntryRevision{
			ID:        item.ID,
			ParentID:  item.ParentID,
			Origin:    item.Origin,
			Actor:     item.Actor,
			CreatedAt: item.CreatedAt.UTC().Format(time.RFC3339),
			Current:   item.ID == v.DraftID,
			Values:    filterReadableValues(pt, scope, locale, vals),
		})
	}
	return result, nil
}

func RestoreRevision(ctx context.Context, scope models.AccessScope, typeID, docID, revisionID string, input Input) (string, error) {
	actor := scope.Actor
	if actor == "" || revisionID == "" || input.OperationID == "" || len(input.OperationID) > 255 {
		return "", invalid("Invalid restore request.")
	}
	operation := "restore_revision:" + revisionID
	keyBytes, _ := json.Marshal([]string{actor, input.OperationID})
	key := digest(keyBytes)
	fingerprint := commandFingerprint(actor, typeID, docID, operation, input)
	result := ""
	var restoredLocale, restoredNewRevID string
	var prunedFields []string
	err := db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		referenceScope := scope
		scope, allowed := scope.ForContentAction(pt.Key, "update")
		if !allowed {
			return models.ErrForbidden
		}
		previous, err := db.Table("entry_operations").WhereEq("id", key).First[operationResult](ctx)
		if err == nil {
			if previous.Fingerprint != fingerprint {
				return invalid("Operation ID was already used.")
			}
			if _, err := findDocument(ctx, typeID, previous.DocumentID); err != nil {
				return err
			}
			result = previous.DocumentID
			return nil
		}
		if !db.IsNotFound(err) {
			return err
		}
		if input.SchemaRevision == "" || input.SchemaRevision != pt.ActiveID {
			return invalid("The active schema has changed.")
		}
		state, err := db.Table("post_types").WhereEq("id", typeID).WhereEq("active_id", input.SchemaRevision).First[typeState](ctx)
		if db.IsNotFound(err) {
			return invalid("The active schema has changed.")
		}
		if err != nil {
			return err
		}
		changed, err := db.Table("post_types").WhereEq("id", typeID).WhereEq("active_id", input.SchemaRevision).WhereEq("generation", state.Generation).Update(ctx, db.Values{"generation": state.Generation + 1})
		if err != nil {
			return err
		}
		if changed != 1 {
			return invalid("The active schema has changed.")
		}
		row, err := findDocument(ctx, typeID, docID)
		if err != nil {
			return err
		}
		if scope.OwnContentOnly && row.Creator != scope.Actor {
			return models.ErrNotFound
		}
		scope = scope.ForCreator(row.Creator)
		if row.Status != "draft" {
			return invalid("Restore this entry from trash before restoring a revision.")
		}
		locale, isDefault, err := resolveLocale(pt, input.Locale)
		if err != nil {
			return err
		}
		if locale != "" && !scope.CanAccessLocale(pt.Key, locale) {
			return models.ErrForbidden
		}
		defLocale := defaultLocaleFor(pt)
		defVariant, err := findVariant(ctx, docID, defLocale)
		if err != nil {
			return err
		}
		defValues, err := loadValues(ctx, defVariant)
		if err != nil {
			return err
		}
		v := defVariant
		currentValues := defValues
		if !isDefault {
			locVariant, err := findVariant(ctx, docID, locale)
			if err != nil {
				return err
			}
			v = locVariant
			locValues, err := loadValues(ctx, locVariant)
			if err != nil {
				return err
			}
			currentValues = mergeSharedAndLocalized(pt.Fields, defValues, locValues)
		}
		if input.ExpectedDraft == "" || input.ExpectedDraft != v.DraftID {
			return invalid("The draft has changed.")
		}
		targetRev, err := db.Table("content_revisions").WhereEq("id", revisionID).WhereEq("variant_id", v.ID).First[revision](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		targetValues := map[string]json.RawMessage{}
		if err := json.Unmarshal([]byte(targetRev.Payload), &targetValues); err != nil {
			return invalid("The selected revision payload could not be read.")
		}
		restored := map[string]json.RawMessage{}
		for _, field := range pt.Fields {
			if !scope.CanEditFieldInLocale(pt.Key, field.Key, locale) {
				if raw, ok := currentValues[field.ID]; ok {
					restored[field.ID] = raw
				}
				continue
			}
			if !isDefault && !field.Localized {
				if raw, ok := defValues[field.ID]; ok {
					restored[field.ID] = raw
				}
				continue
			}
			if field.Kind == "computed" {
				continue
			}
			if raw, ok := targetValues[field.ID]; ok {
				restored[field.ID] = raw
			}
		}
		fieldErrs := models.FieldErrors{}
		if err := (fieldValidator{draft: !pt.DraftsDisabled}).validateScopeWithAccess(pt.Key, scope, pt.Fields, restored, "", fieldErrs, true); err != nil {
			return err
		}
		if len(fieldErrs) > 0 {
			return &models.ValidationError{Message: "Fix the highlighted fields and try again.", Fields: fieldErrs}
		}
		storedValues := restored
		claimFields := pt.Fields
		if !isDefault {
			storedValues = pickLocalizedValues(pt.Fields, restored)
			claimFields = localizedFieldsOnly(pt.Fields)
		}
		// Gracefully prune references whose target document or media asset was deleted since the
		// historical snapshot was captured (D14 / Scenarios 10 & 22).
		pruned, err := pruneDeletedReferencesForRestore(ctx, claimFields, storedValues)
		if err != nil {
			return err
		}
		prunedFields = pruned
		refs, mediaRefs, err := validateAndCollectReferences(ctx, referenceScope, claimFields, storedValues)
		if err != nil {
			return err
		}
		if err := syncUniqueClaims(ctx, typeID, row.ID, locale, claimFields, storedValues); err != nil {
			return err
		}
		newRevisionID, err := nanoid.New()
		if err != nil {
			return err
		}
		payload, err := json.Marshal(storedValues)
		if err != nil {
			return err
		}
		now := date.Now(ctx).UTC()
		if err := db.Table("content_revisions").Insert(ctx, db.Values{
			"id":         newRevisionID,
			"variant_id": v.ID,
			"schema_id":  input.SchemaRevision,
			"parent_id":  v.DraftID,
			"payload":    string(payload),
			"origin":     "restore_revision",
			"actor":      actor,
			"created_at": now,
		}); err != nil {
			return err
		}
		if err := posttypes.ProjectRevision(ctx, pt, newRevisionID, storedValues); err != nil {
			return err
		}
		if err := writeRevisionReferences(ctx, newRevisionID, row.ID, refs, mediaRefs); err != nil {
			return err
		}
		count, err := db.Table("document_variants").WhereEq("id", v.ID).WhereEq("draft_id", v.DraftID).WhereEq("version", v.Version).Update(ctx, db.Values{
			"draft_id": newRevisionID,
			"version":  v.Version + 1,
		})
		if err != nil {
			return err
		}
		if count != 1 {
			return invalid("The draft has changed.")
		}
		docUpdate := db.Values{"updated_at": now}
		if isDefault {
			docUpdate["title"] = titleFor(pt.Fields, restored)
		}
		if _, err := db.Table("documents").WhereEq("id", row.ID).Update(ctx, docUpdate); err != nil {
			return err
		}
		result = row.ID
		restoredLocale = locale
		restoredNewRevID = newRevisionID
		return db.Table("entry_operations").Insert(ctx, db.Values{
			"id":          key,
			"fingerprint": fingerprint,
			"document_id": result,
			"created_at":  now,
		})
	})
	if db.IsUniqueViolation(err) {
		previous, lookupErr := db.Table("entry_operations").WhereEq("id", key).First[operationResult](ctx)
		if lookupErr == nil {
			if previous.Fingerprint != fingerprint {
				return "", invalid("Operation ID was already used.")
			}
			return previous.DocumentID, nil
		}
	}
	if err == nil && restoredNewRevID != "" && strings.TrimSpace(actor) != "" {
		_, _ = auditactions.Record(ctx, "entry.revision_restored", actor, "document", result, map[string]any{
			"typeId":           typeID,
			"locale":           restoredLocale,
			"sourceRevisionId": revisionID,
			"newRevisionId":    restoredNewRevID,
			"prunedFields":     prunedFields,
		})
	}
	return result, err
}

func pruneDeletedReferencesForRestore(ctx context.Context, fields []models.Field, values map[string]json.RawMessage) ([]string, error) {
	pruned := make([]string, 0)
	if err := pruneDeletedRefsScope(ctx, fields, values, "", &pruned); err != nil {
		return nil, err
	}
	return pruned, nil
}

func pruneDeletedRefsScope(ctx context.Context, fields []models.Field, values map[string]json.RawMessage, prefix string, pruned *[]string) error {
	for _, field := range fields {
		raw, ok := values[field.ID]
		if !ok || len(raw) == 0 || string(raw) == "null" {
			continue
		}
		path := joinPath(prefix, field.Key)
		switch field.Kind {
		case "relation":
			if field.Constraints == nil {
				continue
			}
			if field.Constraints.Cardinality == "many" {
				var ids []string
				if json.Unmarshal(raw, &ids) != nil {
					continue
				}
				kept := make([]string, 0, len(ids))
				for _, targetID := range ids {
					exists, err := db.Table("documents").WhereEq("id", targetID).Where("status", "!=", "in_trash").Exists(ctx)
					if err != nil {
						return err
					}
					if exists {
						kept = append(kept, targetID)
					}
				}
				if len(kept) != len(ids) {
					*pruned = append(*pruned, path)
					if len(kept) == 0 {
						delete(values, field.ID)
					} else {
						enc, _ := json.Marshal(kept)
						values[field.ID] = enc
					}
				}
			} else {
				var single string
				if json.Unmarshal(raw, &single) != nil || single == "" {
					continue
				}
				exists, err := db.Table("documents").WhereEq("id", single).Where("status", "!=", "in_trash").Exists(ctx)
				if err != nil {
					return err
				}
				if !exists {
					*pruned = append(*pruned, path)
					delete(values, field.ID)
				}
			}
		case "media":
			if field.Constraints != nil && field.Constraints.Cardinality == "many" {
				var ids []string
				if json.Unmarshal(raw, &ids) != nil {
					continue
				}
				kept := make([]string, 0, len(ids))
				for _, assetID := range ids {
					exists, err := db.Table("media_assets").WhereEq("id", assetID).Exists(ctx)
					if err != nil {
						return err
					}
					if exists {
						kept = append(kept, assetID)
					}
				}
				if len(kept) != len(ids) {
					*pruned = append(*pruned, path)
					if len(kept) == 0 {
						delete(values, field.ID)
					} else {
						enc, _ := json.Marshal(kept)
						values[field.ID] = enc
					}
				}
			} else {
				var single string
				if json.Unmarshal(raw, &single) != nil || single == "" {
					continue
				}
				exists, err := db.Table("media_assets").WhereEq("id", single).Exists(ctx)
				if err != nil {
					return err
				}
				if !exists {
					*pruned = append(*pruned, path)
					delete(values, field.ID)
				}
			}
		case "group":
			var nested map[string]json.RawMessage
			if json.Unmarshal(raw, &nested) == nil && nested != nil {
				if err := pruneDeletedRefsScope(ctx, field.Fields, nested, path, pruned); err != nil {
					return err
				}
				enc, _ := json.Marshal(nested)
				values[field.ID] = enc
			}
		case "repeater":
			var rows []struct {
				ID     string                     `json:"id"`
				Values map[string]json.RawMessage `json:"values"`
			}
			if json.Unmarshal(raw, &rows) == nil && len(rows) > 0 {
				for i := range rows {
					if rows[i].Values != nil {
						if err := pruneDeletedRefsScope(ctx, field.Fields, rows[i].Values, path, pruned); err != nil {
							return err
						}
					}
				}
				enc, _ := json.Marshal(rows)
				values[field.ID] = enc
			}
		case "flexible":
			var blocks []struct {
				ID     string                     `json:"id"`
				Layout string                     `json:"layout"`
				Values map[string]json.RawMessage `json:"values"`
			}
			if json.Unmarshal(raw, &blocks) == nil && len(blocks) > 0 {
				byLayout := map[string][]models.Field{}
				for _, l := range field.Layouts {
					byLayout[l.Key] = l.Fields
				}
				for i := range blocks {
					if lf, ok := byLayout[blocks[i].Layout]; ok && blocks[i].Values != nil {
						if err := pruneDeletedRefsScope(ctx, lf, blocks[i].Values, path, pruned); err != nil {
							return err
						}
					}
				}
				enc, _ := json.Marshal(blocks)
				values[field.ID] = enc
			}
		}
	}
	return nil
}

// PruneExpiredRevisions removes superseded historical snapshots older than retentionDays
// without ever deleting active draft, published, or shared_published revisions (D14).
func PruneExpiredRevisions(ctx context.Context, actor string, retentionDays int) (int64, error) {
	if retentionDays < 1 || retentionDays > 3650 {
		return 0, &models.ValidationError{
			Message: "Retention days must be between 1 and 3650.",
			Fields:  map[string][]string{"retentionDays": {"Enter a value between 1 and 3650 days."}},
		}
	}
	threshold := date.Now(ctx).UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	var prunedCount int64
	err := db.Transaction(ctx, func(ctx context.Context) error {
		variants, err := db.Table("document_variants").
			Select("id", "draft_id", "published_id", "shared_published_id", "trashed_draft_id").
			Get[variant](ctx)
		if err != nil {
			return err
		}
		protected := map[string]bool{}
		trashedVariants := map[string]bool{}
		for _, v := range variants {
			if v.TrashedDraftID != "" {
				trashedVariants[v.ID] = true
			}
			if v.DraftID != "" {
				protected[v.DraftID] = true
			}
			if v.PublishedID != "" {
				protected[v.PublishedID] = true
			}
			if v.SharedPublishedID != "" {
				protected[v.SharedPublishedID] = true
			}
		}

		candidates, err := db.Table("content_revisions").
			Select("id", "variant_id").
			Where("created_at", "<", threshold).
			Get[struct {
			ID        string `db:"id"`
			VariantID string `db:"variant_id"`
		}](ctx)
		if err != nil {
			return err
		}
		toDelete := make([]string, 0, len(candidates))
		for _, c := range candidates {
			if !trashedVariants[c.VariantID] && !protected[c.ID] && !slices.Contains(toDelete, c.ID) {
				toDelete = append(toDelete, c.ID)
			}
		}
		if len(toDelete) == 0 {
			return nil
		}
		if _, err := db.Table("revision_references").WhereIn("revision_id", toDelete).Delete(ctx); err != nil {
			return err
		}
		if _, err := db.Table("revision_media_references").WhereIn("revision_id", toDelete).Delete(ctx); err != nil {
			return err
		}
		if _, err := db.Table("term_assignments").WhereIn("revision_id", toDelete).Delete(ctx); err != nil {
			return err
		}
		deleted, err := db.Table("content_revisions").WhereIn("id", toDelete).Delete(ctx)
		if err != nil {
			return err
		}
		prunedCount = deleted
		return nil
	})
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(actor) != "" {
		_, _ = auditactions.Record(ctx, "revisions.pruned", actor, "content_revisions", "", map[string]any{
			"retentionDays": retentionDays,
			"prunedCount":   prunedCount,
		})
	}
	return prunedCount, nil
}
