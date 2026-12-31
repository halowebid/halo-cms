package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	dashactions "github.com/halowebid/halo-cms/actions/dashboard"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestPersonalDashboardPerUserLayoutTimestampsAndTypeIsolation(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	secretType := createAndActivateType(t, auth, "Secret", "Secrets", "secrets", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})

	aIDs := map[string]string{}
	for _, f := range articleType.Fields {
		aIDs[f.Key] = f.ID
	}
	sIDs := map[string]string{}
	for _, f := range secretType.Fields {
		sIDs[f.Key] = f.ID
	}

	// Publish an Article at T0, then edit draft at T0 + 1h WITHOUT republishing!
	t0 := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	client.TravelTo(t0)
	v1, _ := json.Marshal(map[string]any{aIDs["title"]: "Article A", aIDs["slug"]: "article-a"})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"dash-art-1"}, "changesJson": {string(v1)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})
	ent, err := entries.Get(client.Context(), models.FullAccess(admin.Email), articleType.ID, docID, "")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articleType.CandidateID}, "expectedDraft": {ent.DraftID}, "expectedPublished": {""},
	}).AssertValid()

	// Create a Secret entry as admin.
	sVals, _ := json.Marshal(map[string]any{sIDs["title"]: "Classified Roadmap"})
	auth.Post("/dashboard/content/"+secretType.ID, url.Values{
		"schemaRevision": {secretType.CandidateID}, "operationId": {"dash-sec-1"}, "changesJson": {string(sVals)}, "clearJson": {"[]"},
	}).AssertValid()

	// Edit Article A one hour later without republishing.
	t1 := t0.Add(1 * time.Hour)
	client.TravelTo(t1)
	ent, _ = entries.Get(client.Context(), models.FullAccess(admin.Email), articleType.ID, docID, "")
	v2, _ := json.Marshal(map[string]any{aIDs["title"]: "Article A (Draft Edit)"})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "expectedDraft": {ent.DraftID}, "operationId": {"dash-art-2"},
		"changesJson": {string(v2)}, "clearJson": {"[]"},
	}).AssertValid()

	// Scenario 19: Writer rearranges personal dashboard layout -> Publisher's layout stays default and unchanged!
	writerOrder := []string{"recent_published", "recent_updated", "metrics"}
	if _, err := dashactions.SavePersonalLayout(client.Context(), "writer-subj", writerOrder, []string{"upcoming_releases"}); err != nil {
		t.Fatalf("save writer layout: %v", err)
	}
	writerLayout, _ := dashactions.GetPersonalLayout(client.Context(), "writer-subj")
	publisherLayout, _ := dashactions.GetPersonalLayout(client.Context(), "publisher-subj")
	if writerLayout.WidgetOrder[0] != "recent_published" || len(writerLayout.HiddenWidgets) != 1 {
		t.Fatalf("expected custom writer layout, got %+v", writerLayout)
	}
	if publisherLayout.WidgetOrder[0] != "metrics" || len(publisherLayout.HiddenWidgets) != 0 {
		t.Fatalf("writer layout leaked to publisher: %+v", publisherLayout)
	}

	// Scenario 19: Writer restricted to "articles" sees modified=1, activeTypes=1, ZERO secret counts/titles,
	// and Article A's updatedAt (t1) differs from publishedAt (t0)!
	writerScope := models.AccessScope{
		Actor:            "writer@example.com",
		CanManageContent: true,
		AllowedTypes:     map[string]bool{"articles": true},
	}
	ov, err := dashactions.BuildOverview(client.Context(), writerScope, "writer-subj")
	if err != nil {
		t.Fatalf("build writer overview: %v", err)
	}
	if ov.ActiveTypes != 1 || ov.Drafts != 1 || ov.Modified != 1 || ov.Published != 0 {
		t.Fatalf("expected restricted counts (types=1 drafts=1 modified=1 published=0), got %+v", ov)
	}
	if len(ov.Recent) != 1 || len(ov.RecentlyPublished) != 1 {
		t.Fatalf("expected 1 recent and 1 recentlyPublished item, got recent=%+v pub=%+v", ov.Recent, ov.RecentlyPublished)
	}
	if ov.Recent[0].UpdatedAt == ov.RecentlyPublished[0].PublishedAt {
		t.Fatalf("expected updatedAt (%s) to advance independently of publishedAt (%s)", ov.Recent[0].UpdatedAt, ov.RecentlyPublished[0].PublishedAt)
	}
	for _, r := range ov.Recent {
		if r.Title == "Classified Roadmap" {
			t.Fatal("restricted secret type title leaked into writer personal dashboard")
		}
	}

	// Admin dashboard HTTP route returns Inertia overview with personalLayout & modified count.
	auth.PutJSON("/dashboard/layout", map[string]any{
		"widgetOrderCsv":   "recent_published,metrics",
		"hiddenWidgetsCsv": "upcoming_releases",
	}).AssertOK().AssertSee("recent_published")
	auth.Get("/dashboard").AssertOK().AssertInertia("dashboard")
}
