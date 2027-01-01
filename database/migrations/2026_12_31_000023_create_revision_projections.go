package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createRevisionProjections(ctx context.Context) error {
	return schema.Create(ctx, "revision_projections", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("schema_id").Length(21)
		table.Foreign("schema_id").References("type_revisions", "id").CascadeOnDelete()
		table.String("revision_id").Length(21)
		table.Foreign("revision_id").References("content_revisions", "id").CascadeOnDelete()
		table.Unique("schema_id", "revision_id")
		table.Index("revision_id")
		table.LongText("payload")
	})
}
