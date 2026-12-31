package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addVariantPublicationTimestamps(ctx context.Context) error {
	return schema.Alter(ctx, "document_variants", func(table *schema.Blueprint) {
		table.Timestamp("published_at").Nullable()
		table.Timestamp("first_published_at").Nullable()
	})
}
