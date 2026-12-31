package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTranslationTrash(ctx context.Context) error {
	return schema.Alter(ctx, "document_variants", func(table *schema.Blueprint) {
		table.String("trashed_draft_id").Length(21).Default("")
	})
}
