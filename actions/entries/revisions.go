package entries

import (
	"context"
	"encoding/json"
	"time"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type AutosaveResult struct {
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
	if !scope.CanAccessType(pt.Key) {
		return nil, models.ErrForbidden
	}
	row, err := findDocument(ctx, typeID, docID)
	if err != nil {
		return nil, err
	}
	if scope.OwnContentOnly && row.Creator != scope.Actor {
		return nil, models.ErrNotFound
	}
	locale, _, err := resolveLocale(pt, requestedLocale)
	if err != nil {
		return nil, err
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
			Values:    filterReadableValues(pt, scope, vals),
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
	err := db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		if !scope.CanAccessType(pt.Key) {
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
		if row.Status != "draft" {
			return invalid("Restore this entry from trash before restoring a revision.")
		}
		locale, isDefault, err := resolveLocale(pt, input.Locale)
		if err != nil {
			return err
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
			if !scope.CanAccessField(pt.Key, field.Key) {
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
		if err := validateScopeWithAccess(pt.Key, scope, pt.Fields, restored, "", fieldErrs, true); err != nil {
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
		refs, mediaRefs, err := validateAndCollectReferences(ctx, scope, claimFields, storedValues)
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
	return result, err
}
