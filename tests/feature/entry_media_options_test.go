package feature_test

import (
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestEntryMediaOptionsRespectOwnerScope(t *testing.T) {
	client, admin, administrator := setupDeliveryEnv(t)
	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Writer"}, "email": {"writer@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	writer, err := model.Query[models.User]().WhereEq("email", "writer@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	role, err := models.CreateRole(client.Context(), models.Role{Key: "own-writer", Name: "Own Writer", ManageContent: true, ContentScope: "own"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), writer.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	author := client.NewBrowser()
	author.Post("/auth/login", url.Values{"email": {writer.Email}, "password": {password}}).AssertRedirect("/dashboard")

	for _, asset := range []struct{ id, creator string }{{"own-asset", writer.ID}, {"other-asset", administrator.ID}} {
		err := db.Table("media_assets").Insert(client.Context(), db.Values{
			"id": asset.id, "name": asset.id, "filename": asset.id + ".png", "storage_path": asset.id,
			"mime_type": "image/png", "size_bytes": 1, "sha256": asset.id, "alt_text": "", "caption": "",
			"creator": "staff:" + asset.creator, "created_at": time.Now(), "updated_at": time.Now(),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	fields := []models.Field{{Key: "body", Label: "Body", Kind: "markdown"}}
	collection := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", fields)
	singleton := createAndActivateType(t, admin, "Page", "Pages", "page", "singleton", "", "", fields)
	collectionPath := "/dashboard/content/" + collection.ID
	singletonPath := "/dashboard/content/" + singleton.ID
	check := func(browser *webtest.Response, includeOther bool) {
		t.Helper()
		browser.AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("mediaAssets", func(assets []models.MediaAsset) bool {
				found := map[string]bool{}
				for _, asset := range assets {
					found[asset.ID] = true
				}
				return found["own-asset"] && found["other-asset"] == includeOther && len(assets) == 1+boolInt(includeOther)
			}).Etc()
		})
	}
	check(author.Get(collectionPath+"/create"), false)
	check(admin.Get(collectionPath+"/create"), true)
	check(author.Get(singletonPath), false)
	author.Post(collectionPath, url.Values{"schemaRevision": {collection.CandidateID}, "operationId": {"create-article"}, "changesJson": {"{}"}, "clearJson": {"[]"}}).AssertValid()
	var entry models.Entry
	author.Get(collectionPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(items []models.Entry) bool {
			if len(items) != 1 {
				return false
			}
			entry = items[0]
			return true
		}).Etc()
	})
	check(author.Get(collectionPath+"/"+entry.ID+"/edit"), false)
	author.Post(singletonPath, url.Values{"schemaRevision": {singleton.CandidateID}, "operationId": {"create-page"}, "changesJson": {"{}"}, "clearJson": {"[]"}}).AssertValid()
	check(author.Get(singletonPath), false)
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
