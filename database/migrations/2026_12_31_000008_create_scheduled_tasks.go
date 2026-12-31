package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createScheduledTasks(ctx context.Context) error {
	return schema.Create(ctx, "cms_scheduled_tasks", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120)
		table.String("task_kind").Length(64)
		table.String("cron_expr").Length(64)
		table.String("timezone").Length(64).Default("UTC")
		table.Timestamp("starts_at").Nullable()
		table.Timestamp("ends_at").Nullable()
		table.Boolean("enabled").Default(true)
		table.Timestamp("last_run_at").Nullable()
		table.String("last_status").Length(24).Default("")
		table.Text("last_error").Default("")
		table.Integer("run_count").Default(0)
		table.Text("creator")
		table.Timestamps()
		table.Index("enabled", "id")
	})
}
