package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addEditorialReviewAssignee(ctx context.Context) error {
	return schema.Alter(ctx, "editorial_reviews", func(table *schema.Blueprint) {
		table.String("assignee").Length(128).Default("")
		table.String("workflow_id").Length(21).Default("")
	})
}

func createReviewWorkflows(ctx context.Context) error {
	return schema.Create(ctx, "editorial_workflows", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120).Unique()
		table.String("required_publish_stage").Length(64).Default("")
		table.Text("stages_json")
		table.Timestamps()
	})
}

func createReviewWorkflowTypes(ctx context.Context) error {
	return schema.Create(ctx, "editorial_workflow_types", func(table *schema.Blueprint) {
		table.String("type_id").Length(21).Primary()
		table.Foreign("type_id").References("post_types", "id")
		table.String("workflow_id").Length(21)
		table.Foreign("workflow_id").References("editorial_workflows", "id")
		table.Timestamps()
		table.Index("workflow_id")
	})
}

func createEditorialReleases(ctx context.Context) error {
	return schema.Create(ctx, "editorial_releases", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("name").Length(120)
		table.String("mode").Length(24).Default("all_required")
		table.String("status").Length(24).Default("pending")
		table.Timestamp("scheduled_at").Nullable()
		table.String("timezone").Length(64).Default("UTC")
		table.Boolean("group_notifications").Default(false)
		table.String("failure_reason").Length(255).Default("")
		table.Integer("published_count").Default(0)
		table.Integer("unpublished_count").Default(0)
		table.Integer("skipped_count").Default(0)
		table.Text("creator")
		table.Text("executed_by")
		table.Timestamp("executed_at").Nullable()
		table.Timestamps()
		table.Index("status", "scheduled_at")
	})
}

func createEditorialReleaseItems(ctx context.Context) error {
	return schema.Create(ctx, "editorial_release_items", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("release_id").Length(21)
		table.Foreign("release_id").References("editorial_releases", "id")
		table.String("type_id").Length(21)
		table.String("document_id").Length(21)
		table.String("locale").Length(64).Default("")
		table.String("action").Length(16).Default("publish")
		table.String("unpublish_mode").Length(32).Default("keep_draft")
		table.String("schema_revision").Length(21).Default("")
		table.String("expected_draft").Length(21).Default("")
		table.String("expected_published").Length(21).Default("")
		table.String("outcome").Length(24).Default("pending")
		table.String("outcome_detail").Length(255).Default("")
		table.Timestamps()
		index := table.Unique("release_id", "type_id", "document_id", "locale")
		if db.From(ctx).Dialect() == db.MySQL {
			index.Name("release_document_locale_unique")
		}
		table.Index("release_id", "outcome")
	})
}

func createWebhookDeliveries(ctx context.Context) error {
	return schema.Create(ctx, "cms_webhook_deliveries", func(table *schema.Blueprint) {
		table.String("id").Length(21).Primary()
		table.String("webhook_id").Length(21)
		table.Foreign("webhook_id").References("cms_webhooks", "id")
		table.String("delivery_key").Length(128)
		table.String("event_name").Length(64)
		table.Integer("status_code").Default(0)
		table.Text("error_text")
		table.Timestamp("delivered_at")
		table.Unique("webhook_id", "delivery_key")
		table.Index("event_name", "delivered_at")
	})
}
