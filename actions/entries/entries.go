package entries

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type Input struct {
	SchemaRevision string
	ExpectedDraft  string
	OperationID    string
	ChangesJSON    string
	ClearJSON      string
}

type document struct {
	ID     string `db:"id"`
	Title  string `db:"title"`
	Status string `db:"status"`
}

type variant struct {
	ID      string `db:"id"`
	DraftID string `db:"draft_id"`
	Version int    `db:"version"`
}

type revision struct {
	Payload string `db:"payload"`
}
type operationResult struct {
	Fingerprint string `db:"fingerprint"`
	DocumentID  string `db:"document_id"`
}
type typeState struct {
	Generation int `db:"generation"`
}

func invalid(message string) error { return fmt.Errorf("%w: %s", models.ErrInvalid, message) }

func List(ctx context.Context, typeID, search, status string, page int) ([]models.Entry, bool, error) {
	if _, err := posttypes.Get(ctx, typeID, true); err != nil {
		return nil, false, err
	}
	if page < 1 {
		page = 1
	}
	if page > 1000000 {
		return nil, false, invalid("Page is too large.")
	}
	query := db.Table("documents").WhereEq("type_id", typeID)
	if status == "draft" || status == "in_trash" {
		query = query.WhereEq("status", status)
	}
	if search != "" {
		query = query.Where("title", "like", "%"+search+"%")
	}
	rows, err := query.OrderByDesc("updated_at").OrderBy("id").Offset((page - 1) * 20).Limit(21).Get[document](ctx)
	if err != nil {
		return nil, false, err
	}
	more := len(rows) > 20
	if more {
		rows = rows[:20]
	}
	result := make([]models.Entry, 0, len(rows))
	for _, row := range rows {
		v, err := findVariant(ctx, row.ID)
		if err != nil {
			return nil, false, err
		}
		result = append(result, models.Entry{ID: row.ID, Title: row.Title, Status: row.Status, DraftID: v.DraftID, Values: map[string]json.RawMessage{}})
	}
	return result, more, nil
}

func findDocument(ctx context.Context, typeID, id string) (document, error) {
	row, err := db.Table("documents").WhereEq("type_id", typeID).WhereEq("id", id).First[document](ctx)
	if db.IsNotFound(err) {
		return row, models.ErrNotFound
	}
	return row, err
}

func findVariant(ctx context.Context, id string) (variant, error) {
	row, err := db.Table("document_variants").WhereEq("document_id", id).WhereEq("locale", "").First[variant](ctx)
	if db.IsNotFound(err) {
		return row, models.ErrNotFound
	}
	return row, err
}

func Get(ctx context.Context, typeID, id string) (models.Entry, error) {
	if _, err := posttypes.Get(ctx, typeID, true); err != nil {
		return models.Entry{}, err
	}
	row, err := findDocument(ctx, typeID, id)
	if err != nil {
		return models.Entry{}, err
	}
	return hydrateEntry(ctx, row)
}

func FindSingleton(ctx context.Context, typeID string) (models.Entry, bool, error) {
	if _, err := posttypes.Get(ctx, typeID, true); err != nil {
		return models.Entry{}, false, err
	}
	row, err := db.Table("documents").WhereEq("type_id", typeID).WhereEq("slot", "singleton").First[document](ctx)
	if db.IsNotFound(err) {
		return models.Entry{}, false, nil
	}
	if err != nil {
		return models.Entry{}, false, err
	}
	entry, err := hydrateEntry(ctx, row)
	if err != nil {
		return models.Entry{}, false, err
	}
	return entry, true, nil
}

func hydrateEntry(ctx context.Context, row document) (models.Entry, error) {
	v, err := findVariant(ctx, row.ID)
	if err != nil {
		return models.Entry{}, err
	}
	values, err := loadValues(ctx, v)
	if err != nil {
		return models.Entry{}, err
	}
	return models.Entry{ID: row.ID, Title: row.Title, Status: row.Status, DraftID: v.DraftID, Values: values}, nil
}

func loadValues(ctx context.Context, v variant) (map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if v.DraftID == "" {
		return values, nil
	}
	r, err := db.Table("content_revisions").WhereEq("id", v.DraftID).WhereEq("variant_id", v.ID).First[revision](ctx)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(r.Payload), &values); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, fmt.Errorf("invalid stored draft payload")
	}
	return values, nil
}

func digest(value []byte) string { sum := sha256.Sum256(value); return hex.EncodeToString(sum[:]) }
func commandFingerprint(actor, typeID, id, operation string, input Input) string {
	data, _ := json.Marshal(struct {
		Actor, TypeID, ID, Operation string
		Input                        Input
	}{actor, typeID, id, operation, input})
	return digest(data)
}

func Write(ctx context.Context, actor, typeID, id, operation string, input Input) (string, error) {
	if actor == "" || input.OperationID == "" || len(input.OperationID) > 255 || len(input.ChangesJSON) > 262144 || len(input.ClearJSON) > 262144 {
		return "", invalid("Invalid write request.")
	}
	if operation != "create" && operation != "update" && operation != "duplicate" && operation != "trash" && operation != "restore" {
		return "", invalid("Invalid operation.")
	}
	if (operation == "create") != (id == "") {
		return "", invalid("Invalid document.")
	}
	keyBytes, _ := json.Marshal([]string{actor, input.OperationID})
	key := digest(keyBytes)
	fingerprint := commandFingerprint(actor, typeID, id, operation, input)
	result := ""
	err := db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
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
		now := date.Now(ctx).UTC()
		var row document
		var v variant
		values := map[string]json.RawMessage{}
		if operation != "create" {
			row, err = findDocument(ctx, typeID, id)
			if err != nil {
				return err
			}
			v, err = findVariant(ctx, id)
			if err != nil {
				return err
			}
			if input.ExpectedDraft == "" || input.ExpectedDraft != v.DraftID {
				return invalid("The draft has changed.")
			}
			values, err = loadValues(ctx, v)
			if err != nil {
				return err
			}
		} else if input.ExpectedDraft != "" {
			return invalid("Invalid draft revision.")
		}
		if operation == "create" || operation == "update" {
			values, err = applyChanges(pt.Fields, values, input)
			if err != nil {
				return err
			}
		} else if input.ChangesJSON != "" || input.ClearJSON != "" {
			return invalid("Unexpected field changes.")
		}
		if operation == "create" || operation == "duplicate" {
			if pt.Kind == "singleton" && operation == "duplicate" {
				return invalid("Singleton entries cannot be duplicated.")
			}
			if operation == "duplicate" {
				for _, field := range pt.Fields {
					if field.IsUnique() {
						delete(values, field.ID)
					}
				}
				if err := regenerateNestedIDs(pt.Fields, values); err != nil {
					return err
				}
			}
			newID, err := nanoid.New()
			if err != nil {
				return err
			}
			variantID, err := nanoid.New()
			if err != nil {
				return err
			}
			slot := newID
			if pt.Kind == "singleton" {
				slot = "singleton"
			}
			if pt.Kind == "singleton" {
				_, err := db.Table("documents").WhereEq("type_id", typeID).WhereEq("slot", slot).First[document](ctx)
				if err == nil {
					return invalid("This singleton already has an entry.")
				}
				if !db.IsNotFound(err) {
					return err
				}
			}
			row = document{ID: newID, Title: titleFor(pt.Fields, values), Status: "draft"}
			if err := db.Table("documents").Insert(ctx, db.Values{"id": newID, "type_id": typeID, "slot": slot, "title": row.Title, "status": row.Status, "creator": actor, "created_at": now, "updated_at": now}); err != nil {
				if pt.Kind == "singleton" && db.IsUniqueViolation(err) {
					return invalid("This singleton already has an entry.")
				}
				return err
			}
			v = variant{ID: variantID}
			if err := db.Table("document_variants").Insert(ctx, db.Values{"id": variantID, "document_id": newID, "locale": "", "draft_id": "", "published_id": "", "version": 0}); err != nil {
				return err
			}
		}
		if operation == "trash" || operation == "restore" {
			want, next := "draft", "in_trash"
			if operation == "restore" {
				want, next = "in_trash", "draft"
			}
			if row.Status != want {
				return invalid("Entry status has changed.")
			}
			count, err := db.Table("documents").WhereEq("id", id).WhereEq("status", want).Update(ctx, db.Values{"status": next, "updated_at": now})
			if err != nil {
				return err
			}
			if count != 1 {
				return invalid("Entry status has changed.")
			}
			if operation == "trash" {
				if _, err := db.Table("field_unique_claims").WhereEq("document_id", id).WhereEq("locale", "").Delete(ctx); err != nil {
					return err
				}
			} else {
				if err := syncUniqueClaims(ctx, typeID, id, "", pt.Fields, values); err != nil {
					return err
				}
			}
		} else {
			if row.Status != "draft" {
				return invalid("Restore this entry before editing.")
			}
			refs, err := validateAndCollectReferences(ctx, pt.Fields, values)
			if err != nil {
				return err
			}
			if err := syncUniqueClaims(ctx, typeID, row.ID, "", pt.Fields, values); err != nil {
				return err
			}
			revisionID, err := nanoid.New()
			if err != nil {
				return err
			}
			payload, err := json.Marshal(values)
			if err != nil {
				return err
			}
			if err := db.Table("content_revisions").Insert(ctx, db.Values{"id": revisionID, "variant_id": v.ID, "schema_id": input.SchemaRevision, "parent_id": v.DraftID, "payload": string(payload), "origin": operation, "actor": actor, "created_at": now}); err != nil {
				return err
			}
			if err := writeRevisionReferences(ctx, revisionID, row.ID, refs); err != nil {
				return err
			}
			count, err := db.Table("document_variants").WhereEq("id", v.ID).WhereEq("draft_id", v.DraftID).WhereEq("version", v.Version).Update(ctx, db.Values{"draft_id": revisionID, "version": v.Version + 1})
			if err != nil {
				return err
			}
			if count != 1 {
				return invalid("The draft has changed.")
			}
			_, err = db.Table("documents").WhereEq("id", row.ID).Update(ctx, db.Values{"title": titleFor(pt.Fields, values), "updated_at": now})
			if err != nil {
				return err
			}
		}
		result = row.ID
		return db.Table("entry_operations").Insert(ctx, db.Values{"id": key, "fingerprint": fingerprint, "document_id": result, "created_at": now})
	})
	if db.IsUniqueViolation(err) {
		previous, lookupErr := db.Table("entry_operations").WhereEq("id", key).First[operationResult](ctx)
		if lookupErr == nil {
			if previous.Fingerprint != fingerprint {
				return "", invalid("Operation ID was already used.")
			}
			if _, lookupErr = findDocument(ctx, typeID, previous.DocumentID); lookupErr != nil {
				return "", lookupErr
			}
			return previous.DocumentID, nil
		}
	}
	return result, err
}

func syncUniqueClaims(ctx context.Context, typeID, documentID, locale string, fields []models.Field, values map[string]json.RawMessage) error {
	if _, err := db.Table("field_unique_claims").WhereEq("document_id", documentID).WhereEq("locale", locale).Delete(ctx); err != nil {
		return err
	}
	for _, field := range fields {
		if !field.IsUnique() {
			continue
		}
		normalized, ok := normalizedUniqueValue(field, values[field.ID])
		if !ok {
			continue
		}
		if len(normalized) > 255 {
			normalized = digest([]byte(normalized))
		}
		claimID, err := nanoid.New()
		if err != nil {
			return err
		}
		err = db.Table("field_unique_claims").Insert(ctx, db.Values{
			"id":               claimID,
			"type_id":          typeID,
			"field_id":         field.ID,
			"locale":           locale,
			"normalized_value": normalized,
			"document_id":      documentID,
		})
		if db.IsUniqueViolation(err) {
			return &models.ValidationError{
				Message: "Fix the highlighted fields and try again.",
				Fields:  models.FieldErrors{field.Key: {fmt.Sprintf("%s is already in use.", field.Label)}},
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func titleFor(fields []models.Field, values map[string]json.RawMessage) string {
	var fallback string
	for _, field := range fields {
		if field.Kind != "text" && field.Kind != "slug" && field.Kind != "email" {
			continue
		}
		var title string
		if json.Unmarshal(values[field.ID], &title) != nil || strings.TrimSpace(title) == "" {
			continue
		}
		if field.Key == "title" || field.Key == "name" {
			return title
		}
		if fallback == "" {
			fallback = title
		}
	}
	return fallback
}

func applyChanges(fields []models.Field, values map[string]json.RawMessage, input Input) (map[string]json.RawMessage, error) {
	if input.ChangesJSON == "" {
		input.ChangesJSON = "{}"
	}
	if input.ClearJSON == "" {
		input.ClearJSON = "[]"
	}
	decoder := json.NewDecoder(strings.NewReader(input.ChangesJSON))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, invalid("Invalid field changes.")
	}
	changes := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, invalid("Invalid field changes.")
		}
		key, ok := token.(string)
		if !ok {
			return nil, invalid("Invalid field changes.")
		}
		if _, exists := changes[key]; exists {
			return nil, invalid("Duplicate field change.")
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, invalid("Invalid field value.")
		}
		changes[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, invalid("Invalid field changes.")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, invalid("Invalid field changes.")
	}
	var clear []string
	if json.Unmarshal([]byte(input.ClearJSON), &clear) != nil || clear == nil {
		return nil, invalid("Invalid field clears.")
	}
	byID := make(map[string]models.Field, len(fields))
	for _, field := range fields {
		byID[field.ID] = field
	}
	for key, value := range changes {
		field, ok := byID[key]
		if !ok || string(value) == "null" {
			return nil, invalid("Invalid field value.")
		}
		if field.Kind == "computed" {
			return nil, &models.ValidationError{
				Message: "Fix the highlighted fields and try again.",
				Fields:  models.FieldErrors{field.Key: {"Computed fields are read-only and calculated automatically."}},
			}
		}
		values[key] = value
	}
	seen := map[string]bool{}
	for _, key := range clear {
		field, ok := byID[key]
		if !ok || seen[key] {
			return nil, invalid("Invalid field clear.")
		}
		if field.Kind == "computed" {
			return nil, &models.ValidationError{
				Message: "Fix the highlighted fields and try again.",
				Fields:  models.FieldErrors{field.Key: {"Computed fields are read-only and calculated automatically."}},
			}
		}
		if _, ok := changes[key]; ok {
			return nil, invalid("Field cannot be changed and cleared.")
		}
		seen[key] = true
		delete(values, key)
	}
	fieldErrs := models.FieldErrors{}
	if err := validateScope(fields, values, "", fieldErrs, true); err != nil {
		return nil, err
	}
	if len(fieldErrs) > 0 {
		return nil, &models.ValidationError{Message: "Fix the highlighted fields and try again.", Fields: fieldErrs}
	}
	return values, nil
}
