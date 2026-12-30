package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func CreateTermAssignments(ctx context.Context) error {
	return schema.Create(ctx, "term_assignments", func(table *schema.Blueprint) {
		table.String("revision_id").Length(21)
		table.Foreign("revision_id").References("content_revisions", "id")
		table.String("term_id").Length(21)
		table.Foreign("term_id").References("taxonomy_terms", "id")
		table.Integer("position")
		table.Boolean("is_primary")
		table.Unique("revision_id", "term_id")
		table.Unique("revision_id", "position")
		table.Index("term_id", "revision_id")
	})
}
