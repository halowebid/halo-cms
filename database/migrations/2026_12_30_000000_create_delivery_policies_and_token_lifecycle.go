package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addAPITokenLifecycle(ctx context.Context) error {
	return schema.Alter(ctx, "cms_api_tokens", func(table *schema.Blueprint) {
		table.String("audience").Length(24).Default("content")
		table.String("description").Length(255).Default("")
		table.Timestamp("expires_at").Nullable()
		table.Text("grants_json").Nullable()
	})
}

func createDeliveryPolicies(ctx context.Context) error {
	return schema.Create(ctx, "cms_delivery_policies", func(table *schema.Blueprint) {
		table.String("type_id").Length(21).Primary()
		table.Foreign("type_id").References("post_types", "id")
		table.Boolean("public_read").Default(false)
		table.Text("allowed_fields_json")
		table.Text("private_fields_json")
		table.Integer("api_version").Default(1)
		table.Text("key_aliases_json")
		table.Boolean("graphql_enabled").Default(false)
		table.Timestamps()
	})
}

func createDeliverySettings(ctx context.Context) error {
	return schema.Create(ctx, "cms_delivery_settings", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.Boolean("graphql_enabled").Default(false)
		table.Boolean("openapi_public").Default(false)
		table.Integer("max_page_size").Default(100)
		table.Integer("max_depth").Default(4)
		table.Integer("max_query_cost").Default(100)
		table.Timestamps()
	})
}
