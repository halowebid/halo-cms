package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestLinkedDocumentTitlesRespectFieldPermissions(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	authors := createAndActivateType(t, admin, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	articles := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one", InverseKey: "articles", InverseCardinality: "many"}},
	})
	const authorTitle = "Confidential author name"
	const articleTitle = "Confidential article title"
	create := func(pt models.PostType, values map[string]string, operation string) string {
		t.Helper()
		payload, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		var entry models.Entry
		admin.Post("/dashboard/content/"+pt.ID, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {operation}, "changesJson": {string(payload)}, "clearJson": {"[]"},
		}).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entry", func(value models.Entry) bool { entry = value; return value.ID != "" }).Etc()
		})
		return entry.ID
	}
	authorID := create(authors, map[string]string{authors.Fields[0].ID: authorTitle}, "create-author")
	articleID := create(articles, map[string]string{articles.Fields[0].ID: articleTitle, articles.Fields[1].ID: authorID}, "create-article")

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Reader"}, "email": {"reader@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	reader, err := model.Query[models.User]().WhereEq("email", "reader@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	role, err := models.CreateRole(client.Context(), models.Role{
		Key: "reader", Name: "Reader", ManageContent: true, ContentScope: "all",
		AllowedTypes: []string{"authors", "articles"}, DeniedFields: []string{"authors.name", "articles.title"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), reader.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	browser := client.NewBrowser()
	browser.Post("/auth/login", url.Values{"email": {reader.Email}, "password": {password}}).AssertRedirect("/dashboard")

	articlePath := "/dashboard/content/" + articles.ID + "/" + articleID + "/edit"
	authorPath := "/dashboard/content/" + authors.ID + "/" + authorID + "/edit"
	option := "relationOptions." + articles.Fields[1].ID + ".0"
	admin.Get(articlePath).AssertOK().AssertProp(option+".id", authorID).AssertProp(option+".title", authorTitle)
	admin.Get(authorPath).AssertOK().
		AssertProp("inverseRelations.0.options.0.id", articleID).
		AssertProp("inverseRelations.0.options.0.title", articleTitle).
		AssertProp("inverseReferences.0.documentId", articleID).
		AssertProp("inverseReferences.0.title", articleTitle)

	browser.Get(articlePath).AssertOK().AssertDontSee(authorTitle).
		AssertProp(option+".id", authorID).AssertProp(option+".title", "").
		AssertProp("entry.values."+articles.Fields[1].ID, authorID)
	browser.Get(authorPath).AssertOK().AssertDontSee(articleTitle).
		AssertProp("inverseRelations.0.options.0.id", articleID).
		AssertProp("inverseRelations.0.options.0.title", "").
		AssertProp("inverseRelations.0.selectedIds.0", articleID).
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("inverseReferences", 0).Etc() })
	scope, err := models.ResolveAccessScope(client.Context(), reader.ID, reader.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := entries.InverseReferences(client.Context(), scope, authorID)
	if err != nil || len(refs) != 1 || refs[0].DocumentID != articleID || refs[0].Title != "" {
		t.Fatalf("restricted inverse references: %+v, %v", refs, err)
	}
}
