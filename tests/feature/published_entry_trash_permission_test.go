package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestTrashingPublishedEntryRequiresDeleteAndPublishPermissions(t *testing.T) {
	client, admin, actor := setupDeliveryEnv(t)
	ctx := client.Context()
	article := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	values, err := json.Marshal(map[string]string{article.Fields[0].ID: "Published article"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/dashboard/content/" + article.ID
	admin.Post(path, url.Values{
		"schemaRevision": {article.CandidateID}, "operationId": {"create-published-article"},
		"changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()
	var entry models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool {
			entry = value
			return value.ID != "" && value.DraftID != ""
		}).Etc()
	})
	base := path + "/" + entry.ID
	admin.Post(base+"/publish", url.Values{
		"schemaRevision": {article.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	scope := models.FullAccess(actor.Email)
	published, err := entries.Get(ctx, scope, article.ID, entry.ID, "")
	if err != nil || published.PublishedID == "" {
		t.Fatalf("expected published entry: %+v, %v", published, err)
	}

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{
		"name": {"Trash staff"}, "email": {"trash-staff@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "trash-staff@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []struct{ name, key, actions string }{
		{"Article deleter", "article_deleter", `["delete"]`},
		{"Article publisher", "article_publisher", `["publish"]`},
	} {
		admin.Post("/dashboard/roles", url.Values{
			"name": {role.name}, "key": {role.key}, "contentScope": {"all"},
			"contentActionsJson": {`{"articles":` + role.actions + `}`},
		}).AssertRedirect("/dashboard/users")
	}
	roles, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var deleteRole, publishRole string
	for _, role := range roles {
		switch role.Key {
		case "article_deleter":
			deleteRole = role.ID
		case "article_publisher":
			publishRole = role.ID
		}
	}
	if deleteRole == "" || publishRole == "" {
		t.Fatal("expected delete and publish roles")
	}
	if _, err := models.AssignRole(ctx, user.ID, deleteRole); err != nil {
		t.Fatal(err)
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	trash := url.Values{
		"schemaRevision": {article.CandidateID}, "expectedDraft": {published.DraftID}, "operationId": {"trash-published-article"},
	}
	staff.Post(base+"/trash", trash).AssertStatus(http.StatusForbidden)
	unchanged, err := entries.Get(ctx, scope, article.ID, entry.ID, "")
	if err != nil || unchanged.Status != published.Status || unchanged.PublishedID != published.PublishedID || unchanged.DraftID != published.DraftID {
		t.Fatalf("denied trash changed entry: %+v, %v", unchanged, err)
	}

	if _, err := models.AssignRole(ctx, user.ID, publishRole); err != nil {
		t.Fatal(err)
	}
	staff.Post(base+"/trash", trash).AssertRedirect(path)
	trashed, err := entries.Get(ctx, scope, article.ID, entry.ID, "")
	if err != nil || trashed.Status != "in_trash" || trashed.PublishedID != "" {
		t.Fatalf("expected trashed and unpublished entry: %+v, %v", trashed, err)
	}
}
