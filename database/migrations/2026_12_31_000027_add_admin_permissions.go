package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func addAdminPermissions(ctx context.Context) error {
	return schema.Alter(ctx, "cms_roles", func(table *schema.Blueprint) { table.String("admin_permissions").Length(500).Default("") })
}
