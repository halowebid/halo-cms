package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSOIDCMembers(ctx context.Context) error {
	return schema.Create(ctx, "cms_oidc_members", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("subject_key").Length(64).Unique()
		table.String("status").Length(16)
		table.String("access_key").Length(21)
	})
}
