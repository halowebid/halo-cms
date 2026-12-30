package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCutoverRehearsals(ctx context.Context) error {
	return schema.Create(ctx, "wp_cutover_rehearsals", func(table *schema.Blueprint) {
		table.String("round_id").Length(21).Primary()
		table.Foreign("round_id").References("wp_cutover_reviews", "id")
		table.String("site_id").Length(21)
		table.Index("site_id", "state")
		table.String("review_id").Length(64)
		table.String("state").Length(24)
		table.String("fallback_ref").Length(128)
		table.String("capture_ref").Length(128)
		table.String("recovery_ref").Length(128)
		table.Text("operator")
		table.LongText("baseline_json")
		table.Timestamps()
	})
}
