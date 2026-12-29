package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createEditorialReviews(ctx context.Context) error {
	return schema.Create(ctx, "editorial_reviews", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("document_id").Length(21)
		table.Foreign("document_id").References("documents", "id")
		table.String("locale").Length(64).Default("")
		table.String("stage").Length(32).Default("draft")
		table.Text("reviewer")
		table.Text("note")
		table.Timestamps()
		table.Unique("document_id", "locale")
		table.Index("stage", "updated_at")
	})
}

func createEditorialComments(ctx context.Context) error {
	return schema.Create(ctx, "editorial_comments", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("document_id").Length(21)
		table.Foreign("document_id").References("documents", "id")
		table.String("locale").Length(64).Default("")
		table.Text("author")
		table.Text("body")
		table.Boolean("resolved").Default(false)
		table.Timestamps()
		table.Index("document_id", "locale", "created_at")
	})
}
