package posttypes

import (
	"context"

	"github.com/halowebid/halo-cms/models"
)

func createStarterCompanions(ctx context.Context, actor, starterKey string, candidate models.PostType, rows []typeRow) error {
	starters, err := Starters()
	if err != nil {
		return err
	}
	var companions []Companion
	for _, starter := range starters {
		if starter.Key == starterKey {
			companions = starter.Companions
			break
		}
	}
	if companions == nil {
		return invalid("Unknown starter.")
	}
	referenced := map[string]bool{}
	var collect func([]models.Field)
	collect = func(fields []models.Field) {
		for _, field := range fields {
			if field.Kind == "relation" && field.Constraints != nil {
				referenced[field.Constraints.TargetTypeKey] = true
			}
			collect(field.Fields)
			for _, layout := range field.Layouts {
				collect(layout.Fields)
			}
		}
	}
	collect(candidate.Fields)
	for _, companion := range companions {
		if !referenced[companion.Key] || candidate.Key == companion.Key {
			continue
		}
		exists := false
		for _, row := range rows {
			if row.Key != companion.Key {
				continue
			}
			if row.Kind != "collection" || (row.Status != "active" && row.Status != "draft") {
				return invalid("Companion type is not compatible.")
			}
			exists = true
		}
		if exists {
			continue
		}
		definition := models.PostType{Key: companion.Key, Label: companion.Label, Plural: companion.Plural, Kind: "collection", Fields: []models.Field{{Key: "name", Label: "Name", Kind: "text", Required: true}}}
		if _, err := Save(ctx, actor, "", definition, ""); err != nil {
			return err
		}
	}
	return nil
}
