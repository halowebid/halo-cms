package posttypes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var reservedFieldRenameKeys = map[string]bool{
	"id":           true,
	"document_id":  true,
	"documentid":   true,
	"created_at":   true,
	"updated_at":   true,
	"published_at": true,
	"locale":       true,
	"status":       true,
}

type FieldRenameResult struct {
	TypeID              string `json:"typeId"`
	FieldID             string `json:"fieldId"`
	OldKey              string `json:"oldKey"`
	NewKey              string `json:"newKey"`
	ActiveRevisionID    string `json:"activeRevisionId,omitempty"`
	CandidateRevisionID string `json:"candidateRevisionId"`
}

func renameFieldInSlice(fields []models.Field, fieldID, newKey string, topLevel bool) (oldKey string, isTopLevel bool, found bool, err error) {
	for i := range fields {
		if fields[i].ID == fieldID {
			oldKey = fields[i].Key
			if oldKey == newKey {
				return "", false, true, &models.ValidationError{
					Message: "Choose a different API key for the field rename.",
					Fields:  map[string][]string{"newKey": {"Field already uses that API key."}},
				}
			}
			for j := range fields {
				if j != i && fields[j].Key == newKey {
					return "", false, true, &models.ValidationError{
						Message: "Target API key is already occupied by another field.",
						Fields:  map[string][]string{"newKey": {"Another field already uses this API key."}},
					}
				}
			}
			fields[i].Key = newKey
			// Update sibling condition and constraint references to the old key.
			for j := range fields {
				for ci := range fields[j].Conditions {
					if fields[j].Conditions[ci].FieldKey == oldKey {
						fields[j].Conditions[ci].FieldKey = newKey
					}
				}
				if fields[j].Constraints != nil {
					if fields[j].Constraints.SourceKey == oldKey {
						fields[j].Constraints.SourceKey = newKey
					}
					if fields[j].Constraints.NotBeforeField == oldKey {
						fields[j].Constraints.NotBeforeField = newKey
					}
				}
			}
			return oldKey, topLevel, true, nil
		}
		if fields[i].Kind == "group" || fields[i].Kind == "repeater" {
			okKey, okTop, okFound, subErr := renameFieldInSlice(fields[i].Fields, fieldID, newKey, false)
			if subErr != nil || okFound {
				return okKey, okTop, okFound, subErr
			}
		}
		if fields[i].Kind == "flexible" {
			for li := range fields[i].Layouts {
				okKey, okTop, okFound, subErr := renameFieldInSlice(fields[i].Layouts[li].Fields, fieldID, newKey, false)
				if subErr != nil || okFound {
					return okKey, okTop, okFound, subErr
				}
			}
		}
	}
	return "", false, false, nil
}

// RenameField executes an explicit, atomic field-key rename migration that preserves the
// field's stable ID (and therefore all stored revision values, unique claims, and relations),
// rejects occupied or reserved target keys without partial mutation, and propagates the rename
// to layouts, delivery policies, and field-level role restrictions (Case 25 / D01).
func RenameField(ctx context.Context, actor, typeID, fieldID, newKey string) (FieldRenameResult, error) {
	newKey = strings.TrimSpace(newKey)
	fieldID = strings.TrimSpace(fieldID)
	if !keyPattern.MatchString(newKey) || reservedFieldRenameKeys[strings.ToLower(newKey)] {
		return FieldRenameResult{}, &models.ValidationError{
			Message: "Enter a valid non-reserved lowercase API key.",
			Fields:  map[string][]string{"newKey": {"Use lowercase letters, digits, and underscores (not a reserved system key)."}},
		}
	}

	var result FieldRenameResult
	err := db.Transaction(ctx, func(ctx context.Context) error {
		row, err := db.Table("post_types").
			Select("id", "type_key", "kind", "status", "candidate_id", "active_id", "generation").
			WhereEq("id", typeID).
			First[typeRow](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}

		now := date.Now(ctx).UTC()
		nextActiveID := row.ActiveID
		nextCandidateID := row.CandidateID
		var oldKey string
		var renamedTopLevel bool

		applyToRevision := func(revID, baseID string) (string, error) {
			rev, err := db.Table("type_revisions").
				Select("id", "definition").
				WhereEq("id", revID).
				First[struct {
				ID         string `db:"id"`
				Definition string `db:"definition"`
			}](ctx)
			if err != nil {
				return "", err
			}
			var def models.PostType
			if err := json.Unmarshal([]byte(rev.Definition), &def); err != nil {
				return "", err
			}
			oKey, isTop, found, renameErr := renameFieldInSlice(def.Fields, fieldID, newKey, true)
			if renameErr != nil {
				return "", renameErr
			}
			if !found {
				return "", models.ErrNotFound
			}
			if oldKey == "" {
				oldKey = oKey
				renamedTopLevel = isTop
			}
			def.ID, def.CandidateID, def.ActiveID = row.ID, "", ""
			if err := validate(def); err != nil {
				return "", err
			}
			newRevID, err := gonanoid.New()
			if err != nil {
				return "", err
			}
			encoded, err := json.Marshal(def)
			if err != nil {
				return "", err
			}
			digest := sha256.Sum256(encoded)
			if err := db.Table("type_revisions").Insert(ctx, db.Values{
				"id":          newRevID,
				"type_id":     row.ID,
				"base_id":     baseID,
				"definition":  string(encoded),
				"fingerprint": hex.EncodeToString(digest[:]),
				"actor":       actor,
				"created_at":  now,
			}); err != nil {
				return "", err
			}
			// Projections use field IDs. A key rename does not change their values.
			if _, err := db.Table("revision_projections").WhereEq("schema_id", rev.ID).Update(ctx, db.Values{"schema_id": newRevID}); err != nil {
				return "", err
			}
			return newRevID, nil
		}

		if row.ActiveID != "" {
			newAct, err := applyToRevision(row.ActiveID, row.ActiveID)
			if err != nil {
				return err
			}
			nextActiveID = newAct
			if row.CandidateID == row.ActiveID || row.CandidateID == "" {
				nextCandidateID = newAct
			} else {
				newCand, err := applyToRevision(row.CandidateID, newAct)
				if err != nil {
					return err
				}
				nextCandidateID = newCand
			}
		} else if row.CandidateID != "" {
			newCand, err := applyToRevision(row.CandidateID, "")
			if err != nil {
				return err
			}
			nextCandidateID = newCand
		} else {
			return models.ErrNotFound
		}

		updated, err := db.Table("post_types").
			WhereEq("id", row.ID).
			WhereEq("generation", row.Generation).
			Update(ctx, db.Values{
				"active_id":    nextActiveID,
				"candidate_id": nextCandidateID,
				"generation":   row.Generation + 1,
				"updated_at":   now,
			})
		if err != nil {
			return err
		}
		if updated != 1 {
			return models.ErrConflict
		}

		if renamedTopLevel {
			if err := propagateTopLevelRename(ctx, row.ID, row.Key, oldKey, newKey, now); err != nil {
				return err
			}
		}

		result = FieldRenameResult{
			TypeID:              row.ID,
			FieldID:             fieldID,
			OldKey:              oldKey,
			NewKey:              newKey,
			ActiveRevisionID:    nextActiveID,
			CandidateRevisionID: nextCandidateID,
		}
		return nil
	})
	if err != nil {
		return FieldRenameResult{}, err
	}

	if strings.TrimSpace(actor) != "" {
		_, _ = auditactions.Record(ctx, "schema.field_renamed", actor, "post_type", typeID, map[string]any{
			"fieldId": fieldID,
			"oldKey":  result.OldKey,
			"newKey":  result.NewKey,
		})
	}
	return result, nil
}

func replaceKeyInSlice(items []string, oldKey, newKey string) ([]string, bool) {
	changed := false
	out := make([]string, len(items))
	for i, v := range items {
		if v == oldKey {
			out[i] = newKey
			changed = true
		} else {
			out[i] = v
		}
	}
	return out, changed
}

func propagateTopLevelRename(ctx context.Context, typeID, typeKey, oldKey, newKey string, now time.Time) error {
	// 1. Update saved post_type_layouts referencing oldKey.
	layoutRow, err := db.Table("post_type_layouts").
		Select("list_columns_json", "default_sort", "relation_display_field", "field_widths_json").
		WhereEq("type_id", typeID).
		First[struct {
		ListColumnsJSON      string `db:"list_columns_json"`
		DefaultSort          string `db:"default_sort"`
		RelationDisplayField string `db:"relation_display_field"`
		FieldWidthsJSON      string `db:"field_widths_json"`
	}](ctx)
	if err == nil {
		var cols []string
		_ = json.Unmarshal([]byte(layoutRow.ListColumnsJSON), &cols)
		nextCols, colsChanged := replaceKeyInSlice(cols, oldKey, newKey)

		var widths map[string]string
		_ = json.Unmarshal([]byte(layoutRow.FieldWidthsJSON), &widths)
		widthsChanged := false
		if w, ok := widths[oldKey]; ok {
			delete(widths, oldKey)
			widths[newKey] = w
			widthsChanged = true
		}

		nextRel := layoutRow.RelationDisplayField
		if nextRel == oldKey {
			nextRel = newKey
		}
		nextSort := layoutRow.DefaultSort
		if nextSort == oldKey+"_asc" {
			nextSort = newKey + "_asc"
		} else if nextSort == oldKey+"_desc" {
			nextSort = newKey + "_desc"
		}
		if colsChanged || widthsChanged || nextRel != layoutRow.RelationDisplayField || nextSort != layoutRow.DefaultSort {
			colsEnc, _ := json.Marshal(nextCols)
			widthsEnc, _ := json.Marshal(widths)
			if _, err := db.Table("post_type_layouts").WhereEq("type_id", typeID).Update(ctx, db.Values{
				"list_columns_json":      string(colsEnc),
				"default_sort":           nextSort,
				"relation_display_field": nextRel,
				"field_widths_json":      string(widthsEnc),
				"updated_at":             now,
			}); err != nil {
				return err
			}
		}
	} else if !db.IsNotFound(err) {
		return err
	}

	// 2. Update cms_delivery_policies allowed_fields_json and private_fields_json.
	polRow, err := db.Table("cms_delivery_policies").
		Select("allowed_fields_json", "private_fields_json").
		WhereEq("type_id", typeID).
		First[struct {
		AllowedFieldsJSON string `db:"allowed_fields_json"`
		PrivateFieldsJSON string `db:"private_fields_json"`
	}](ctx)
	if err == nil {
		var allowed, privateFields []string
		_ = json.Unmarshal([]byte(polRow.AllowedFieldsJSON), &allowed)
		_ = json.Unmarshal([]byte(polRow.PrivateFieldsJSON), &privateFields)
		nextAllowed, aChanged := replaceKeyInSlice(allowed, oldKey, newKey)
		nextPrivate, pChanged := replaceKeyInSlice(privateFields, oldKey, newKey)
		if aChanged || pChanged {
			aEnc, _ := json.Marshal(nextAllowed)
			pEnc, _ := json.Marshal(nextPrivate)
			if _, err := db.Table("cms_delivery_policies").WhereEq("type_id", typeID).Update(ctx, db.Values{
				"allowed_fields_json": string(aEnc),
				"private_fields_json": string(pEnc),
				"updated_at":          now,
			}); err != nil {
				return err
			}
		}
	} else if !db.IsNotFound(err) {
		return err
	}

	// 3. Preserve field-level role restrictions (denied_fields & locale_field_grants) across the rename!
	roles, err := db.Table("cms_roles").
		Select("id", "denied_fields", "locale_field_grants").
		Get[struct {
		ID                string `db:"id"`
		DeniedFields      string `db:"denied_fields"`
		LocaleFieldGrants string `db:"locale_field_grants"`
	}](ctx)
	if err != nil {
		return err
	}
	oldQualified := typeKey + "." + oldKey
	newQualified := typeKey + "." + newKey
	for _, r := range roles {
		var denied []string
		_ = json.Unmarshal([]byte(r.DeniedFields), &denied)
		nextDenied, dChanged := replaceKeyInSlice(denied, oldQualified, newQualified)

		var grants []models.LocaleFieldGrant
		_ = json.Unmarshal([]byte(r.LocaleFieldGrants), &grants)
		gChanged := false
		for i := range grants {
			if (grants[i].TypeKey == "" || grants[i].TypeKey == typeKey) && slices.Contains(grants[i].Fields, oldKey) {
				grants[i].Fields, _ = replaceKeyInSlice(grants[i].Fields, oldKey, newKey)
				gChanged = true
			}
		}
		if dChanged || gChanged {
			dEnc, _ := json.Marshal(nextDenied)
			gEnc, _ := json.Marshal(grants)
			if _, err := db.Table("cms_roles").WhereEq("id", r.ID).Update(ctx, db.Values{
				"denied_fields":       string(dEnc),
				"locale_field_grants": string(gEnc),
				"updated_at":          now,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
