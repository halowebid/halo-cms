package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAuditLogs(ctx context.Context) error {
	return schema.Create(ctx, "cms_audit_logs", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("event").Length(80)
		table.String("actor").Length(128)
		table.String("resource_type").Length(64).Default("")
		table.String("resource_id").Length(64).Default("")
		table.Text("details_json").Nullable()
		table.Timestamp("created_at")
		table.Index("created_at", "id")
		table.Index("event", "actor")
	})
}
