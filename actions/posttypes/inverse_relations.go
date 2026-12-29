package posttypes

import (
	"context"

	"github.com/halowebid/halo-cms/models"
)

func checkRelationGraph(ctx context.Context, candidate models.PostType, rows []typeRow) error {
	active := make([]models.PostType, 0, len(rows))
	for _, row := range rows {
		if row.ActiveID == "" || row.Status != "active" {
			continue
		}
		value, err := fromRow(ctx, row, true)
		if err != nil {
			return err
		}
		active = append(active, value)
	}
	return validateRelationGraph(candidate, active)
}

func checkDraftRelationGraph(ctx context.Context, candidate models.PostType, rows []typeRow) error {
	definitions := make([]models.PostType, 0, len(rows))
	targets := make(map[string]bool)
	for _, field := range candidate.Fields {
		if field.Kind == "relation" && field.Constraints != nil {
			targets[field.Constraints.TargetTypeKey] = true
		}
	}
	for _, row := range rows {
		if row.Status != "active" && (row.Status != "draft" || !targets[row.Key]) {
			continue
		}
		active := row.Status == "active" && row.ActiveID != ""
		value, err := fromRow(ctx, row, active)
		if err != nil {
			return err
		}
		definitions = append(definitions, value)
	}
	return validateRelationGraph(candidate, definitions)
}

func validateRelationGraph(candidate models.PostType, active []models.PostType) error {
	types := make(map[string]models.PostType, len(active))
	for _, value := range active {
		types[value.Key] = value
	}
	types[candidate.Key] = candidate

	names := make(map[string]map[string]bool)
	for _, value := range types {
		names[value.Key] = make(map[string]bool)
		for _, field := range value.Fields {
			names[value.Key][field.Key] = true
		}
	}
	for _, source := range types {
		for _, field := range source.Fields {
			c := field.Constraints
			if field.Kind != "relation" || c == nil || c.InverseKey == "" {
				continue
			}
			if _, ok := types[c.TargetTypeKey]; !ok {
				return invalid("Bidirectional relations require an active target post type.")
			}
			targetNames := names[c.TargetTypeKey]
			if targetNames[c.InverseKey] {
				return invalid("Inverse relation key conflicts with a target field or inverse relation.")
			}
			targetNames[c.InverseKey] = true
		}
	}
	return nil
}
