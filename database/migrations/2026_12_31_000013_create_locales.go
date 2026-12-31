package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createLocales(ctx context.Context) error {
	return schema.Create(ctx, "cms_locales", func(table *schema.Blueprint) {
		table.String("code").Length(35).Primary()
		table.String("name").Length(80)
		table.Boolean("is_default").Default(false)
		table.Timestamps()
	})
}
