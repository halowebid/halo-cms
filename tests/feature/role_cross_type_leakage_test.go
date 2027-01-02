package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestContentActionsDoNotLeakAcrossRolesAndTypes(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	fields := []models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}}
	articles := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", fields)
	books := createAndActivateType(t, admin, "Book", "Books", "books", "collection", "", "", fields)

	entries := make(map[string]models.Entry)
	for _, pt := range []models.PostType{articles, books} {
		values, err := json.Marshal(map[string]string{pt.Fields[0].ID: pt.Label + " original"})
		if err != nil {
			t.Fatal(err)
		}
		path := "/dashboard/content/" + pt.ID
		admin.Post(path, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {"seed-" + pt.Key},
			"changesJson": {string(values)}, "clearJson": {"[]"},
		}).AssertValid()
		admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries.0", func(entry models.Entry) bool {
				entries[pt.Key] = entry
				return entry.ID != "" && entry.DraftID != ""
			}).Etc()
		})
	}

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{
		"name": {"Cross role staff"}, "email": {"cross-role@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "cross-role@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	roles := []models.Role{
		{Name: "Article publisher", Key: "article_publisher", ContentActions: map[string][]string{"articles": {"read", "update", "publish"}}},
		{Name: "Book reader", Key: "book_reader", ContentActions: map[string][]string{"books": {"read"}}},
	}
	for _, role := range roles {
		actions, err := json.Marshal(role.ContentActions)
		if err != nil {
			t.Fatal(err)
		}
		admin.Post("/dashboard/roles", url.Values{
			"name": {role.Name}, "key": {role.Key}, "contentScope": {"all"}, "contentActionsJson": {string(actions)},
		}).AssertRedirect("/dashboard/users")
	}
	storedRoles, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range roles {
		found := false
		for _, role := range storedRoles {
			if role.Key == wanted.Key {
				if _, err := models.AssignRole(ctx, user.ID, role.ID); err != nil {
					t.Fatal(err)
				}
				found = true
			}
		}
		if !found {
			t.Fatalf("role %q not found", wanted.Key)
		}
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")

	articlePath := "/dashboard/content/" + articles.ID
	bookPath := "/dashboard/content/" + books.ID
	article := entries["articles"]
	book := entries["books"]
	staff.Get(articlePath).AssertOK()
	staff.Get(bookPath).AssertOK()
	bookValues, err := json.Marshal(map[string]string{books.Fields[0].ID: "Book changed"})
	if err != nil {
		t.Fatal(err)
	}
	staff.Patch(bookPath+"/"+book.ID, url.Values{
		"schemaRevision": {books.CandidateID}, "expectedDraft": {book.DraftID},
		"operationId": {"book-update"}, "changesJson": {string(bookValues)}, "clearJson": {"[]"},
	}).AssertStatus(http.StatusForbidden)
	staff.Post(bookPath+"/"+book.ID+"/publish", url.Values{
		"schemaRevision": {books.CandidateID}, "expectedDraft": {book.DraftID}, "expectedPublished": {""},
	}).AssertStatus(http.StatusForbidden)
	admin.Get(bookPath+"/"+book.ID+"/edit").AssertOK().AssertProp("entry.values."+books.Fields[0].ID, "Book original").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(current models.Entry) bool {
			return current.DraftID == book.DraftID && current.PublishedID == book.PublishedID && current.Status == book.Status
		}).Etc()
	})

	articleValues, err := json.Marshal(map[string]string{articles.Fields[0].ID: "Article updated"})
	if err != nil {
		t.Fatal(err)
	}
	staff.Patch(articlePath+"/"+article.ID, url.Values{
		"schemaRevision": {articles.CandidateID}, "expectedDraft": {article.DraftID},
		"operationId": {"article-update"}, "changesJson": {string(articleValues)}, "clearJson": {"[]"},
	}).AssertRedirect(articlePath + "/" + article.ID + "/edit")
	admin.Get(articlePath+"/"+article.ID+"/edit").AssertOK().AssertProp("entry.values."+articles.Fields[0].ID, "Article updated").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(current models.Entry) bool { article = current; return current.DraftID != "" }).Etc()
	})
	staff.Post(articlePath+"/"+article.ID+"/publish", url.Values{
		"schemaRevision": {articles.CandidateID}, "expectedDraft": {article.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	admin.Get(articlePath + "/" + article.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(current models.Entry) bool {
			return current.PublishedID != "" && current.PublicationState == "published"
		}).Etc()
	})
}
