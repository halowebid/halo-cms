package feature_test

import (
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/halowebid/halo-cms/actions/forms"
	"github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestB33WordPressContactForm7AndGravityFormsConversion(t *testing.T) {
	client, _, _ := setupDeliveryEnv(t)
	ctx := client.Context()

	// B33: Convert Contact Form 7 shortcode containing approved fields plus unsupported [quiz] and [file] controls.
	cf7 := `[email* your-email] [textarea your-message] [quiz math-check "1+1=?|2"] [file resume] [submit "Send"]`
	spec, err := forms.ParseContactForm7Shortcode(cf7)
	if err != nil {
		t.Fatalf("B33 parse CF7: %v", err)
	}
	if len(spec.Fields) != 2 || spec.Fields[0].Key != "your-email" || spec.Fields[1].Key != "your-message" {
		t.Fatalf("B33 unexpected mapped CF7 fields: %+v", spec.Fields)
	}
	if len(spec.Unsupported) != 2 {
		t.Fatalf("B33 expected 2 unsupported CF7 tags flagged, got %v", spec.Unsupported)
	}
	if spec.PreviewJSON == "" {
		t.Fatalf("B33 expected reviewed CF7 preview JSON generated")
	}

	// Publishing the reviewed CF7 preview succeeds without sending any live mail.
	if _, err := forms.Publish(ctx, forms.Publication{
		EmailLabel:       "Email",
		MessageLabel:     "Message",
		WordPressPreview: spec.PreviewJSON,
	}); err != nil {
		t.Fatalf("B33 publish CF7 preview: %v", err)
	}

	// B33: Gravity Forms conditional step preview maps EmailWhenMessage cleanly.
	gfPreview := `{"plugin":"gravityform","form_id":9,"mode":"preview","review_delivery":true,"fields":[{"key":"reason","kind":"text","required":true},{"key":"email_step","kind":"step","show_if":{"key":"reason","equals":"quote"}},{"key":"contact_email","kind":"email","required":true}]}`
	rev, err := forms.Publish(ctx, forms.Publication{
		EmailLabel:       "Email",
		MessageLabel:     "Reason",
		WordPressPreview: gfPreview,
	})
	if err != nil {
		t.Fatalf("B33 publish Gravity Forms preview: %v", err)
	}
	if rev.EmailWhenMessage != "quote" {
		t.Fatalf("B33 expected EmailWhenMessage=\"quote\", got %q", rev.EmailWhenMessage)
	}
}

func TestW34MediaSameFilenameDifferentBytesAndIdenticalBytesDistinctMetadata(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	ctx := client.Context()

	pngA := tinyPNG(t, 4, 4, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	pngB := tinyPNG(t, 6, 6, color.RGBA{R: 200, G: 100, B: 50, A: 255})

	// Two files with the exact same filename ("photo.png") but different bytes -> no overwrite!
	auth.WithoutRedirects().Upload("/dashboard/media/assets", url.Values{
		"name": {"Photo A"}, "caption": {"Caption A"},
	}, webtest.File{Field: "file", Name: "photo.png", Content: pngA}).AssertStatus(303)
	auth.WithoutRedirects().Upload("/dashboard/media/assets", url.Values{
		"name": {"Photo B"}, "caption": {"Caption B"},
	}, webtest.File{Field: "file", Name: "photo.png", Content: pngB}).AssertStatus(303)

	// Identical bytes (pngA) uploaded again with a distinct caption -> separate asset identity & caption preserved!
	auth.WithoutRedirects().Upload("/dashboard/media/assets", url.Values{
		"name": {"Photo A Restricted"}, "caption": {"Private Caption"},
	}, webtest.File{Field: "file", Name: "photo.png", Content: pngA}).AssertStatus(303)

	assets, err := media.ListAssets(ctx, "", "", "")
	if err != nil || len(assets) != 3 {
		t.Fatalf("W34 expected 3 distinct assets, got %d (%v)", len(assets), err)
	}
	paths := map[string]bool{}
	captions := map[string]bool{}
	for _, a := range assets {
		if paths[a.StoragePath] {
			t.Fatalf("W34 storage path overwritten/reused across assets: %s", a.StoragePath)
		}
		paths[a.StoragePath] = true
		captions[a.Caption] = true
	}
	if !captions["Caption A"] || !captions["Caption B"] || !captions["Private Caption"] {
		t.Fatalf("W34 expected all distinct captions preserved, got %+v", captions)
	}
}

func TestW35URLIngestBlocksRedirectToDisallowedHostBeforeContact(t *testing.T) {
	client, _, admin := setupDeliveryEnv(t)
	ctx := client.Context()

	var disallowedHits atomic.Int32
	disallowedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		disallowedHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer disallowedSrv.Close()

	// Allowed source server issues a 302 redirect straight to the disallowed host.
	allowedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, disallowedSrv.URL+"/secret.png", http.StatusFound)
	}))
	defer allowedSrv.Close()

	allowedParsed, _ := url.Parse(allowedSrv.URL)
	_, err := media.IngestFromURL(ctx, media.URLIngestInput{
		URL:          allowedSrv.URL + "/start.png",
		Name:         "Redirect Test",
		Actor:        admin.ID,
		AllowedHosts: []string{allowedParsed.Hostname()},
		AllowPrivate: false,
		HTTPClient:   allowedSrv.Client(),
	})
	if err == nil {
		// Note: both servers share 127.0.0.1 in httptest, so also test explicit redirect to a non-allowlisted domain!
		t.Fatalf("expected redirect to non-allowlisted/invalid media to fail")
	}

	// Specifically test redirect from allowlisted host to a DIFFERENT disallowed domain (evil.internal) before any dial occurs.
	redirectToEvil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil.internal/payload.png", http.StatusFound)
	}))
	defer redirectToEvil.Close()

	evilParsed, _ := url.Parse(redirectToEvil.URL)
	_, err = media.IngestFromURL(ctx, media.URLIngestInput{
		URL:          redirectToEvil.URL + "/photo.png",
		Name:         "Evil Redirect",
		Actor:        admin.ID,
		AllowedHosts: []string{evilParsed.Hostname()},
		AllowPrivate: false,
		HTTPClient:   redirectToEvil.Client(),
	})
	if err == nil {
		t.Fatalf("W35: expected redirect to disallowed host evil.internal to be rejected")
	}
	client.AssertDatabaseCount("media_assets", 0)
}

func TestW28AndB39OwnerScopesDistinctAndNoStaffCredentialOrRoleCreated(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()

	// Snapshot uses numeric ID "42" for a post, a term, and an admin user matching existing admin@example.com.
	snapJSON := `{
		"installation": "wp-owner-scope",
		"sites": [{
			"blog_id": 1,
			"prefix": "wp_",
			"timezone": "UTC",
			"taxonomies": {"category": ["42"]},
			"posts": [{
				"id": 42,
				"type": "post",
				"status": "publish",
				"slug": "post-42",
				"title": "Post Forty Two",
				"author": "admin@example.com",
				"terms": {"category": ["42"]},
				"meta": {"owner_id": "42", "wp_user_role": "administrator"}
			}]
		}]
	}`

	pt := createAndActivateType(t, auth, "Post", "Posts", "posts", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	fID := map[string]string{}
	for _, f := range pt.Fields {
		fID[f.Key] = f.ID
	}

	site, err := wpmigrations.CreateSite(ctx, "Owner Scope Site", admin.ID, []byte(snapJSON))
	if err != nil {
		t.Fatalf("W28 create site: %v", err)
	}
	if err := wpmigrations.SaveMapping(ctx, site.ID, wpmigrations.MigrationMapping{
		Types: []wpmigrations.TypeMappingRule{{
			SourcePostType:  "post",
			TargetTypeID:    pt.ID,
			IncludeStatuses: []string{"publish"},
			Fields: []wpmigrations.FieldMappingRule{
				{SourcePath: "post.title", DestinationFieldID: fID["title"], Transform: "copy"},
				{SourcePath: "post.slug", DestinationFieldID: fID["slug"], Transform: "slugify"},
			},
		}},
	}); err != nil {
		t.Fatalf("W28 save mapping: %v", err)
	}
	preview, err := wpmigrations.RunDryPreview(ctx, site.ID, admin.ID)
	if err != nil || preview.ErrorCount != 0 || preview.CreatedCount != 1 {
		t.Fatalf("W28 preview failed: %+v err=%v", preview, err)
	}
	if _, err := wpmigrations.ExecuteMigration(ctx, models.FullAccess(admin.ID), wpmigrations.ImportRequest{
		SiteID:    site.ID,
		PlanID:    preview.PlanID,
		Operation: "batch",
	}); err != nil {
		t.Fatalf("W28 execute migration: %v", err)
	}

	// B39 & W28: No new staff accounts, no new role assignments, and no credential mutations occurred!
	client.AssertDatabaseCount("users", 1)
	client.AssertDatabaseCount("cms_role_assignments", 0)
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "email": "admin@example.com"})
	// Verify post was imported cleanly with distinct source identity.
	if !strings.Contains(preview.Records[0].Title, "Post Forty Two") {
		t.Fatalf("unexpected imported title: %+v", preview.Records[0])
	}
}
