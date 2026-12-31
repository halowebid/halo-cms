package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDashboardLayouts(ctx context.Context) error {
	return schema.Create(ctx, "cms_dashboard_layouts", func(table *schema.Blueprint) {
		table.String("subject").Length(128).Primary()
		table.Text("widget_order_json")
		table.Text("hidden_widgets_json")
		table.Timestamps()
	})
}
