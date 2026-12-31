package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addRecordAPIHistory(ctx context.Context) error {
	return schema.Alter(ctx, "cms_delivery_settings", func(table *schema.Blueprint) {
		table.Boolean("record_api_history").Default(true)
	})
}
