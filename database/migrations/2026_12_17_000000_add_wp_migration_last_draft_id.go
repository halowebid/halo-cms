package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addWPMigrationLastDraftID(ctx context.Context) error {
	return schema.Alter(ctx, "wp_migration_records", func(table *schema.Blueprint) {
		table.String("last_draft_id").Length(21).Default("")
	})
}
