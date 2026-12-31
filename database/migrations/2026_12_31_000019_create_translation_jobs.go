package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTranslationJobs(ctx context.Context) error {
	return schema.Create(ctx, "cms_translation_jobs", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("type_id").Length(21)
		table.String("document_id").Length(21)
		table.String("source_locale").Length(35)
		table.Text("target_locales_json")
		table.String("status").Length(24)
		table.Text("progress_json")
		table.Text("actor")
		table.Timestamps()
		table.Index("document_id", "status")
	})
}
