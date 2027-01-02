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

func TestReadOnlyBlocksRejectWritesE22(t *testing.T) {
	client, admin, adminUser := setupDeliveryEnv(t)
	pt := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "body", Label: "Body", Kind: "richtext", Localized: true},
		{Key: "secret", Label: "Secret", Kind: "text"},
	})
	titleID, bodyID, secretID := pt.Fields[0].ID, pt.Fields[1].ID, pt.Fields[2].ID
	body := entries.LexicalDocument{Root: entries.LexicalNode{Type: "root", Children: []entries.LexicalNode{
		{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Readable blocks"}}},
	}}}
	values, err := json.Marshal(map[string]interface{}{titleID: "Original", bodyID: body, secretID: "Hidden secret"})
	if err != nil {
		t.Fatal(err)
	}
	workspace := "/dashboard/content/" + pt.ID
	var entry models.Entry
	admin.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"e22-create"}, "changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { entry = value; return value.ID != "" && value.DraftID != "" }).Etc()
	})

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Reader"}, "email": {"reader@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	reader, err := model.Query[models.User]().WhereEq("email", "reader@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	admin.Post("/dashboard/roles", url.Values{
		"name": {"Reader"}, "key": {"reader"}, "manageContent": {"true"}, "contentScope": {"all"},
		"allowedTypesJson": {`["articles"]`}, "deniedFieldsJson": {`["articles.secret"]`},
		"localeFieldGrantsJson": {`[{"typeKey":"articles","locale":"en","fields":["title"]}]`},
	}).AssertRedirect("/dashboard/users")
	roles, err := models.ListRoles(client.Context())
	if err != nil || len(roles) != 1 {
		t.Fatalf("load role: %v, roles: %+v", err, roles)
	}
	admin.Post("/dashboard/roles/assignments", url.Values{"subject": {reader.ID}, "roleId": {roles[0].ID}}).AssertRedirect("/dashboard/users")
	browser := client.NewBrowser()
	browser.Post("/auth/login", url.Values{"email": {"reader@example.com"}, "password": {password}}).AssertRedirect("/dashboard")

	browser.Get(workspace+"/create").AssertOK().AssertProp("readOnlyFieldIds.0", bodyID).AssertPropMissing("readOnlyFieldIds.1")
	browser.Get(workspace+"/"+entry.ID+"/edit").AssertOK().AssertProp("readOnlyFieldIds.0", bodyID).AssertPropMissing("readOnlyFieldIds.1").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.values."+bodyID, func(value entries.LexicalDocument) bool {
			return len(value.Root.Children) == 1 && len(value.Root.Children[0].Children) == 1 && value.Root.Children[0].Children[0].Text == "Readable blocks"
		}).Etc()
	}).AssertPropMissing("entry.values." + secretID)

	changed, err := json.Marshal(map[string]interface{}{titleID: "Forged title", bodyID: entries.LexicalDocument{Root: entries.LexicalNode{Type: "root"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []struct{ operation, changes, clear string }{
		{"e22-write", string(changed), "[]"},
		{"e22-clear", `{}`, `["` + bodyID + `"]`},
	} {
		browser.Patch(workspace+"/"+entry.ID, url.Values{
			"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "operationId": {attempt.operation}, "changesJson": {attempt.changes}, "clearJson": {attempt.clear},
		}).AssertStatus(403)
	}
	after, err := entries.Get(client.Context(), models.FullAccess("staff:"+adminUser.ID), pt.ID, entry.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if after.DraftID != entry.DraftID || after.Title != "Original" || string(after.Values[bodyID]) != string(entry.Values[bodyID]) || string(after.Values[secretID]) != string(entry.Values[secretID]) {
		t.Fatalf("rejected writes changed entry: before=%+v after=%+v", entry, after)
	}
}
