package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMediaAIJobs(ctx context.Context) error {
	return schema.Create(ctx, "cms_media_ai_jobs", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("asset_id").Length(21)
		table.Foreign("asset_id").References("media_assets", "id")
		table.String("mode").Length(16)
		table.String("status").Length(24)
		table.Text("generated_alt")
		table.Text("error_message")
		table.Text("actor")
		table.Timestamps()
		table.Index("asset_id", "id")
		table.Index("status", "created_at")
	})
}
