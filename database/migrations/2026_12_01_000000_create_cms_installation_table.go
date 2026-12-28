package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSInstallationTable(ctx context.Context) error {
	return schema.Create(ctx, "cms_installation", func(table *schema.Blueprint) {
		table.String("id").Length(8).Primary()
		table.String("auth_mode").Length(8)
		table.String("admin_user_id").Length(21).Nullable()
		table.String("oidc_subject").Length(255).Nullable()
	})
}
