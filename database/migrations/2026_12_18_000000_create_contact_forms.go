package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createContactFormRevisions(ctx context.Context) error {
	return schema.Create(ctx, "contact_form_revisions", func(t *schema.Blueprint) {
		t.String("id").Length(21).Primary()
		t.Integer("version").Unique()
		t.String("email_label").Length(100)
		t.String("message_label").Length(100)
		t.Timestamps()
	})
}

func createContactInquiries(ctx context.Context) error {
	return schema.Create(ctx, "contact_inquiries", func(t *schema.Blueprint) {
		t.String("id").Length(21).Primary()
		t.Integer("form_version")
		t.Foreign("form_version").References("contact_form_revisions", "version")
		t.String("submission_key").Length(32)
		t.Unique("form_version", "submission_key")
		t.String("email").Length(254)
		t.Text("message")
		t.String("status").Length(16).Default("new")
		t.Timestamps()
	})
}
