package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createFieldUniqueClaims(ctx context.Context) error {
	return schema.Create(ctx, "field_unique_claims", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("type_id").Length(21)
		table.Foreign("type_id").References("post_types", "id")
		table.String("field_id").Length(21)
		table.String("locale").Length(64)
		table.String("normalized_value").Length(255)
		table.String("document_id").Length(21)
		table.Foreign("document_id").References("documents", "id")
		index := table.Unique("type_id", "field_id", "locale", "normalized_value")
		if db.From(ctx).Dialect() == db.MySQL {
			index.Name("field_claim_value_unique")
		}
		table.Index("document_id")
	})
}
