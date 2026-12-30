package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func AddSharedPublication(ctx context.Context) error {
	return schema.Alter(ctx, "document_variants", func(table *schema.Blueprint) {
		table.String("shared_published_id").Length(21).Default("")
	})
}
