package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func addContentActions(ctx context.Context) error {
	return schema.Alter(ctx, "cms_roles", func(table *schema.Blueprint) { table.Text("content_actions").Nullable() })
}
