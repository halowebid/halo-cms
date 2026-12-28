package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createDocuments(ctx context.Context) error {
	return schema.Create(ctx, "documents", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("type_id").Length(21)
		table.Foreign("type_id").References("post_types", "id")
		table.String("slot").Length(21)
		table.Unique("type_id", "slot")
		table.LongText("title")
		table.String("status").Length(16)
		table.Text("creator")
		table.Timestamps()
		table.Index("type_id", "status", "updated_at", "id")
	})
}

func createDocumentVariants(ctx context.Context) error {
	return schema.Create(ctx, "document_variants", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("document_id").Length(21)
		table.Foreign("document_id").References("documents", "id")
		table.String("locale").Length(64)
		table.String("draft_id").Length(21)
		table.String("published_id").Length(21)
		table.Integer("version").Default(0)
		table.Unique("document_id", "locale")
	})
}

func createContentRevisions(ctx context.Context) error {
	return schema.Create(ctx, "content_revisions", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("variant_id").Length(21)
		table.Foreign("variant_id").References("document_variants", "id")
		table.String("schema_id").Length(21)
		table.Foreign("schema_id").References("type_revisions", "id")
		table.String("parent_id").Length(21)
		table.LongText("payload")
		table.String("origin").Length(32)
		table.Text("actor")
		table.Timestamp("created_at")
		table.Index("variant_id", "created_at", "id")
	})
}

func createEntryOperations(ctx context.Context) error {
	return schema.Create(ctx, "entry_operations", func(table *schema.Blueprint) {
		table.String("id").Length(64).Primary()
		table.String("fingerprint").Length(64)
		table.String("document_id").Length(21)
		table.Foreign("document_id").References("documents", "id")
		table.Timestamp("created_at")
	})
}
