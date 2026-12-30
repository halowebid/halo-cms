package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func CreateTaxonomyTerms(ctx context.Context) error {
	return schema.Create(ctx, "taxonomy_terms", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("vocabulary_id").Length(21)
		table.Foreign("vocabulary_id").References("vocabularies", "id")
		table.String("parent_id").Length(21).Default("")
		table.String("name").Length(160)
		table.String("slug").Length(120)
		table.Integer("depth")
		table.Timestamps()
		table.Unique("vocabulary_id", "parent_id", "slug")
		table.Index("vocabulary_id", "parent_id")
	})
}
