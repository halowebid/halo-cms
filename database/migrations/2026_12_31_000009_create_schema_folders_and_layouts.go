package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSchemaFolders(ctx context.Context) error {
	return schema.Create(ctx, "schema_folders", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120)
		table.String("parent_id").Length(21).Default("")
		table.Timestamps()
		table.Index("parent_id", "id")
	})
}

func addPostTypeFolderID(ctx context.Context) error {
	return schema.Alter(ctx, "post_types", func(table *schema.Blueprint) {
		table.String("folder_id").Length(21).Default("")
	})
}

func createPostTypeLayouts(ctx context.Context) error {
	return schema.Create(ctx, "post_type_layouts", func(table *schema.Blueprint) {
		table.String("type_id").Length(21).Primary()
		table.Text("list_columns_json")
		table.String("default_sort").Length(64).Default("updated_desc")
		table.Integer("page_size").Default(25)
		table.String("relation_display_field").Length(64).Default("")
		table.Text("field_widths_json")
		table.Text("updated_by").Default("")
		table.Timestamps()
	})
}
