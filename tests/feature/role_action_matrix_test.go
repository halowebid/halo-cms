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

func TestRoleContentActionsAreScopedByType(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	fields := []models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}}
	articles := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", fields)
	books := createAndActivateType(t, admin, "Book", "Books", "books", "collection", "", "", fields)
	pages := createAndActivateType(t, admin, "Page", "Pages", "pages", "collection", "", "", fields)

	entries := make(map[string]models.Entry)
	for _, pt := range []models.PostType{articles, books, pages} {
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
		"name": {"Matrix staff"}, "email": {"matrix@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "matrix@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin.Post("/dashboard/roles", url.Values{
		"name": {"Content matrix"}, "key": {"content_matrix"}, "contentScope": {"all"},
		"contentActionsJson": {`{"articles":["read","update"],"books":["read"]}`},
	}).AssertRedirect("/dashboard/users")
	roles, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var roleID string
	for _, role := range roles {
		if role.Key == "content_matrix" {
			roleID = role.ID
		}
	}
	if roleID == "" {
		t.Fatal("content matrix role not found")
	}
	if _, err := models.AssignRole(ctx, user.ID, roleID); err != nil {
		t.Fatal(err)
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")

	articlePath := "/dashboard/content/" + articles.ID
	bookPath := "/dashboard/content/" + books.ID
	pagePath := "/dashboard/content/" + pages.ID
	staff.Get(articlePath).AssertOK()
	staff.Get(bookPath).AssertOK()
	staff.Get(pagePath).AssertStatus(http.StatusForbidden)
	staff.Get(pagePath + "/" + entries["pages"].ID + "/edit").AssertStatus(http.StatusForbidden)

	article := entries["articles"]
	articleValues, err := json.Marshal(map[string]string{articles.Fields[0].ID: "Article updated"})
	if err != nil {
		t.Fatal(err)
	}
	staff.Patch(articlePath+"/"+article.ID, url.Values{
		"schemaRevision": {articles.CandidateID}, "expectedDraft": {article.DraftID},
		"operationId": {"article-update"}, "changesJson": {string(articleValues)}, "clearJson": {"[]"},
	}).AssertRedirect(articlePath + "/" + article.ID + "/edit")
	admin.Get(articlePath+"/"+article.ID+"/edit").AssertOK().AssertProp("entry.values."+articles.Fields[0].ID, "Article updated").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool { article = entry; return entry.DraftID != "" }).Etc()
	})

	book := entries["books"]
	bookValues, err := json.Marshal(map[string]string{books.Fields[0].ID: "Book changed"})
	if err != nil {
		t.Fatal(err)
	}
	staff.Patch(bookPath+"/"+book.ID, url.Values{
		"schemaRevision": {books.CandidateID}, "expectedDraft": {book.DraftID},
		"operationId": {"book-update"}, "changesJson": {string(bookValues)}, "clearJson": {"[]"},
	}).AssertStatus(http.StatusForbidden)
	for _, pt := range []models.PostType{articles, books} {
		path := "/dashboard/content/" + pt.ID
		entry := entries[pt.Key]
		if pt.Key == "articles" {
			entry = article
		}
		values, err := json.Marshal(map[string]string{pt.Fields[0].ID: "Forbidden creation"})
		if err != nil {
			t.Fatal(err)
		}
		staff.Post(path, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {"create-" + pt.Key},
			"changesJson": {string(values)}, "clearJson": {"[]"},
		}).AssertStatus(http.StatusForbidden)
		staff.Post(path+"/"+entry.ID+"/publish", url.Values{
			"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""},
		}).AssertStatus(http.StatusForbidden)
		staff.Post(path+"/"+entry.ID+"/trash", url.Values{
			"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID},
			"operationId": {"trash-" + pt.Key}, "changesJson": {"{}"}, "clearJson": {"[]"},
		}).AssertStatus(http.StatusForbidden)
		admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("entries", 1).Etc()
		})
		admin.Get(path + "/" + entry.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entry", func(current models.Entry) bool {
				return current.Status == entry.Status && current.PublishedID == entry.PublishedID && current.DraftID == entry.DraftID
			}).Etc()
		})
	}
	admin.Get(bookPath+"/"+book.ID+"/edit").AssertOK().AssertProp("entry.values."+books.Fields[0].ID, "Book original")
}
