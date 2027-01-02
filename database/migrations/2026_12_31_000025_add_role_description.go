package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func addRoleDescription(ctx context.Context) error {
	return schema.Alter(ctx, "cms_roles", func(table *schema.Blueprint) { table.String("description").Length(500).Default("") })
}
