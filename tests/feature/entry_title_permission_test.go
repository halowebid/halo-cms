package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestDeniedTitleFieldDoesNotLeakThroughEntries(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "body", Label: "Body", Kind: "text"},
	})
	const secretTitle = "Confidential unique title"
	values, err := json.Marshal(map[string]string{pt.Fields[0].ID: secretTitle, pt.Fields[1].ID: "Visible body"})
	if err != nil {
		t.Fatal(err)
	}
	workspace := "/dashboard/content/" + pt.ID
	var entry models.Entry
	admin.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"create-article"}, "changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { entry = value; return value.ID != "" && value.Title == secretTitle }).Etc()
	})

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Reader"}, "email": {"reader@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	reader, err := model.Query[models.User]().WhereEq("email", "reader@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	admin.Post("/dashboard/roles", url.Values{
		"name": {"Reader"}, "key": {"reader"}, "manageContent": {"true"}, "contentScope": {"all"},
		"allowedTypesJson": {`["articles"]`}, "deniedFieldsJson": {`["articles.title"]`},
	}).AssertRedirect("/dashboard/users")
	roles, err := models.ListRoles(client.Context())
	if err != nil || len(roles) != 1 {
		t.Fatalf("load role: %v, roles: %+v", err, roles)
	}
	admin.Post("/dashboard/roles/assignments", url.Values{"subject": {reader.ID}, "roleId": {roles[0].ID}}).AssertRedirect("/dashboard/users")
	browser := client.NewBrowser()
	browser.Post("/auth/login", url.Values{"email": {"reader@example.com"}, "password": {password}}).AssertRedirect("/dashboard")

	admin.Get(workspace + "?search=" + url.QueryEscape(secretTitle)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("entries", 1).Where("entries.0.id", func(id string) bool { return id == entry.ID }).Etc()
	})
	browser.Get(workspace).AssertOK().AssertDontSee(secretTitle).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("entries", 1).Where("entries.0.id", func(id string) bool { return id == entry.ID }).Etc()
	})
	browser.Get(workspace+"/"+entry.ID+"/edit").AssertOK().AssertDontSee(secretTitle).
		AssertPropMissing("entry.values."+pt.Fields[0].ID).
		AssertProp("entry.values."+pt.Fields[1].ID, "Visible body")
	browser.Get(workspace + "?search=" + url.QueryEscape(secretTitle)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("entries", 0).Etc()
	})
}
