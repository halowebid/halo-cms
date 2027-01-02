package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	releases "github.com/halowebid/halo-cms/actions/releases"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestReleaseRetryRefreshesSkippedDraftThroughHTTP(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)
	article := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	titleID := article.Fields[0].ID
	for _, title := range []string{"Ready", "Stale"} {
		values, err := json.Marshal(map[string]string{titleID: title})
		if err != nil {
			t.Fatal(err)
		}
		auth.Post("/dashboard/content/"+article.ID, url.Values{
			"schemaRevision": {article.CandidateID}, "locale": {"en"}, "operationId": {title}, "changesJson": {string(values)}, "clearJson": {"[]"},
		}).AssertValid()
	}
	var ready, stale models.Entry
	auth.Get("/dashboard/content/" + article.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(items []models.Entry) bool {
			for _, item := range items {
				switch item.Title {
				case "Ready":
					ready = item
				case "Stale":
					stale = item
				}
			}
			return ready.ID != "" && stale.ID != ""
		}).Etc()
	})
	release, err := releases.Create(ctx, scope, releases.ReleaseInput{Name: "Retry", Mode: models.ReleaseModeAllowPartial})
	if err != nil {
		t.Fatal(err)
	}
	_, err = releases.AddItems(ctx, scope, release.ID, []releases.ItemInput{
		{TypeID: article.ID, DocumentID: ready.ID, Locale: "en", Action: models.ReleaseActionPublish, SchemaRevision: article.CandidateID, ExpectedDraft: ready.DraftID},
		{TypeID: article.ID, DocumentID: stale.ID, Locale: "en", Action: models.ReleaseActionPublish, SchemaRevision: article.CandidateID, ExpectedDraft: stale.DraftID},
	})
	if err != nil {
		t.Fatal(err)
	}
	updatedValues, err := json.Marshal(map[string]string{titleID: "Updated"})
	if err != nil {
		t.Fatal(err)
	}
	auth.Patch("/dashboard/content/"+article.ID+"/"+stale.ID, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"en"}, "expectedDraft": {stale.DraftID}, "operationId": {"update-stale"}, "changesJson": {string(updatedValues)}, "clearJson": {"[]"},
	}).AssertValid()
	auth.Post("/dashboard/releases/"+release.ID+"/execute", url.Values{}).AssertRedirect("/dashboard/releases")
	partial, err := releases.Get(ctx, scope, release.ID)
	if err != nil || partial.Status != models.ReleaseStatusPartial || partial.PublishedCount != 1 || partial.SkippedCount != 1 {
		t.Fatalf("expected one published and one skipped item: release=%+v err=%v", partial, err)
	}
	published, err := entries.Get(ctx, scope, article.ID, ready.ID, "en")
	if err != nil || published.PublishedID == "" {
		t.Fatalf("expected ready entry to be published: entry=%+v err=%v", published, err)
	}
	beforeRetry := published.PublishedID
	auth.Post("/dashboard/releases/"+release.ID+"/retry-skipped", url.Values{"refreshExpected": {"true"}}).AssertRedirect("/dashboard/releases")
	completed, err := releases.Get(ctx, scope, release.ID)
	if err != nil || completed.Status != models.ReleaseStatusDone || completed.PublishedCount != 2 || completed.SkippedCount != 0 {
		t.Fatalf("expected both items published after retry: release=%+v err=%v", completed, err)
	}
	published, err = entries.Get(ctx, scope, article.ID, ready.ID, "en")
	if err != nil || published.PublishedID != beforeRetry {
		t.Fatalf("retry changed already published entry: entry=%+v err=%v", published, err)
	}
	updated, err := entries.Get(ctx, scope, article.ID, stale.ID, "en")
	if err != nil || updated.PublishedID == "" || updated.PublishedID != updated.DraftID || updated.Title != "Updated" {
		t.Fatalf("retry did not publish updated draft: entry=%+v err=%v", updated, err)
	}
}
