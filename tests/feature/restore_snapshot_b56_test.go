package feature_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
)

func TestRestoreSnapshotBothLocalesB56(t *testing.T) {
	t.Setenv("INERTIA_SSR", "false")
	root := t.TempDir()
	live := openSetupDatabase(t, setupToken, filepath.Join(root, "live.sqlite"), laraveltest.FakeDisk())
	live.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertRedirect("/setup")
	admin, _ := installMigrationArticleType(t, live)
	user, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(live.Context())
	if err != nil {
		t.Fatal(err)
	}
	pt := createAndActivateType(t, admin, "Guide", "Guides", "guides", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
		{Key: "secret", Label: "Secret", Kind: "text"},
	})
	ids := map[string]string{}
	for _, field := range pt.Fields {
		ids[field.Key] = field.ID
	}
	ctx := live.Context()
	scope := models.FullAccess(user.ID)
	var documentID string
	revisions := map[string]string{}
	for _, item := range []struct{ locale, title, slug string }{{"en", "Hello", "hello"}, {"fr", "Bonjour", "bonjour"}} {
		values := map[string]string{ids["title"]: item.title, ids["slug"]: item.slug}
		kind := "update"
		if documentID == "" {
			kind = "create"
			values[ids["secret"]] = "private recovery value"
		}
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		documentID, err = entries.Write(ctx, scope, pt.ID, documentID, kind, entries.Input{SchemaRevision: pt.CandidateID, OperationID: "restore-b56-" + item.locale, Locale: item.locale, ChangesJSON: string(raw), ClearJSON: "[]"})
		if err != nil {
			t.Fatalf("write %s: %v", item.locale, err)
		}
		entry, err := entries.Get(ctx, scope, pt.ID, documentID, item.locale)
		if err != nil {
			t.Fatal(err)
		}
		revisions[item.locale] = entry.DraftID
		if err := entries.Publish(ctx, scope, pt.ID, documentID, entries.PublicationInput{Input: entries.Input{SchemaRevision: pt.CandidateID, ExpectedDraft: entry.DraftID, Locale: item.locale}}); err != nil {
			t.Fatalf("publish %s: %v", item.locale, err)
		}
	}
	if _, err := delivery.SavePolicy(ctx, delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"title", "slug"}, PrivateFields: []string{"secret"}, APIVersion: 1}); err != nil {
		t.Fatal(err)
	}
	asset, _, _ := stagedGardenImage(t, admin)
	stored, err := media.GetAsset(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	object, err := storage.Get(ctx, stored.StoragePath)
	if err != nil {
		t.Fatal(err)
	}
	objectSnapshot := filepath.Join(root, "object.snapshot")
	if err := os.WriteFile(objectSnapshot, object, 0600); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	published := map[string]entries.RenderedDocument{}
	for _, item := range []struct{ locale, slug string }{{"en", "hello"}, {"fr", "bonjour"}} {
		path := "/api/v2/guides?locale=" + item.locale
		response := live.NewBrowser().Get(path).AssertOK().AssertSee(item.slug).AssertDontSee("private recovery value")
		before[item.locale] = response.Body
		published[item.locale], err = entries.GetPublishedBySlug(ctx, "guides", item.slug, item.locale)
		if err != nil {
			t.Fatal(err)
		}
	}
	backup := filepath.Join(root, "backup.sqlite")
	if _, err := db.Exec(ctx, "VACUUM INTO ?", backup); err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	restoredPath := filepath.Join(root, "restored.sqlite")
	if err := os.WriteFile(restoredPath, image, 0600); err != nil {
		t.Fatal(err)
	}
	restored := openSetupDatabase(t, setupToken, restoredPath, laraveltest.FakeDisk())
	restoredCtx := restored.Context()
	if err := media.VerifyForPublication(restoredCtx, asset.ID, stored.SHA256); err == nil {
		t.Fatal("missing restored object passed checksum verification")
	}
	snapshotObject, err := os.ReadFile(objectSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.From(restoredCtx).Put(restoredCtx, stored.StoragePath, snapshotObject); err != nil {
		t.Fatal(err)
	}
	restoredObject, err := storage.Get(restoredCtx, stored.StoragePath)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(restoredObject) != sha256.Sum256(object) || fmt.Sprintf("%x", sha256.Sum256(restoredObject)) != stored.SHA256 {
		t.Fatal("restored object checksum differs")
	}
	if err := media.VerifyForPublication(restoredCtx, asset.ID, stored.SHA256); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Table("revision_projections").WhereEq("schema_id", pt.CandidateID).Delete(restoredCtx); err != nil {
		t.Fatal(err)
	}
	restored.AssertDatabaseMissing("revision_projections", db.Values{"schema_id": pt.CandidateID})
	restored.Command("projections:rebuild").AssertSuccessful().AssertOutputContains("Rebuilt delivery projections.")

	restored.AssertDatabaseHas("post_types", db.Values{"id": pt.ID, "active_id": pt.CandidateID})
	for _, item := range []struct{ locale, slug, title string }{{"en", "hello", "Hello"}, {"fr", "bonjour", "Bonjour"}} {
		restored.AssertDatabaseHas("document_variants", db.Values{"document_id": documentID, "locale": item.locale, "published_id": revisions[item.locale]})
		restored.AssertDatabaseHas("content_revisions", db.Values{"id": revisions[item.locale]})
		restored.AssertDatabaseHas("revision_projections", db.Values{"schema_id": pt.CandidateID, "revision_id": revisions[item.locale]})
		got, err := entries.GetPublishedBySlug(restoredCtx, "guides", item.slug, item.locale)
		if err != nil || !reflect.DeepEqual(got, published[item.locale]) {
			t.Fatalf("restored %s published revision differs: %v", item.locale, err)
		}
		guest := restored.NewBrowser()
		response := guest.Get("/api/v2/guides?locale=" + item.locale).AssertOK().AssertSee(item.title).AssertDontSee("private recovery value")
		if response.Body != before[item.locale] {
			t.Fatalf("restored %s public API response differs", item.locale)
		}
		guest.Get("/content/guides/" + item.slug + "?locale=" + item.locale).AssertOK().AssertSee(item.title)
	}
	guest := restored.NewBrowser()
	guest.Get("/dashboard/content/" + pt.ID).AssertRedirect("/auth/login")
	guest.Get("/dashboard/media/assets/" + asset.ID + "/file").AssertRedirect("/auth/login")
	restored.ActingAs(&user).Get("/dashboard/media/assets/" + asset.ID + "/file").AssertOK()
}
