package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createCutoverReviews(ctx context.Context) error {
	return schema.Create(ctx, "wp_cutover_reviews", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("site_id").Length(21)
		table.Index("site_id")
		table.Foreign("site_id").References("wp_migration_sites", "id")
		table.String("review_id").Length(64)
		table.Text("opened_by")
		for _, role := range []string{"editorial", "operations", "data_owner"} {
			table.String(role).Length(128)
			table.String(role + "_approved_at").Length(40).Default("")
		}
		table.Timestamps()
	})
}

func addCutoverRound(ctx context.Context) error {
	return schema.Alter(ctx, "wp_migration_sites", func(table *schema.Blueprint) { table.String("review_round_id").Length(21).Default("") })
}
