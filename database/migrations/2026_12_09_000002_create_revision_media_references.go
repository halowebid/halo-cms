package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRevisionMediaReferences(ctx context.Context) error {
	return schema.Create(ctx, "revision_media_references", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("revision_id").Length(21)
		table.Foreign("revision_id").References("content_revisions", "id")
		table.String("source_document_id").Length(21)
		table.Foreign("source_document_id").References("documents", "id")
		table.String("field_id").Length(21)
		table.Integer("position").Default(0)
		table.String("asset_id").Length(21)
		table.Foreign("asset_id").References("media_assets", "id")
		table.Index("asset_id")
		table.Index("revision_id")
	})
}
