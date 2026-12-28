package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSPasswordMembers(ctx context.Context) error {
	return schema.Create(ctx, "cms_password_members", func(table *schema.Blueprint) {
		table.String("user_id").Length(21).Primary()
		table.String("status").Length(16)
		table.String("access_key").Length(21)
	})
}
