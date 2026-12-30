package feature_test

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"
)

func TestCutoverIsolatedRecovery(t *testing.T) {
	t.Setenv("INERTIA_SSR", "false")
	root := t.TempDir()
	live := openSetupDatabase(t, setupToken, filepath.Join(root, "live.sqlite"), laraveltest.FakeDisk())
	live.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertRedirect("/setup")
	admin, pt := installMigrationArticleType(t, live)
	asset, _, source := stagedGardenImage(t, admin)
	const base = "/dashboard/migrations/wordpress"
	admin.Post(base, url.Values{"name": {"Garden"}, "sourceText": {source}}).AssertValid()
	sites, err := wpmigrations.ListSites(admin.Context())
	if err != nil || len(sites) != 1 {
		t.Fatalf("sites: %v", err)
	}
	path := base + "/" + sites[0].ID
	admin.Post(path+"/run", previewApproval(t, admin, path)).AssertValid().AssertRedirect(path)
	workspace := "/dashboard/content/" + pt.ID
	var draft models.Entry
	admin.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(e models.Entry) bool { draft = e; return e.DraftID != "" }).Etc()
	})
	admin.Post(workspace+"/"+draft.ID+"/publish", url.Values{"expectedPublished": {""}, "expectedDraft": {draft.DraftID}, "schemaRevision": {pt.CandidateID}}).AssertValid().AssertRedirect(workspace + "/" + draft.ID + "/edit")
	admin.PostJSON("/dashboard/forms/contact/revisions", map[string]string{"emailLabel": "Email", "messageLabel": "Question"}).AssertCreated()
	before, err := entries.GetPublishedBySlug(live.Context(), "articles", "garden", "")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := media.GetAsset(live.Context(), asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	object, err := storage.Get(live.Context(), stored.StoragePath)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(root, "backup.sqlite")
	if _, err := db.Exec(live.Context(), "VACUUM INTO ?", snapshot); err != nil {
		t.Fatal(err)
	}
	live.NewBrowser().PostJSON("/forms/contact/inquiries", map[string]string{"version": "1", "key": "1234567890abcdef1234567890abcdef", "email": "reader@example.com", "message": "After switch"}).AssertStatus(204)
	start := time.Now()
	image, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	restoredPath := filepath.Join(root, "restored.sqlite")
	if err := os.WriteFile(restoredPath, image, 0600); err != nil {
		t.Fatal(err)
	}
	restored := openSetupDatabase(t, setupToken, restoredPath, laraveltest.FakeDisk())
	ctx := restored.Context()
	if media.VerifyForPublication(ctx, asset.ID, stored.SHA256) == nil {
		t.Fatal("missing object passed recovery")
	}
	disk := storage.From(ctx)
	if err := disk.Put(ctx, stored.StoragePath, []byte("damaged")); err != nil {
		t.Fatal(err)
	}
	if media.VerifyForPublication(ctx, asset.ID, stored.SHA256) == nil {
		t.Fatal("corrupt object passed recovery")
	}
	if err := disk.Put(ctx, stored.StoragePath, object); err != nil {
		t.Fatal(err)
	}
	if err := media.VerifyForPublication(ctx, asset.ID, stored.SHA256); err != nil {
		t.Fatal(err)
	}
	restored.AssertDatabaseHas("post_types", db.Values{"id": pt.ID, "active_id": pt.CandidateID})
	restored.AssertDatabaseHas("document_variants", db.Values{"document_id": draft.ID, "published_id": draft.DraftID})
	after, err := entries.GetPublishedBySlug(ctx, "articles", "garden", "")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("public query changed: %v", err)
	}
	restored.Get("/content/articles/garden").AssertOK().AssertSee("Garden")
	restored.Get("/sitemap.xml").AssertOK().AssertSee("/content/articles/garden")
	restored.AssertDatabaseCount("contact_inquiries", 0)
	live.AssertDatabaseHas("contact_inquiries", db.Values{"message": "After switch"})
	t.Logf("isolated restore and verification: %s", time.Since(start))
}
