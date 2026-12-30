package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addContactNotificationStatus(ctx context.Context) error {
	return schema.Alter(ctx, "contact_inquiries", func(table *schema.Blueprint) {
		table.String("notification_status").Length(16).Default("disabled").Index()
	})
}
