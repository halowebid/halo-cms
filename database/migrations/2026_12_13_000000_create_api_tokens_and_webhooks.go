package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSAPITokens(ctx context.Context) error {
	return schema.Create(ctx, "cms_api_tokens", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120)
		table.String("token_prefix").Length(24)
		table.String("token_hash").Length(64).Unique()
		table.String("scopes").Length(255)
		table.String("last_used_at").Length(40).Default("")
		table.Boolean("revoked").Default(false)
		table.Text("creator")
		table.Timestamps()
		table.Index("revoked", "created_at")
	})
}

func createCMSWebhooks(ctx context.Context) error {
	return schema.Create(ctx, "cms_webhooks", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120)
		table.String("url").Length(512)
		table.Text("events_json")
		table.String("secret").Length(128)
		table.Boolean("enabled").Default(true)
		table.Integer("last_status").Default(0)
		table.Text("last_error")
		table.Timestamps()
		table.Index("enabled", "created_at")
	})
}
