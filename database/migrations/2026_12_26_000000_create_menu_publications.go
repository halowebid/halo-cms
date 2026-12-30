package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createMenuPublications(ctx context.Context) error {
	return schema.Create(ctx, "menu_publications", func(t *schema.Blueprint) {
		t.String("id").Length(21).Primary()
		t.String("menu_id").Length(21)
		t.String("location").Length(64)
		t.String("locale").Length(64)
		t.Integer("version")
		t.String("key").Length(64)
		t.String("name").Length(120)
		t.LongText("items_json")
		t.Unique("location", "locale", "version")
	})
}
