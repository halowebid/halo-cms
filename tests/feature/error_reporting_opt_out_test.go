package feature_test

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/observability"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestConfiguredErrorReportingOptOutDuringPublication(t *testing.T) {
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"SETUP_TOKEN": setupToken, "AUTH_MODE": "on",
		"OBSERVABILITY_OPT_OUT": "true", "ERROR_REPORTING_ENABLED": "true",
	}))
	password := "sufficiently long password"
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"},
		"email": {"admin@example.com"}, "password": {password}, "password_confirmation": {password},
		"site_name": {"Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.ActingAs(&admin)
	reporter := laravel.ServicesOf[*observability.Reporter](client.Context())
	if reporter == nil {
		t.Fatal("error reporter not configured")
	}
	var reports int
	reporter.SetSink(observability.SinkFunc(func(_ context.Context, _ observability.ErrorReport) error {
		reports++
		return nil
	}))
	_, _, err = integrations.CreateWebhookWithOptions(client.Context(), integrations.WebhookOptions{
		Name: "Unavailable webhook", URL: "http://127.0.0.1:0/", Events: []string{"entry.publish"}, AllowPrivate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	values, err := json.Marshal(map[string]string{pt.Fields[0].ID: "Published with reporting disabled"})
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"opt-out-article"}, "changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID, draftID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {draftID}, "expectedPublished": {""},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")
	entry, err := entries.Get(client.Context(), models.FullAccess(admin.Email), pt.ID, docID, "")
	if err != nil || entry.PublicationState != "published" || entry.PublishedID != draftID {
		t.Fatalf("expected published entry: entry=%+v error=%v", entry, err)
	}
	stats := reporter.Stats()
	if stats.Enabled || stats.Dropped != 1 || stats.Sent != 0 || stats.Failed != 0 || reports != 0 {
		t.Fatalf("expected failed webhook report to be dropped: stats=%+v sink calls=%d", stats, reports)
	}
}
