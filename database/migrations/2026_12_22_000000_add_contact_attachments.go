package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addContactAttachmentPolicy(ctx context.Context) error {
	return schema.Alter(ctx, "contact_form_revisions", func(t *schema.Blueprint) { t.String("attachments").Length(8).Default("") })
}

func addPrivateContactAttachments(ctx context.Context) error {
	return schema.Alter(ctx, "contact_inquiries", func(t *schema.Blueprint) {
		t.LongText("attachment").Nullable()
		t.String("attachment_hash").Length(64).Default("")
	})
}
