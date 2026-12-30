package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSyncedBlocks(ctx context.Context) error {
	return schema.Create(ctx, "editorial_synced_blocks", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120)
		table.String("locale").Length(64).Default("")
		table.Text("draft_payload")
		table.Text("published_payload").Nullable()
		table.String("draft_revision").Length(21)
		table.String("published_revision").Length(21).Default("")
		table.Text("creator")
		table.Timestamps()
		table.Index("name", "id")
	})
}

func createEditorialSuggestions(ctx context.Context) error {
	return schema.Create(ctx, "editorial_suggestions", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("document_id").Length(21)
		table.String("locale").Length(64).Default("")
		table.String("field_id").Length(21).Default("")
		table.String("anchor_id").Length(64).Default("")
		table.String("base_revision").Length(21).Default("")
		table.String("kind").Length(24)
		table.Text("original_text")
		table.Text("proposed_text")
		table.String("status").Length(24).Default("open")
		table.Text("author")
		table.Text("resolved_by").Default("")
		table.Timestamps()
		table.Index("document_id", "locale", "id")
	})
}

func addCommentAnchors(ctx context.Context) error {
	return schema.Alter(ctx, "editorial_comments", func(table *schema.Blueprint) {
		table.String("field_id").Length(21).Default("")
		table.String("anchor_id").Length(64).Default("")
		table.Text("quote_text").Nullable()
		table.Boolean("placed").Default(true)
	})
}

func createCollabSessions(ctx context.Context) error {
	return schema.Create(ctx, "editorial_collab_sessions", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("document_id").Length(21)
		table.String("locale").Length(64).Default("")
		table.String("field_id").Length(21).Default("")
		table.Text("actor")
		table.String("subject").Length(128)
		table.String("role").Length(16)
		table.String("base_revision").Length(21).Default("")
		table.String("cursor_path").Length(128).Default("")
		table.Timestamp("expires_at")
		table.Boolean("revoked").Default(false)
		table.Timestamps()
		table.Index("document_id", "locale", "field_id")
	})
}
