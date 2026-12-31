package entries

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
)

type DuplicationConflict struct {
	FieldID  string `json:"fieldId"`
	FieldKey string `json:"fieldKey"`
	Label    string `json:"label"`
	Reason   string `json:"reason"`
	Message  string `json:"message"`
}

type DuplicationPlan struct {
	DocumentID     string                `json:"documentId"`
	Locale         string                `json:"locale"`
	RequiresGuided bool                  `json:"requiresGuided"`
	Conflicts      []DuplicationConflict `json:"conflicts"`
}

type GuidedDuplicateInput struct {
	Locale      string                     `json:"locale"`
	Auto        bool                       `json:"auto"`
	Overrides   map[string]json.RawMessage `json:"overrides"`
	ClearFields []string                   `json:"clearFields"`
	OperationID string                     `json:"operationId"`
}

func isExclusiveRelation(field models.Field) bool {
	return field.Kind == "relation" && field.Constraints != nil && field.Constraints.InverseCardinality == "one"
}

func rawValuePresent(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed != "" && trimmed != "null" && trimmed != `""` && trimmed != "[]"
}

// InspectDuplication identifies unique fields, slugs, and exclusive bidirectional relations that require
// explicit author resolution before duplicating a document (Appendix C Scenario 20).
func InspectDuplication(ctx context.Context, scope models.AccessScope, typeID, docID, locale string) (DuplicationPlan, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return DuplicationPlan{}, err
	}
	if pt.Kind == "singleton" {
		return DuplicationPlan{}, &models.ValidationError{
			Message: "Singleton entries cannot be duplicated.",
			Fields:  map[string][]string{"form": {"Singleton entries cannot be duplicated."}},
		}
	}
	entry, err := Get(ctx, scope, typeID, docID, locale)
	if err != nil {
		return DuplicationPlan{}, err
	}
	plan := DuplicationPlan{
		DocumentID: entry.ID,
		Locale:     entry.Locale,
		Conflicts:  []DuplicationConflict{},
	}
	for _, field := range pt.Fields {
		raw := entry.Values[field.ID]
		if field.IsUnique() || field.Kind == "slug" {
			if rawValuePresent(raw) || field.Required {
				plan.Conflicts = append(plan.Conflicts, DuplicationConflict{
					FieldID:  field.ID,
					FieldKey: field.Key,
					Label:    field.Label,
					Reason:   "unique_value",
					Message:  "Supply a new unique value for " + field.Label + " before duplicating.",
				})
			}
			continue
		}
		if isExclusiveRelation(field) && rawValuePresent(raw) {
			plan.Conflicts = append(plan.Conflicts, DuplicationConflict{
				FieldID:  field.ID,
				FieldKey: field.Key,
				Label:    field.Label,
				Reason:   "exclusive_relation",
				Message:  "Exclusive relation " + field.Label + " must be cleared or reassigned so the source keeps its linked record.",
			})
		}
	}
	plan.RequiresGuided = len(plan.Conflicts) > 0
	return plan, nil
}

// GuidedDuplicate blocks automatic duplication when unique or exclusive relation conflicts exist,
// and creates an independent copy only once all conflicting fields are explicitly resolved (Scenario 20).
func GuidedDuplicate(ctx context.Context, scope models.AccessScope, typeID, docID string, input GuidedDuplicateInput) (string, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return "", err
	}
	plan, err := InspectDuplication(ctx, scope, typeID, docID, input.Locale)
	if err != nil {
		return "", err
	}
	if input.Auto && plan.RequiresGuided {
		fields := models.FieldErrors{}
		for _, c := range plan.Conflicts {
			fields.Add(c.FieldKey, c.Message)
		}
		return "", &models.ValidationError{
			Message: "Guided duplication is required to resolve unique fields or exclusive relations.",
			Fields:  fields,
		}
	}

	source, err := Get(ctx, scope, typeID, docID, plan.Locale)
	if err != nil {
		return "", err
	}

	// Build candidate values from source, checking every conflict has an explicit safe resolution.
	values := make(map[string]json.RawMessage, len(source.Values))
	for _, field := range pt.Fields {
		if raw, ok := source.Values[field.ID]; ok {
			copied, _ := cloneLocalizedFieldValue(scope, field, raw)
			if len(copied) > 0 {
				values[field.ID] = copied
			}
		}
	}

	fieldErrors := models.FieldErrors{}
	for _, conflict := range plan.Conflicts {
		override, hasOverride := input.Overrides[conflict.FieldKey]
		if !hasOverride {
			override, hasOverride = input.Overrides[conflict.FieldID]
		}
		cleared := slices.Contains(input.ClearFields, conflict.FieldKey) || slices.Contains(input.ClearFields, conflict.FieldID)

		if conflict.Reason == "unique_value" {
			if !hasOverride && !cleared {
				fieldErrors.Add(conflict.FieldKey, conflict.Message)
				continue
			}
			if hasOverride {
				if strings.TrimSpace(string(override)) == strings.TrimSpace(string(source.Values[conflict.FieldID])) {
					fieldErrors.Add(conflict.FieldKey, "Duplicate must use a different value than the source entry.")
					continue
				}
				values[conflict.FieldID] = override
			} else {
				delete(values, conflict.FieldID)
			}
		}
		if conflict.Reason == "exclusive_relation" {
			if !hasOverride && !cleared {
				fieldErrors.Add(conflict.FieldKey, conflict.Message)
				continue
			}
			if cleared {
				delete(values, conflict.FieldID)
			} else if hasOverride {
				if sharesRelationTarget(source.Values[conflict.FieldID], override) {
					fieldErrors.Add(conflict.FieldKey, "Cannot reuse the source entry's exclusive linked record.")
					continue
				}
				values[conflict.FieldID] = override
			}
		}
	}
	if len(fieldErrors) > 0 {
		return "", &models.ValidationError{
			Message: "Resolve all conflicting fields before completing duplication.",
			Fields:  fieldErrors,
		}
	}

	opID := strings.TrimSpace(input.OperationID)
	if opID == "" {
		rawID, _ := nanoid.New()
		opID = "gdup-" + rawID
	}
	encodedChanges, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	return Write(ctx, scope, typeID, "", "create", Input{
		SchemaRevision: pt.ActiveID,
		Locale:         plan.Locale,
		OperationID:    opID,
		ChangesJSON:    string(encodedChanges),
		ClearJSON:      "[]",
	})
}

func sharesRelationTarget(leftRaw, rightRaw json.RawMessage) bool {
	extract := func(raw json.RawMessage) []string {
		var single string
		if json.Unmarshal(raw, &single) == nil && single != "" {
			return []string{single}
		}
		var many []string
		if json.Unmarshal(raw, &many) == nil {
			return many
		}
		return nil
	}
	left := extract(leftRaw)
	right := extract(rightRaw)
	for _, r := range right {
		if slices.Contains(left, r) {
			return true
		}
	}
	return false
}
