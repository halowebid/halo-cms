package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTokenOwnerSubject(ctx context.Context) error {
	return schema.Alter(ctx, "cms_api_tokens", func(table *schema.Blueprint) {
		table.String("owner_subject").Length(128).Default("")
		table.Text("allowed_types_json").Nullable()
		table.Text("allowed_locales_json").Nullable()
	})
}
