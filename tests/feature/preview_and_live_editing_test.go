package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestPreviewSessionIsolationOriginExpiryCloseAndLiveEditingReconnect(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess(admin.Email)

	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	})
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	if _, err := delivery.SavePolicy(ctx, delivery.PolicyInput{
		TypeID:        pt.ID,
		PublicRead:    true,
		AllowedFields: []string{"title", "slug"},
		APIVersion:    1,
	}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	// Create and publish Entry A (en + fr), and create published-then-modified Entry B (en).
	valsA, _ := json.Marshal(map[string]any{ids["title"]: "Entry A Published", ids["slug"]: "entry-a"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"d12-a-create"}, "locale": {"en"}, "changesJson": {string(valsA)}, "clearJson": {"[]"},
	}).AssertValid()

	var docAID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docAID = v; return v != "" }).Etc()
	})
	entryA, err := entries.Get(ctx, scope, pt.ID, docAID, "en")
	if err != nil {
		t.Fatalf("get A: %v", err)
	}
	auth.Post("/dashboard/content/"+pt.ID+"/"+docAID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {entryA.DraftID}, "expectedPublished": {""}, "locale": {"en"},
	}).AssertValid()

	// Create French draft of A (NOT published yet).
	valsAFR, _ := json.Marshal(map[string]any{ids["title"]: "Article A Brouillon FR", ids["slug"]: "article-a-fr"})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docAID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {""}, "operationId": {"d12-a-fr"}, "locale": {"fr"}, "changesJson": {string(valsAFR)}, "clearJson": {"[]"},
	}).AssertValid()
	entryAFR, err := entries.Get(ctx, scope, pt.ID, docAID, "fr")
	if err != nil {
		t.Fatalf("get A fr: %v", err)
	}

	// Create and publish Entry B, then keep an unpublished draft edit on B.
	valsB, _ := json.Marshal(map[string]any{ids["title"]: "Entry B Live", ids["slug"]: "entry-b"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"d12-b-create"}, "locale": {"en"}, "changesJson": {string(valsB)}, "clearJson": {"[]"},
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
	entryB, _ := entries.Get(ctx, scope, pt.ID, docBID, "en")
	auth.Post("/dashboard/content/"+pt.ID+"/"+docBID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {entryB.DraftID}, "expectedPublished": {""}, "locale": {"en"},
	}).AssertValid()

	// Separate editor preview session vs anonymous public delivery session (D12).
	previewBrowser := client.NewBrowser().ActingAs(&admin)
	publicBrowser := client.NewBrowser()

	// Switch to French preview for Entry A: edit page issues session preview grant.
	previewBrowser.Get("/dashboard/content/" + pt.ID + "/" + docAID + "/edit?locale=fr").AssertOK()
	frPreviewURL := "/dashboard/content/" + pt.ID + "/" + docAID + "/preview?locale=fr&revision=" + url.QueryEscape(entryAFR.DraftID)
	frLiveURL := "/dashboard/content/" + pt.ID + "/" + docAID + "/preview/live?locale=fr&revision=" + url.QueryEscape(entryAFR.DraftID)

	previewRes := previewBrowser.Get(frPreviewURL)
	previewRes.AssertOK().
		AssertHeader("Cache-Control", "no-store").
		AssertHeader("X-Robots-Tag", "noindex, nofollow").
		AssertSee("Article A Brouillon FR")

	// Public delivery session MUST NOT see the unpublished French draft!
	publicBrowser.Get("/api/v2/articles?locale=fr").AssertOK().AssertDontSee("Article A Brouillon FR")
	publicBrowser.Get(frPreviewURL).AssertRedirect("/auth/login")

	// Cross-origin preview requests MUST be rejected with 403 on both Preview and LivePreview (D12).
	previewBrowser.WithHeader("Origin", "https://attacker.example").Get(frPreviewURL).AssertStatus(http.StatusForbidden)
	previewBrowser.WithHeader("Sec-Fetch-Site", "cross-site").Get(frLiveURL).AssertStatus(http.StatusForbidden)

	// Missing locale / missing preview route MUST return a recoverable 404 without crashing (D12).
	missingLocaleLive := previewBrowser.Get("/dashboard/content/" + pt.ID + "/" + docAID + "/preview/live?locale=de&revision=" + url.QueryEscape(entryAFR.DraftID))
	missingLocaleLive.AssertStatus(http.StatusNotFound).AssertSee("PREVIEW_ROUTE_MISSING").AssertSee(`"recoverable":true`)
	missingLocalePage := previewBrowser.Get("/dashboard/content/" + pt.ID + "/" + docAID + "/preview?locale=de&revision=" + url.QueryEscape(entryAFR.DraftID))
	missingLocalePage.AssertStatus(http.StatusNotFound).AssertHeader("Cache-Control", "no-store").AssertSee("previewError")

	// Closing preview explicitly revokes the preview grant so refreshing fails with 404 (D12).
	previewBrowser.Post("/dashboard/content/"+pt.ID+"/"+docAID+"/preview/close?locale=fr", nil).
		AssertRedirect("/dashboard/content/" + pt.ID)
	previewBrowser.Get(frPreviewURL).AssertStatus(http.StatusNotFound)
	previewBrowser.Get(frLiveURL).AssertStatus(http.StatusNotFound).AssertSee("PREVIEW_UNAVAILABLE")

	// D13 Live editing on Entry B: autosave updates live preview, reconnect replay does not duplicate edits or silently publish.
	previewBrowser.Get("/dashboard/content/" + pt.ID + "/" + docBID + "/edit?locale=en").AssertOK()
	entryBBefore, _ := entries.Get(ctx, scope, pt.ID, docBID, "en")
	bChanges, _ := json.Marshal(map[string]any{ids["title"]: "Entry B Live Draft Edit"})

	autoRes1 := previewBrowser.Post("/dashboard/content/"+pt.ID+"/"+docBID+"/autosave", url.Values{
		"schemaRevision":  {pt.CandidateID},
		"expectedDraft":   {entryBBefore.DraftID},
		"expectedVersion": {entryBBefore.Version},
		"operationId":     {"d13-autosave-op-1"},
		"locale":          {"en"},
		"changesJson":     {string(bChanges)},
		"clearJson":       {"[]"},
	})
	autoRes1.AssertOK()
	var saved1 struct {
		DraftID string `json:"draftId"`
	}
	if err := json.Unmarshal([]byte(autoRes1.Body), &saved1); err != nil || saved1.DraftID == "" {
		t.Fatalf("decode autosave 1: err=%v body=%s", err, autoRes1.Body)
	}

	// Live preview immediately reflects the saved draft revision.
	bLiveURL := "/dashboard/content/" + pt.ID + "/" + docBID + "/preview/live?locale=en&revision=" + url.QueryEscape(saved1.DraftID)
	previewBrowser.Get(bLiveURL).AssertOK().AssertSee("Entry B Live Draft Edit")

	// Public delivery MUST still serve the original published title (autosave never silently publishes).
	publicBrowser.Get("/api/v2/articles/" + docBID + "?locale=en").AssertOK().
		AssertSee("Entry B Live").
		AssertDontSee("Entry B Live Draft Edit")

	// Simulate frontend disconnect and reconnect replaying the same autosave operationId:
	// must NOT duplicate revisions or lose input!
	revsBeforeReplay, _ := entries.ListRevisions(ctx, scope, pt.ID, docBID, "en")
	autoResReplay := previewBrowser.Post("/dashboard/content/"+pt.ID+"/"+docBID+"/autosave", url.Values{
		"schemaRevision":  {pt.CandidateID},
		"expectedDraft":   {entryBBefore.DraftID},
		"expectedVersion": {entryBBefore.Version},
		"operationId":     {"d13-autosave-op-1"},
		"locale":          {"en"},
		"changesJson":     {string(bChanges)},
		"clearJson":       {"[]"},
	})
	autoResReplay.AssertOK()
	revsAfterReplay, _ := entries.ListRevisions(ctx, scope, pt.ID, docBID, "en")
	if len(revsAfterReplay) != len(revsBeforeReplay) {
		t.Fatalf("reconnect replay duplicated revision: before=%d after=%d", len(revsBeforeReplay), len(revsAfterReplay))
	}

	// Expired preview grant after 10 minutes returns recoverable PREVIEW_EXPIRED on LivePreview.
	previewBrowser.Travel(10 * time.Minute)
	previewBrowser.Get(bLiveURL).AssertStatus(http.StatusNotFound).AssertSee("PREVIEW_EXPIRED").AssertSee(`"recoverable":true`)
}
