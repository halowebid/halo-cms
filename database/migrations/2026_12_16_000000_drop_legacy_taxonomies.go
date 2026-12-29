package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func dropLegacyTaxonomies(ctx context.Context) error {
	for _, table := range []string{"document_terms", "terms", "taxonomies"} {
		if err := schema.DropIfExists(ctx, table); err != nil {
			return err
		}
	}
	return nil
}
