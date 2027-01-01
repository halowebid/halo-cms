package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createDocumentPasswords(ctx context.Context) error {
	return schema.Create(ctx, "document_passwords", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("document_id").Length(21)
		table.Foreign("document_id").References("documents", "id").CascadeOnDelete()
		table.String("field_id").Length(21)
		table.Unique("document_id", "field_id")
		table.String("password_hash").Length(255)
	})
}
