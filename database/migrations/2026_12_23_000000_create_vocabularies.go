package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func CreateVocabularies(ctx context.Context) error {
	return schema.Create(ctx, "vocabularies", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("key").Length(64).Unique()
		table.String("singular").Length(120)
		table.String("plural").Length(120)
		table.Integer("max_depth")
		table.Timestamps()
	})
}
