package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSchemaProposals(ctx context.Context) error {
	return schema.Create(ctx, "cms_schema_proposals", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.Text("prompt")
		table.LongText("proposal_json")
		table.String("status").Length(24)
		table.String("created_type_id").Length(21).Default("")
		table.Text("error_message")
		table.Text("actor")
		table.Text("confirmed_by")
		table.Timestamps()
		table.Index("status", "created_at")
	})
}
