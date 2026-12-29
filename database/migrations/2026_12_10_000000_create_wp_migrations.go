package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWPMigrationSites(ctx context.Context) error {
	return schema.Create(ctx, "wp_migration_sites", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120)
		table.String("source_kind").Length(24)
		table.String("installation").Length(120).Default("")
		table.String("prefix").Length(64).Default("wp_")
		table.String("timezone").Length(64).Default("UTC")
		table.String("status").Length(24).Default("discovered")
		table.LongText("inventory_json")
		table.LongText("snapshot_json")
		table.LongText("mapping_json")
		table.LongText("last_report_json")
		table.Text("creator")
		table.Timestamps()
		table.Index("status", "updated_at")
	})
}

func createWPMigrationRuns(ctx context.Context) error {
	return schema.Create(ctx, "wp_migration_runs", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("site_id").Length(21)
		table.Foreign("site_id").References("wp_migration_sites", "id")
		table.String("mode").Length(24)
		table.String("status").Length(24)
		table.Integer("checkpoint").Default(0)
		table.Integer("created_count").Default(0)
		table.Integer("updated_count").Default(0)
		table.Integer("skipped_count").Default(0)
		table.Integer("error_count").Default(0)
		table.LongText("report_json")
		table.Text("actor")
		table.Timestamps()
		table.Index("site_id", "created_at")
	})
}

func createWPMigrationRecords(ctx context.Context) error {
	return schema.Create(ctx, "wp_migration_records", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("site_id").Length(21)
		table.Foreign("site_id").References("wp_migration_sites", "id")
		table.String("source_type").Length(64)
		table.String("source_id").Length(64)
		table.String("locale").Length(64).Default("")
		table.String("document_id").Length(21)
		table.String("last_hash").Length(64)
		table.Timestamps()
		table.Unique("site_id", "source_type", "source_id", "locale")
		table.Index("site_id", "document_id")
	})
}
