package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	siteactions "github.com/halowebid/halo-cms/actions/site"
	wpactions "github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestWordPressReconciliationIncrementalSyncAndCutoverRedirects(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Cutover Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Create and activate target post type.
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	auth.Post(postTypesPath, url.Values{
		"label": {"Post"}, "plural": {"Posts"}, "key": {"post"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	// Initial WordPress snapshot with 2 posts.
	v1 := `{
		"installation": "wp-prod",
		"sites": [{
			"blog_id": 1,
			"prefix": "wp_",
			"timezone": "UTC",
			"permalink_structure": "/%year%/%monthnum%/%postname%/",
			"posts": [
				{"id": 101, "type": "post", "status": "publish", "slug": "first-post", "title": "First Post v1", "published_at": "2024-05-10T10:00:00Z"},
				{"id": 102, "type": "post", "status": "publish", "slug": "second-post", "title": "Second Post v1", "published_at": "2024-06-15T10:00:00Z"}
			]
		}]
	}`
	auth.Post("/dashboard/migrations/wordpress", url.Values{
		"name":       {"Prod Site"},
		"sourceText": {v1},
	}).AssertValid()

	sites, err := wpactions.ListSites(client.Context())
	if err != nil || len(sites) != 1 {
		t.Fatalf("expected 1 migration site, got err=%v len=%d", err, len(sites))
	}
	siteID := sites[0].ID
	path := "/dashboard/migrations/wordpress/" + siteID

	filtered := strings.ReplaceAll(v1, `"status": "publish"`, `"status": "live"`)
	auth.Post(path+"/sync", url.Values{"sourceText": {filtered}}).AssertRedirect(path)
	client.CommandArgs([]string{"wordpress:rehearse", "--", siteID}).AssertFailed().
		AssertOutputContains("total=2 create=0 update=0 skip=2 errors=0 excluded=2")
	filteredPlan := previewApproval(t, auth, path)
	auth.Get(path).AssertProp("detail.lastReport.records.0.excluded", true).
		AssertProp("detail.lastReport.records.0.diagnostics.0", "Excluded by status filter (live).")
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).
		AssertSee("No source records match the mapping and status filters.")
	auth.Post(path+"/run", filteredPlan).AssertInvalidMessage("form", "invalid content: No source records match the mapping and status filters.")
	client.AssertDatabaseCount("documents", 0)
	client.AssertDatabaseCount("wp_migration_records", 0)
	auth.Post(path+"/sync", url.Values{"sourceText": {v1}}).AssertRedirect(path)

	// Execute initial import.
	approved := previewApproval(t, auth, path)
	for _, source := range []string{
		strings.Replace(v1, "wp-prod", "other-installation", 1),
		strings.Replace(v1, `"blog_id": 1`, `"blog_id": 2`, 1),
		strings.Replace(v1, `"prefix": "wp_"`, `"prefix": "other_"`, 1),
		`{"installation":"wp-prod","sites":[{"blog_id":1},{"blog_id":2}]}`,
	} {
		auth.Post(path+"/sync", url.Values{"sourceText": {source}}).AssertInvalid("form")
	}
	auth.Post(path+"/run", approved).AssertRedirect(path)

	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).
		AssertSee(`"key":"legacy_redirects"`).AssertSee(`"legacyRedirectsCreated":0`)
	auth.Post(path+"/redirects", url.Values{}).AssertRedirect(path)
	publishImports := func(count int) {
		t.Helper()
		workspace := "/dashboard/content/" + pt.ID
		var drafts []models.Entry
		auth.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries", func(entries []models.Entry) bool {
				drafts = entries
				return len(entries) == count
			}).Etc()
		})
		for _, draft := range drafts {
			if draft.PublishedID == draft.DraftID {
				continue
			}
			auth.Post(workspace+"/"+draft.ID+"/publish", url.Values{
				"expectedPublished": {draft.PublishedID},
				"schemaRevision":    {pt.CandidateID}, "expectedDraft": {draft.DraftID},
			}).AssertValid().AssertRedirect(workspace + "/" + draft.ID + "/edit")
		}
	}
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).
		AssertSee(`"key":"publication"`).AssertSee(`"publishedDocumentCount":0`)
	publishImports(2)
	classicMenu := url.Values{"key": {"classic"}, "name": {"Classic"}, "location": {"header"}, "classic": {`[{"type":"post_type","objectId":"101","title":"First"}]`}}
	auth.Post(path+"/navigation", classicMenu).AssertRedirect("/dashboard/menus")
	auth.Post(path+"/navigation", url.Values{"key": {"block"}, "name": {"Block"}, "location": {"footer"}, "blocks": {`<!-- wp:navigation-link {"label":"Second","kind":"post-type","id":102} /-->`}}).AssertRedirect("/dashboard/menus")
	auth.Post(path+"/navigation", url.Values{"key": {"missing"}, "name": {"Missing"}, "location": {"header"}, "blocks": {`<!-- wp:navigation-link {"label":"Missing","kind":"post-type","id":999} /-->`}}).AssertInvalid()
	client.AssertDatabaseCount("site_menus", 2)
	client.AssertDatabaseCount("menu_publications", 0)
	rec1, err := wpactions.ReconcileSite(client.Context(), siteID)
	if err != nil {
		t.Fatalf("reconcile v1: %v", err)
	}
	if !rec1.ReadyForCutover || rec1.ExistingDocumentCount != 2 || rec1.MissingCount != 0 || rec1.HashDriftCount != 0 {
		t.Fatalf("expected ready reconciliation after v1 import, got %+v", rec1)
	}

	client.CommandArgs([]string{"wordpress:rehearse", "--", siteID}).AssertSuccessful().
		AssertOutputContains("total=2 create=0 update=0 skip=2 errors=0 excluded=0")

	// Incremental sync: modify post #101 and add new post #103 while #102 stays unchanged.
	v2 := `{
		"installation": "wp-prod",
		"sites": [{
			"blog_id": 1,
			"prefix": "wp_",
			"timezone": "UTC",
			"permalink_structure": "/%year%/%monthnum%/%postname%/",
			"posts": [
				{"id": 101, "type": "post", "status": "publish", "slug": "first-post", "title": "First Post v2 Updated", "published_at": "2024-05-10T10:00:00Z"},
				{"id": 102, "type": "post", "status": "publish", "slug": "second-post", "title": "Second Post v1", "published_at": "2024-06-15T10:00:00Z"},
				{"id": 103, "type": "post", "status": "publish", "slug": "third-post", "title": "Third Post New", "published_at": "2024-07-20T10:00:00Z"}
			]
		}]
	}`
	auth.Post("/dashboard/migrations/wordpress/"+siteID+"/sync", url.Values{
		"sourceText": {v2},
	}).AssertRedirect("/dashboard/migrations/wordpress/" + siteID)

	// Reconciliation detects exactly 1 missing + 1 hash drift before re-running import.
	recDrift, err := wpactions.ReconcileSite(client.Context(), siteID)
	if err != nil {
		t.Fatalf("reconcile drift: %v", err)
	}
	if recDrift.ReadyForCutover || recDrift.MissingCount != 1 || recDrift.HashDriftCount != 1 {
		t.Fatalf("expected 1 missing + 1 drift after sync, got %+v", recDrift)
	}

	// Re-run import -> delta applied (1 created, 1 updated, 1 skipped).
	auth.Post(path+"/run", previewApproval(t, auth, path)).AssertRedirect(path)

	detail, _ := wpactions.GetSiteDetail(client.Context(), siteID)
	if detail.LastReport == nil || detail.LastReport.CreatedCount != 1 || detail.LastReport.UpdatedCount != 1 || detail.LastReport.SkippedCount != 1 {
		t.Fatalf("expected 1 created, 1 updated, 1 skipped on incremental run, got %+v", detail.LastReport)
	}

	// Generate legacy WordPress 301 redirects.
	auth.Post("/dashboard/migrations/wordpress/"+siteID+"/redirects", url.Values{}).
		AssertRedirect("/dashboard/migrations/wordpress/" + siteID)

	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).
		AssertSee("2 public source records need publication")
	publishImports(3)
	client.Get("/content/post/first-post").AssertOK().AssertProp("document.title", "First Post v2 Updated")

	redirects, err := siteactions.ListRedirects(client.Context())
	if err != nil || len(redirects) != 3 {
		t.Fatalf("expected 3 legacy 301 redirects, got err=%v len=%d", err, len(redirects))
	}

	// Verify legacy permalink redirects to /content/post/first-post.
	resp := client.WithoutRedirects().Get("/2024/05/first-post")
	resp.AssertStatus(http.StatusMovedPermanently)
	resp.AssertHeader("Location", "/content/post/first-post")

	// Download JSON reconciliation audit report.
	auth.Get("/dashboard/migrations/wordpress/" + siteID + "/reconciliation.json").
		AssertOK().
		AssertSee(`"readyForCutover":true`)

	reviewID := func() string {
		t.Helper()
		report, err := wpactions.ReconcileSite(client.Context(), siteID)
		if err != nil || len(report.ReviewID) != 64 {
			t.Fatalf("missing review ID: %v", err)
		}
		return report.ReviewID
	}
	original := reviewID()
	testCutoverReviewers(t, client, auth, path, original)
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(original)
	// The second site reuses WordPress IDs but has independent URLs and approval.
	second := strings.NewReplacer("wp-prod", "wp-secondary", "first-post", "secondary-first", "second-post", "secondary-second").Replace(v1)
	auth.Post("/dashboard/migrations/wordpress", url.Values{
		"name": {"Secondary Site"}, "sourceText": {second},
	}).AssertValid()
	sites, err = wpactions.ListSites(client.Context())
	if err != nil || len(sites) != 2 {
		t.Fatalf("expected two independent sites: %v", err)
	}

	var compareProfile string
	for _, candidate := range sites {
		if candidate.ID != siteID {
			compareProfile = "/dashboard/migrations/wordpress/" + candidate.ID + "/profiles/" + siteID
		}
	}
	client.NewBrowser().Get(compareProfile).AssertRedirect("/auth/login")
	auth.Get(compareProfile).AssertOK().AssertJSONPath("compatibility", "exact").AssertJSONPath("pilotReviewId", original).AssertJSONPath("report.totalRecords", 2).AssertJSONMissingPath("report.planId")
	auth.Get(path + "/profiles/" + siteID).AssertStatus(409)
	changedSettings := strings.Replace(v2, `"timezone": "UTC"`, `"timezone": "Asia/Tokyo"`, 1)
	changedSettings = strings.Replace(changedSettings, `"id": 101`, `"id": 101,"terms":{"category":["garden"]},"meta":{"caption":"new"}`, 1)
	auth.Post(path+"/sync", url.Values{"sourceText": {changedSettings}}).AssertValid().AssertRedirect(path)
	auth.Get(path + "/reconciliation.json").AssertSee(`"reviewApproved":false`)
	auth.Get(compareProfile).AssertStatus(409)
	changedDetail, err := wpactions.GetSiteDetail(client.Context(), siteID)
	if err != nil {
		t.Fatal(err)
	}
	delta := changedDetail.Inventory.Delta
	if delta == nil || len(delta.TermsChanged) != 1 || delta.TermsChanged[0].ID != "101" || len(delta.MetadataChanged) != 1 || delta.MetadataChanged[0].ID != "101" || len(delta.SettingsChanged) != 1 || delta.SettingsChanged[0] != "timezone" {
		t.Fatalf("unexpected saved final delta: %+v", delta)
	}
	if reviewID() == original {
		t.Fatal("settings change reused reconciliation review")
	}
	auth.Post(path+"/sync", url.Values{"sourceText": {v2}}).AssertValid().AssertRedirect(path)
	if reviewID() != original {
		t.Fatal("identical inputs changed review ID")
	}
	adminReport := auth.Get(path + "/reconciliation.json")
	adminReport.AssertSee(`"reviewApproved":false`)
	client.AssertDatabaseCount("wp_cutover_reviews", 2)
	rule := redirects[0]
	auth.Patch("/dashboard/redirects/"+rule.ID, url.Values{"enabled": {"false"}}).AssertValid()
	if reviewID() == original {
		t.Fatal("disabled redirect reused reconciliation review")
	}
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).AssertSee(`"legacyRedirectsCreated":2`)
	auth.Patch("/dashboard/redirects/"+rule.ID, url.Values{"enabled": {"true"}}).AssertValid()
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":true`)

	draftSource := strings.Replace(v2, `"status": "publish"`, `"status": "draft"`, 1)
	auth.Post(path+"/sync", url.Values{"sourceText": {draftSource}}).AssertValid().AssertRedirect(path)
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).AssertSee(`1 published destination records lack a public source`)
	client.Get("/content/post/first-post").AssertOK()

	// An incomplete export must not remove a previously imported document.
	partial := strings.Replace(v2, `"id": 103`, `"id": 104`, 1)
	partial = strings.Replace(partial, `"type": "post", "status": "publish", "slug": "third-post"`, `"type": "attachment", "status": "inherit", "slug": "third-post"`, 1)
	auth.Post(path+"/sync", url.Values{"sourceText": {partial}}).AssertRedirect(path)
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).AssertSee(`"key":"source_absent"`).AssertSee(`post:103`)
	client.AssertDatabaseCount("documents", 3)
	client.AssertDatabaseCount("wp_migration_records", 3)

	excluded := strings.Replace(v2, `"id": 103, "type": "post", "status": "publish"`, `"id": 103, "type": "post", "status": "private"`, 1)
	auth.Post(path+"/sync", url.Values{"sourceText": {excluded}}).AssertRedirect(path)
	approved = previewApproval(t, auth, path)
	for _, mode := range []string{"dry_run", "execute"} {
		if mode == "execute" {
			auth.Post(path+"/run", approved).AssertRedirect(path)
		}
		auth.Get(path).AssertOK().AssertProp("detail.lastReport.mode", mode).
			AssertProp("detail.lastReport.skippedCount", 3).
			AssertProp("detail.lastReport.records.2.sourceId", "103").
			AssertProp("detail.lastReport.records.2.excluded", true)
		auth.Get(path + "/reconciliation.json").AssertOK().
			AssertSee(`"readyForCutover":false`).AssertSee(`"key":"source_excluded"`).AssertSee(`post:103`)
	}
	client.AssertDatabaseCount("documents", 3)
	client.AssertDatabaseCount("wp_migration_records", 3)
	client.AssertDatabaseCount("content_revisions", 4)

	auth.Post(path+"/sync", url.Values{"sourceText": {v2}}).AssertRedirect(path)
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":true`)

	for _, site := range sites {
		if site.ID == siteID {
			continue
		}
		secondary := "/dashboard/migrations/wordpress/" + site.ID
		approval := previewApproval(t, auth, secondary)
		auth.Post(secondary+"/run", approved).AssertInvalid("form")
		client.AssertDatabaseCount("documents", 3)
		auth.Post(secondary+"/run", approval).AssertRedirect(secondary)
		client.AssertDatabaseCount("documents", 5)
		client.AssertDatabaseCount("wp_migration_records", 5)
		auth.Get(secondary + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).
			AssertSee(`"existingDocumentCount":2`).AssertSee(`"publishedDocumentCount":0`)
	}
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":true`).
		AssertSee(`"existingDocumentCount":3`).AssertSee(`"publishedDocumentCount":3`)
	client.Get("/content/post/first-post").AssertOK().AssertProp("document.title", "First Post v2 Updated")
	client.Get("/content/post/secondary-first").AssertStatus(http.StatusNotFound)

	auth.Delete("/dashboard/redirects/" + rule.ID).AssertValid()
	auth.Post("/dashboard/redirects", url.Values{"sourcePath": {rule.SourcePath}, "targetUrl": {"/unrelated"}, "statusCode": {"301"}}).AssertValid()
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`).AssertSee(`"legacyRedirectsCreated":2`)
}

func testCutoverReviewers(t *testing.T, client, admin *laraveltest.Client, path, reviewID string) {
	t.Helper()
	const password = "fixture reviewer password"
	review := path + "/review"
	subjects := map[string]string{"reviewId": reviewID}
	reviewers := map[string]*laraveltest.Client{}
	for _, role := range []string{"editorial", "operations", "dataOwner"} {
		email := strings.ToLower(role) + "@example.com"
		admin.Post("/dashboard/users", url.Values{"name": {role}, "email": {email}, "password": {password}}).AssertRedirect("/dashboard/users")
		user, err := model.Query[models.User]().WhereEq("email", email).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		subjects[role] = user.ID
		reviewer := client.NewBrowser()
		reviewer.Post("/auth/login", url.Values{"email": {email}, "password": {password}}).AssertRedirect("/dashboard")
		reviewers[role] = reviewer
	}
	client.NewBrowser().Get(review).AssertRedirect("/auth/login")
	editorial := subjects["editorial"]
	subjects["editorial"] = subjects["operations"]
	admin.PostJSON(review, subjects).AssertStatus(422)
	subjects["editorial"] = editorial
	reviewers["editorial"].PostJSON(review, subjects).AssertForbidden()
	admin.PostJSON(review, subjects).AssertCreated()
	admin.Get(review).AssertForbidden()
	round, err := wpactions.CurrentReview(client.Context(), strings.TrimPrefix(path, "/dashboard/migrations/wordpress/"))
	if err != nil || round.ID == "" {
		t.Fatal("missing review round", err)
	}
	admin.PostJSON(review, subjects).AssertCreated()
	reviewers["editorial"].PostJSON(review+"/approvals", map[string]string{"reviewId": reviewID, "roundId": round.ID}).AssertStatus(409)
	admin.Get(path + "/reconciliation.json").AssertSee(`"reviewApproved":false`)
	round, err = wpactions.CurrentReview(client.Context(), strings.TrimPrefix(path, "/dashboard/migrations/wordpress/"))
	if err != nil || round.ID == "" {
		t.Fatal("missing replacement round", err)
	}
	drill := path + "/rehearsals/" + round.ID
	start := map[string]string{"reviewId": reviewID, "fallbackRef": "fixture-router-v1", "recoveryRef": "isolated-garden-restore", "captureRef": "frozen-fixture-v2"}
	client.NewBrowser().Get(drill).AssertRedirect("/auth/login")
	reviewers["operations"].PostJSON(drill, start).AssertForbidden()
	admin.PostJSON(drill, start).AssertStatus(409)
	for _, role := range []string{"editorial", "operations", "dataOwner"} {
		reviewer := reviewers[role]
		reviewer.Get(review).AssertOK().AssertJSONPath("responsibility", role).AssertJSONPath("report.reviewId", reviewID)
		reviewer.PostJSON(review+"/approvals", map[string]string{"reviewId": "stale", "roundId": round.ID}).AssertStatus(409)
		admin.Get(path + "/reconciliation.json").AssertSee(`"reviewApproved":false`)
		for range 2 {
			reviewer.PostJSON(review+"/approvals", map[string]string{"reviewId": reviewID, "roundId": round.ID}).AssertStatus(204)
		}
	}
	admin.Get(path + "/reconciliation.json").AssertSee(`"reviewApproved":true`)
	admin.PostJSON(drill, map[string]string{"reviewId": reviewID}).AssertStatus(422)
	admin.PostJSON(drill, start).AssertCreated().AssertJSONPath("state", "observing")
	admin.PostJSON(drill, start).AssertOK().AssertJSONPath("state", "observing")
	start["fallbackRef"] = "different-router"
	admin.PostJSON(drill, start).AssertStatus(409)
	admin.Get(drill).AssertOK().AssertJSONPath("fallbackRef", "fixture-router-v1").AssertJSONPath("roundId", round.ID)
	reviewers["editorial"].Get(drill + "/ledger").AssertForbidden()
	reviewers["editorial"].Get(drill).AssertForbidden()
	checkRehearsalLedger(t, admin, client.NewBrowser(), drill)
}
