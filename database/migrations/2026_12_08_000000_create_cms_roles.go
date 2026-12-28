package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSRoles(ctx context.Context) error {
	return schema.Create(ctx, "cms_roles", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("role_key").Length(64).Unique()
		table.String("name").Length(120)
		table.Boolean("design_types").Default(false)
		table.Boolean("activate_types").Default(false)
		table.Boolean("manage_content").Default(false)
		table.Boolean("publish_content").Default(false)
		table.String("content_scope").Length(16).Default("own")
		table.LongText("allowed_types")
		table.LongText("denied_fields")
		table.Timestamps()
	})
}

func createCMSRoleAssignments(ctx context.Context) error {
	return schema.Create(ctx, "cms_role_assignments", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("subject").Length(128)
		table.String("role_id").Length(21)
		table.Foreign("role_id").References("cms_roles", "id")
		table.Timestamp("created_at")
		table.Unique("subject", "role_id")
		table.Index("subject")
	})
}
