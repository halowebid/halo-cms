package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMediaFolders(ctx context.Context) error {
	return schema.Create(ctx, "media_folders", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120)
		table.String("parent_id").Length(21).Default("")
		table.Timestamps()
		table.Index("parent_id", "name")
	})
}

func createMediaAssets(ctx context.Context) error {
	return schema.Create(ctx, "media_assets", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("folder_id").Length(21).Default("")
		table.String("name").Length(255)
		table.String("filename").Length(255)
		table.String("storage_path").Length(255).Unique()
		table.String("mime_type").Length(120)
		table.BigInteger("size_bytes")
		table.String("sha256").Length(64)
		table.Integer("width").Default(0)
		table.Integer("height").Default(0)
		table.Text("alt_text")
		table.Text("caption")
		table.Text("creator")
		table.Timestamps()
		table.Index("folder_id", "created_at", "id")
		table.Index("mime_type")
	})
}
