package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSiteMenus(ctx context.Context) error {
	return schema.Create(ctx, "site_menus", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("key").Length(64).Unique()
		table.String("name").Length(120)
		table.String("location").Length(64).Default("header")
		table.LongText("items_json")
		table.Timestamps()
		table.Index("location", "key")
	})
}

func createSiteRedirects(ctx context.Context) error {
	return schema.Create(ctx, "site_redirects", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("source_path").Length(255).Unique()
		table.String("target_url").Length(512)
		table.Integer("status_code").Default(301)
		table.Boolean("enabled").Default(true)
		table.Integer("hits").Default(0)
		table.Text("notes")
		table.Timestamps()
		table.Index("enabled", "source_path")
	})
}
