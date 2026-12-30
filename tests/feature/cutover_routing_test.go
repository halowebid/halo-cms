package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestCutoverDisposableRoutingRehearsal(t *testing.T) {
	t.Setenv("INERTIA_SSR", "false")
	root := t.TempDir()
	old := openSetupDatabase(t, setupToken, filepath.Join(root, "old.sqlite"))
	newOrigin := openSetupDatabase(t, setupToken, filepath.Join(root, "new.sqlite"))

	prepare := func(client *laraveltest.Client, title string) {
		t.Helper()
		client.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertRedirect("/setup")
		client.Post("/setup", url.Values{
			"setup_token": {setupToken}, "mode": {"on"}, "name": {"Admin"}, "email": {"admin@example.com"},
			"password": {"sufficiently long password"}, "password_confirmation": {"sufficiently long password"},
			"site_name": {title}, "site_language": {"en"}, "site_timezone": {"UTC"},
		}).AssertRedirect("/setup/complete")
		admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		auth := client.ActingAs(&admin)
		fields, err := json.Marshal([]models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}, {Key: "slug", Label: "Slug", Kind: "slug", Required: true}})
		if err != nil {
			t.Fatal(err)
		}
		auth.Post(postTypesPath, url.Values{"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fields)}}).AssertValid()
		var pt models.PostType
		auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
		})
		auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
		ids := map[string]string{}
		for _, field := range pt.Fields {
			ids[field.Key] = field.ID
		}
		values, err := json.Marshal(map[string]string{ids["title"]: title, ids["slug"]: "rehearsal"})
		if err != nil {
			t.Fatal(err)
		}
		workspace := "/dashboard/content/" + pt.ID
		auth.Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"cutover-rehearsal"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
		var entry models.Entry
		auth.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries.0", func(value models.Entry) bool { entry = value; return value.DraftID != "" }).Etc()
		})
		auth.Post(workspace+"/"+entry.ID+"/publish", url.Values{"expectedPublished": {""}, "expectedDraft": {entry.DraftID}, "schemaRevision": {pt.CandidateID}}).AssertValid()
		auth.PostJSON("/dashboard/forms/contact/revisions", map[string]string{"emailLabel": "Email", "messageLabel": "Question"}).AssertCreated()
		auth.Post("/dashboard/redirects", url.Values{"sourcePath": {"/old-story"}, "targetUrl": {"/content/articles/rehearsal"}, "statusCode": {"301"}}).AssertRedirect("/dashboard/redirects")
	}
	prepare(old, "Prior origin")
	prepare(newOrigin, "New origin")

	selected := old
	paused := false
	submit := func(body map[string]string) bool {
		t.Helper()
		if paused {
			return false
		}
		selected.NewBrowser().PostJSON("/forms/contact/inquiries", body).AssertNoContent().AssertHeader("Cache-Control", "no-store")
		return true
	}
	verify := func(title string) {
		t.Helper()
		visitor := selected.NewBrowser()
		visitor.Get("/content/articles/rehearsal").AssertOK().AssertProp("document.title", title)
		visitor.Get("/sitemap.xml").AssertOK().AssertSee("/content/articles/rehearsal")
		visitor.WithoutRedirects().Get("/old-story").AssertStatus(http.StatusMovedPermanently).AssertHeader("Location", "/content/articles/rehearsal")
		visitor.Get("/content/articles/missing").AssertNotFound()
		visitor.Get("/dashboard").AssertRedirect("/auth/login")
		visitor.Post("/auth/login", url.Values{"email": {"admin@example.com"}, "password": {"sufficiently long password"}}).AssertRedirect("/dashboard")
		visitor.Get("/dashboard").AssertOK()
	}
	before := map[string]string{"version": "1", "key": "11111111111111111111111111111111", "email": "before@example.com", "message": "Before switch"}
	after := map[string]string{"version": "1", "key": "22222222222222222222222222222222", "email": "after@example.com", "message": "After switch"}
	blocked := map[string]string{"version": "1", "key": "33333333333333333333333333333333", "email": "paused@example.com", "message": "During pause"}
	verify("Prior origin")
	if !submit(before) {
		t.Fatal("prior write blocked")
	}
	selected = newOrigin
	verify("New origin")
	if !submit(after) || !submit(after) {
		t.Fatal("new write blocked")
	}
	old.AssertDatabaseCount("contact_inquiries", 1)
	newOrigin.AssertDatabaseCount("contact_inquiries", 1)
	paused = true
	if submit(blocked) {
		t.Fatal("paused write accepted")
	}
	selected = old
	verify("Prior origin")
	if submit(blocked) {
		t.Fatal("write accepted before reconciliation")
	}
	old.AssertDatabaseCount("contact_inquiries", 1)
	newOrigin.AssertDatabaseHas("contact_inquiries", db.Values{"message": "After switch", "email": "after@example.com"})
	// Replay the known fixture through the old origin while public writes stay paused.
	for range 2 {
		old.NewBrowser().PostJSON("/forms/contact/inquiries", after).AssertNoContent()
	}
	old.AssertDatabaseCount("contact_inquiries", 2)
	old.AssertDatabaseHas("contact_inquiries", db.Values{"message": "Before switch", "email": "before@example.com"})
	old.AssertDatabaseHas("contact_inquiries", db.Values{"message": "After switch", "email": "after@example.com"})
	newOrigin.AssertDatabaseCount("contact_inquiries", 1)
	paused = false
	if !submit(blocked) {
		t.Fatal("writes did not reopen")
	}
	old.AssertDatabaseCount("contact_inquiries", 3)
	newOrigin.AssertDatabaseCount("contact_inquiries", 1)
}
