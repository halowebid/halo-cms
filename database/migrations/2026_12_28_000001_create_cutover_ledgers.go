package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCutoverLedgers(ctx context.Context) error {
	return schema.Create(ctx, "wp_cutover_ledgers", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("round_id").Length(21)
		table.Foreign("round_id").References("wp_cutover_rehearsals", "round_id")
		table.String("state").Length(24)
		table.Unique("round_id", "state")
		table.Text("operator")
		table.String("fallback_check").Length(128)
		table.String("reconciliation_ref").Length(128)
		table.LongText("ledger_json")
		table.Timestamps()
	})
}
