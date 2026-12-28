package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addSiteSettings(ctx context.Context) error {
	return schema.Alter(ctx, "cms_installation", func(table *schema.Blueprint) {
		table.Text("site_settings").Nullable()
	})
}
