package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTaxonomies(ctx context.Context) error {
	return schema.Create(ctx, "taxonomies", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("key").Length(64).Unique()
		table.String("singular").Length(120)
		table.String("plural").Length(120)
		table.Boolean("hierarchical").Default(false)
		table.String("route_base").Length(120).Default("")
		table.Text("post_types_json")
		table.Timestamps()
	})
}

func createTerms(ctx context.Context) error {
	return schema.Create(ctx, "terms", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("taxonomy_id").Length(21)
		table.Foreign("taxonomy_id").References("taxonomies", "id")
		table.String("parent_id").Length(21).Default("")
		table.String("name").Length(160)
		table.String("slug").Length(160)
		table.Text("description")
		table.Integer("sort_order").Default(0)
		table.Timestamps()
		table.Unique("taxonomy_id", "slug")
		table.Index("taxonomy_id", "parent_id")
	})
}

func createDocumentTerms(ctx context.Context) error {
	return schema.Create(ctx, "document_terms", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("document_id").Length(21)
		table.Foreign("document_id").References("documents", "id")
		table.String("taxonomy_id").Length(21)
		table.Foreign("taxonomy_id").References("taxonomies", "id")
		table.String("term_id").Length(21)
		table.Foreign("term_id").References("terms", "id")
		table.Integer("sort_order").Default(0)
		table.Timestamps()
		table.Unique("document_id", "term_id")
		table.Index("taxonomy_id", "term_id")
	})
}
