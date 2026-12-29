package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createACFGroupBindings(ctx context.Context) error {
	return schema.Create(ctx, "acf_group_bindings", func(table *schema.Blueprint) {
		table.String("group_key").Length(128).Primary()
		table.String("type_id").Length(21).Unique()
		table.Foreign("type_id").References("post_types", "id")
	})
}
