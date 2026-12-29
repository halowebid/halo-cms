package entries

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/db"
)

type InverseUpdate struct {
	TargetDocumentID, SourceTypeID, FieldID string
	SourceDocumentIDs, ExpectedIDs          []string
}

func UpdateInverse(ctx context.Context, scope models.AccessScope, input InverseUpdate) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		source, err := posttypes.Get(ctx, input.SourceTypeID, true)
		if err != nil {
			return err
		}
		if !scope.CanAccessType(source.Key) || len(source.Locales) > 0 {
			return models.ErrForbidden
		}
		for _, field := range source.Fields {
			c := field.Constraints
			if field.ID != input.FieldID || field.Kind != "relation" || c == nil || c.InverseKey == "" {
				continue
			}
			if !scope.CanAccessField(source.Key, field.Key) || !scope.CanAccessField(c.TargetTypeKey, c.InverseKey) {
				return models.ErrForbidden
			}
			if c.InverseCardinality == "one" && len(input.SourceDocumentIDs) > 1 {
				return invalid("Choose only one linked entry.")
			}
			targetID, err := resolveTargetTypeID(ctx, c.TargetTypeKey, map[string]string{})
			if err != nil {
				return err
			}
			target, err := Get(ctx, scope, targetID, input.TargetDocumentID, "")
			if err != nil {
				return err
			}
			if target.Status != "draft" {
				return models.ErrNotFound
			}
			return syncInverse(ctx, scope, source, field, input)
		}
		return models.ErrNotFound
	})
}

func syncInverse(ctx context.Context, scope models.AccessScope, source models.PostType, field models.Field, input InverseUpdate) error {
	// Reserve the source generation before comparing the submitted selection.
	state, err := db.Table("post_types").WhereEq("id", source.ID).First[typeState](ctx)
	if err != nil {
		return err
	}
	count, err := db.Table("post_types").WhereEq("id", source.ID).WhereEq("active_id", source.ActiveID).WhereEq("generation", state.Generation).Update(ctx, db.Values{"generation": state.Generation + 1})
	if err != nil {
		return err
	}
	if count != 1 {
		return conflict("The source changed. Reload the entry.")
	}
	options, err := InverseOptions(ctx, scope, field.Constraints.TargetTypeKey, input.TargetDocumentID)
	if err != nil {
		return err
	}
	for _, option := range options {
		if option.SourceTypeID != source.ID || option.FieldID != field.ID {
			continue
		}
		expected := slices.Clone(input.ExpectedIDs)
		slices.Sort(expected)
		slices.Sort(option.SelectedIDs)
		if !slices.Equal(expected, option.SelectedIDs) {
			return conflict("The links changed. Reload the entry.")
		}
		selected := slices.Clone(input.SourceDocumentIDs)
		slices.Sort(selected)
		if len(slices.Compact(slices.Clone(selected))) != len(selected) {
			return invalid("Choose each entry only once.")
		}
		// Release exclusive links before another entry claims them.
		for _, id := range expected {
			if _, keep := slices.BinarySearch(selected, id); !keep {
				if err := changeLink(ctx, scope, source, field, id, input.TargetDocumentID, false); err != nil {
					return err
				}
			}
		}
		for _, id := range selected {
			if _, exists := slices.BinarySearch(expected, id); !exists {
				if err := changeLink(ctx, scope, source, field, id, input.TargetDocumentID, true); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return models.ErrForbidden
}

func changeLink(ctx context.Context, scope models.AccessScope, source models.PostType, field models.Field, id, target string, add bool) error {
	entry, err := Get(ctx, scope, source.ID, id, "")
	if err != nil {
		return err
	}
	if entry.Status != "draft" {
		return models.ErrNotFound
	}
	ids, err := relationIDs(field, entry.Values[field.ID])
	if err != nil {
		return err
	}
	if add {
		if field.Constraints.Cardinality == "many" {
			ids = append(ids, target)
		} else {
			ids = []string{target}
		}
	} else {
		ids = slices.DeleteFunc(ids, func(value string) bool { return value == target })
	}
	operation, err := nanoid.New()
	if err != nil {
		return err
	}
	input := Input{SchemaRevision: source.ActiveID, ExpectedDraft: entry.DraftID, OperationID: operation}
	if len(ids) == 0 {
		clear, err := json.Marshal([]string{field.ID})
		if err != nil {
			return err
		}
		input.ClearJSON = string(clear)
	} else {
		value, err := json.Marshal(ids)
		if field.Constraints.Cardinality != "many" {
			value, err = json.Marshal(ids[0])
		}
		if err != nil {
			return err
		}
		changes, err := json.Marshal(map[string]json.RawMessage{field.ID: value})
		if err != nil {
			return err
		}
		input.ChangesJSON = string(changes)
	}
	_, err = Write(ctx, scope, source.ID, id, "update", input)
	return err
}
