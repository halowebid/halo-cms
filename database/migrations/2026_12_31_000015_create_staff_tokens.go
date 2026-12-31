package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createStaffTokens(ctx context.Context) error {
	return schema.Create(ctx, "cms_staff_tokens", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("kind").Length(24)
		table.String("email").Length(255)
		table.String("name").Length(120)
		table.String("role_id").Length(21)
		table.String("token_hash").Length(64).Unique()
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.Text("created_by")
		table.Timestamps()
		table.Index("kind", "email", "created_at")
	})
}
