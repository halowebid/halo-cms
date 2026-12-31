package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	relactions "github.com/halowebid/halo-cms/actions/releases"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestScheduledReleaseMixedActionsSkippedRetryAndDSTTransitionD17(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)

	// Record webhook events emitted during release execution and skipped-item retry.
	var mu sync.Mutex
	type hookEvent struct {
		Event string
		Data  map[string]any
	}
	var received []hookEvent
	hookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Event string         `json:"event"`
			Data  map[string]any `json:"data"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		received = append(received, hookEvent{Event: body.Event, Data: body.Data})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer hookServer.Close()

	_, _, err := integrations.CreateWebhookWithOptions(ctx, integrations.WebhookOptions{
		Name:         "Release Observer",
		URL:          hookServer.URL,
		Events:       []string{"release.completed", "entry.publish", "entry.unpublish"},
		AllowPrivate: true,
	})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}

	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	titleID := pt.Fields[0].ID

	// Create Entry A (en draft to publish) and Entry B (en + fr published; fr to unpublish).
	valsA, _ := json.Marshal(map[string]any{titleID: "Entry A Initial Draft"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"d17-a-1"}, "changesJson": {string(valsA)}, "clearJson": {"[]"},
	}).AssertValid()
	var docAID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docAID = v; return v != "" }).Etc()
	})
	entryA, _ := entries.Get(ctx, scope, pt.ID, docAID, "en")

	valsB, _ := json.Marshal(map[string]any{titleID: "Entry B Live EN"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"d17-b-1"}, "changesJson": {string(valsB)}, "clearJson": {"[]"},
	}).AssertValid()
	var docBID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		var list []models.Entry
		props.Where("entries", func(v []models.Entry) bool { list = v; return len(v) == 2 }).Etc()
		for _, item := range list {
			if item.ID != docAID {
				docBID = item.ID
			}
		}
	})
	entryBEN, _ := entries.Get(ctx, scope, pt.ID, docBID, "en")
	auth.Post("/dashboard/content/"+pt.ID+"/"+docBID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "expectedDraft": {entryBEN.DraftID}, "expectedPublished": {""},
	}).AssertValid()

	valsBFR, _ := json.Marshal(map[string]any{titleID: "Entry B Live FR"})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docBID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"fr"}, "expectedDraft": {""}, "operationId": {"d17-b-fr-1"}, "changesJson": {string(valsBFR)}, "clearJson": {"[]"},
	}).AssertValid()
	entryBFR, _ := entries.Get(ctx, scope, pt.ID, docBID, "fr")
	auth.Post("/dashboard/content/"+pt.ID+"/"+docBID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"fr"}, "expectedDraft": {entryBFR.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	entryBFR, _ = entries.Get(ctx, scope, pt.ID, docBID, "fr")

	// 1. Create an allow_partial release combining publish (A en) + unpublish (B fr).
	rel, err := relactions.Create(ctx, scope, relactions.ReleaseInput{
		Name: "Mixed Partial Release",
		Mode: models.ReleaseModeAllowPartial,
	})
	if err != nil {
		t.Fatalf("create release: %v", err)
	}
	if _, err := relactions.AddItems(ctx, scope, rel.ID, []relactions.ItemInput{
		{
			TypeID: pt.ID, DocumentID: docAID, Locale: "en",
			Action: models.ReleaseActionPublish, SchemaRevision: pt.CandidateID,
			ExpectedDraft: entryA.DraftID, ExpectedPublished: "",
		},
		{
			TypeID: pt.ID, DocumentID: docBID, Locale: "fr",
			Action: models.ReleaseActionUnpublish, UnpublishMode: "keep_draft", SchemaRevision: pt.CandidateID,
			ExpectedDraft: entryBFR.DraftID, ExpectedPublished: entryBFR.PublishedID,
		},
	}); err != nil {
		t.Fatalf("add release items: %v", err)
	}

	// Edit Entry A's draft AFTER scheduling -> A becomes stale (draft_changed) and will be skipped!
	valsAEdit, _ := json.Marshal(map[string]any{titleID: "Entry A Edited After Scheduling"})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docAID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "expectedDraft": {entryA.DraftID}, "operationId": {"d17-a-edit"}, "changesJson": {string(valsAEdit)}, "clearJson": {"[]"},
	}).AssertValid()

	// Clear setup publish events so we measure only release execution and skipped-item retry webhooks.
	mu.Lock()
	received = nil
	mu.Unlock()

	// Execute release: B fr unpublishes, A en is skipped -> status=partial.
	ran, err := relactions.Execute(ctx, scope, rel.ID, hookServer.Client())
	if err != nil {
		t.Fatalf("execute release: %v", err)
	}
	if ran.Status != models.ReleaseStatusPartial || ran.PublishedCount != 0 || ran.UnpublishedCount != 1 || ran.SkippedCount != 1 {
		t.Fatalf("expected partial(pub=0 unpub=1 skip=1), got status=%q pub=%d unpub=%d skip=%d", ran.Status, ran.PublishedCount, ran.UnpublishedCount, ran.SkippedCount)
	}
	bFRState, _ := entries.Get(ctx, scope, pt.ID, docBID, "fr")
	if bFRState.PublicationState != "draft" {
		t.Fatalf("expected B fr unpublished, got %q", bFRState.PublicationState)
	}

	// 2. Retry ONLY skipped items via HTTP route with refreshExpected=true (D17).
	retried, err := relactions.RetrySkipped(ctx, scope, rel.ID, true, hookServer.Client())
	if err != nil {
		t.Fatalf("retry skipped: %v", err)
	}
	if retried.Status != models.ReleaseStatusDone || retried.PublishedCount != 1 || retried.UnpublishedCount != 1 || retried.SkippedCount != 0 {
		t.Fatalf("expected done(pub=1 unpub=1 skip=0) after retry, got status=%q pub=%d unpub=%d skip=%d", retried.Status, retried.PublishedCount, retried.UnpublishedCount, retried.SkippedCount)
	}
	aFinal, _ := entries.Get(ctx, scope, pt.ID, docAID, "en")
	if aFinal.PublicationState != "published" {
		t.Fatalf("expected Entry A published after retry, got %q", aFinal.PublicationState)
	}

	// Verify webhook event counts: 1 entry.unpublish (never re-emitted on retry!), 1 entry.publish (from retry), 2 release.completed.
	mu.Lock()
	unpubHooks, pubHooks, compHooks := 0, 0, 0
	for _, ev := range received {
		switch ev.Event {
		case "entry.unpublish":
			unpubHooks++
		case "entry.publish":
			pubHooks++
		case "release.completed":
			compHooks++
		}
	}
	mu.Unlock()
	if unpubHooks != 1 || pubHooks != 1 || compHooks != 2 {
		t.Fatalf("expected 1 unpublish, 1 publish, 2 release.completed webhooks; got unpub=%d pub=%d completed=%d", unpubHooks, pubHooks, compHooks)
	}

	// Re-calling retry-skipped HTTP route on an already-done release is rejected cleanly.
	auth.Post("/dashboard/releases/"+rel.ID+"/retry-skipped", url.Values{"refreshExpected": {"true"}}).AssertInvalid("form")

	// 3. DST spring-forward transition with explicit named timezone America/New_York and saved UTC instant (D17):
	//    2026-03-08 02:00 jumps to 03:00 EDT (-04:00), so 2026-03-08T03:30 America/New_York == 2026-03-08T07:30:00Z!
	preDST := time.Date(2026, 3, 8, 6, 30, 0, 0, time.UTC) // 01:30 EST
	client.TravelTo(preDST)

	dstVals, _ := json.Marshal(map[string]any{titleID: "DST Launch Article"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"d17-dst-1"}, "changesJson": {string(dstVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var dstDocID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		var list []models.Entry
		props.Where("entries", func(v []models.Entry) bool { list = v; return len(v) == 3 }).Etc()
		for _, item := range list {
			if item.ID != docAID && item.ID != docBID {
				dstDocID = item.ID
			}
		}
	})
	dstEntry, _ := entries.Get(ctx, scope, pt.ID, dstDocID, "en")

	dstRel, err := relactions.Create(ctx, scope, relactions.ReleaseInput{
		Name:        "Spring DST Release",
		Mode:        models.ReleaseModeAllRequired,
		ScheduledAt: "2026-03-08T03:30",
		Timezone:    "America/New_York",
	})
	if err != nil {
		t.Fatalf("create DST release: %v", err)
	}
	if dstRel.Timezone != "America/New_York" || dstRel.ScheduledAt != "2026-03-08T07:30:00Z" {
		t.Fatalf("expected America/New_York saved as 2026-03-08T07:30:00Z (EDT -04:00), got tz=%q scheduledAt=%q", dstRel.Timezone, dstRel.ScheduledAt)
	}
	if _, err := relactions.AddItems(ctx, scope, dstRel.ID, []relactions.ItemInput{{
		TypeID: pt.ID, DocumentID: dstDocID, Locale: "en",
		Action: models.ReleaseActionPublish, SchemaRevision: pt.CandidateID,
		ExpectedDraft: dstEntry.DraftID, ExpectedPublished: "",
	}}); err != nil {
		t.Fatalf("add DST item: %v", err)
	}

	// 1 minute before the saved UTC instant (07:29Z): must NOT fire early!
	client.TravelTo(time.Date(2026, 3, 8, 7, 29, 0, 0, time.UTC))
	processedEarly, err := relactions.ProcessDue(ctx, hookServer.Client())
	if err != nil || processedEarly != 0 {
		t.Fatalf("expected 0 processed before DST UTC instant, got %d err=%v", processedEarly, err)
	}

	// Exactly at saved UTC instant (07:30Z = 03:30 EDT): fires and publishes!
	client.TravelTo(time.Date(2026, 3, 8, 7, 30, 0, 0, time.UTC))
	processedDue, err := relactions.ProcessDue(ctx, hookServer.Client())
	if err != nil || processedDue != 1 {
		t.Fatalf("expected 1 processed at DST UTC instant, got %d err=%v", processedDue, err)
	}
	dstAfter, _ := entries.Get(ctx, scope, pt.ID, dstDocID, "en")
	if dstAfter.PublicationState != "published" {
		t.Fatalf("expected DST entry published at 07:30Z, got %q", dstAfter.PublicationState)
	}
}
