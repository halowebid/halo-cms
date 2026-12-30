package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addContactFieldRules(ctx context.Context) error {
	return schema.Alter(ctx, "contact_form_revisions", func(table *schema.Blueprint) {
		table.Boolean("email_optional").Default(false)
		table.Boolean("message_optional").Default(false)
		table.String("email_when_message").Length(100).Default("")
	})
}
