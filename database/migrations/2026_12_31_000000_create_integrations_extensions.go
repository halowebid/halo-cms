package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addWebhookScopeAndHeaders(ctx context.Context) error {
	return schema.Alter(ctx, "cms_webhooks", func(table *schema.Blueprint) {
		table.Text("type_keys_json").Nullable()
		table.Text("headers_json").Nullable()
	})
}

func createPluginPackages(ctx context.Context) error {
	return schema.Create(ctx, "cms_plugins", func(table *schema.Blueprint) {
		table.String("id").Length(64).Primary()
		table.String("name").Length(120)
		table.String("version").Length(32)
		table.String("sdk_range").Length(32)
		table.Text("manifest_json")
		table.Text("approved_capabilities_json")
		table.Text("pending_capabilities_json")
		table.Boolean("enabled").Default(false)
		table.Boolean("server_worker_enabled").Default(false)
		table.String("status").Length(32).Default("validated")
		table.Text("last_error")
		table.Text("installed_by")
		table.Timestamps()
		table.Index("enabled", "id")
	})
}

func createEmailTemplates(ctx context.Context) error {
	return schema.Create(ctx, "cms_email_templates", func(table *schema.Blueprint) {
		table.String("template_key").Length(64).Primary()
		table.String("subject").Length(255)
		table.Text("text_body")
		table.Text("html_body")
		table.Timestamps()
	})
}
