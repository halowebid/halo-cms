package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestLinkingRelatedEntryRequiresReadPermissionOnTargetType(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	authors := createAndActivateType(t, admin, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	articles := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors"}},
	})

	createEntry := func(pt models.PostType, title string) models.Entry {
		t.Helper()
		values, err := json.Marshal(map[string]string{pt.Fields[0].ID: title})
		if err != nil {
			t.Fatal(err)
		}
		path := "/dashboard/content/" + pt.ID
		admin.Post(path, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {"create-" + pt.Key},
			"changesJson": {string(values)}, "clearJson": {"[]"},
		}).AssertValid()
		var entry models.Entry
		admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries.0", func(value models.Entry) bool {
				entry = value
				return entry.ID != "" && entry.DraftID != ""
			}).Etc()
		})
		return entry
	}
	author := createEntry(authors, "Hidden author")
	article := createEntry(articles, "Article")

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{
		"name": {"Article editor"}, "email": {"relation-editor@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "relation-editor@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	writer, err := models.CreateRole(ctx, models.Role{
		Key: "relation_writer", Name: "Relation writer", ContentScope: "all",
		ContentActions: map[string][]string{"articles": {"read", "update"}, "authors": {"create"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, user.ID, writer.ID); err != nil {
		t.Fatal(err)
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")

	values, err := json.Marshal(map[string]string{articles.Fields[1].ID: author.ID})
	if err != nil {
		t.Fatal(err)
	}
	path := "/dashboard/content/" + articles.ID + "/" + article.ID
	update := url.Values{
		"schemaRevision": {articles.CandidateID}, "expectedDraft": {article.DraftID},
		"operationId": {"link-denied"}, "changesJson": {string(values)}, "clearJson": {"[]"},
	}
	staff.Patch(path, update).AssertInvalid("author")
	admin.Get(path + "/edit").AssertOK().AssertPropMissing("entry.values." + articles.Fields[1].ID).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(current models.Entry) bool { return current.DraftID == article.DraftID }).Etc()
	})

	reader, err := models.CreateRole(ctx, models.Role{
		Key: "relation_reader", Name: "Relation reader", ContentScope: "all",
		ContentActions: map[string][]string{"authors": {"read"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, user.ID, reader.ID); err != nil {
		t.Fatal(err)
	}
	update.Set("operationId", "link-allowed")
	staff.Patch(path, update).AssertValid()
	admin.Get(path+"/edit").AssertOK().AssertProp("entry.values."+articles.Fields[1].ID, author.ID)
}
