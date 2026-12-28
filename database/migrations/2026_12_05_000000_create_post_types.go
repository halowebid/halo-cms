package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createPostTypes(ctx context.Context) error {
	return schema.Create(ctx, "post_types", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("type_key").Unique()
		table.String("kind").Length(16)
		table.String("status").Length(16)
		table.String("candidate_id").Length(21)
		table.String("active_id").Length(21)
		table.Integer("generation").Default(0)
		table.Timestamps()
	})
}

func createTypeRevisions(ctx context.Context) error {
	return schema.Create(ctx, "type_revisions", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("type_id").Length(21)
		table.Foreign("type_id").References("post_types", "id")
		table.String("base_id").Length(21)
		table.LongText("definition")
		table.String("fingerprint").Length(64)
		table.Text("actor")
		table.Timestamp("created_at")
		table.Index("type_id", "created_at", "id")
	})
}
