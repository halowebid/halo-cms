package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addRoleLocaleAndConditionGrants(ctx context.Context) error {
	return schema.Alter(ctx, "cms_roles", func(table *schema.Blueprint) {
		table.Boolean("locale_restricted").Default(false)
		table.Text("allowed_locales").Default("[]")
		table.Text("locale_field_grants").Default("[]")
		table.String("condition_key").Length(64).Default("")
	})
}
