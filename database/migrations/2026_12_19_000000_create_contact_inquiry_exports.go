package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createContactInquiryExports(ctx context.Context) error {
	return schema.Create(ctx, "contact_inquiry_exports", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		// Keep the audit event after the inquiry expires.
		table.String("inquiry_id").Length(21).Index()
		table.Text("actor")
		table.Timestamps()
	})
}
