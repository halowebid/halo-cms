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

func TestEditorCannotPermanentlyDeleteTrashedEntry(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	values, err := json.Marshal(map[string]string{pt.Fields[0].ID: "Keep this article"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/dashboard/content/" + pt.ID
	admin.Post(path, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"create-article"},
		"changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()
	var entry models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool {
			entry = value
			return entry.ID != "" && entry.DraftID != ""
		}).Etc()
	})
	if entry.ID == "" || entry.DraftID == "" {
		t.Fatal("created entry not found")
	}
	admin.Post(path+"/"+entry.ID+"/trash", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "operationId": {"trash-article"},
	}).AssertValid()

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Editor"}, "email": {"editor@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	editor, err := model.Query[models.User]().WhereEq("email", "editor@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	role, err := models.CreateRole(client.Context(), models.Role{
		Key: "content-editor", Name: "Content Editor", ManageContent: true, PublishContent: true,
		ContentScope: "all", AllowedTypes: []string{"articles"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), editor.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	browser := client.NewBrowser()
	browser.Post("/auth/login", url.Values{"email": {editor.Email}, "password": {password}}).AssertRedirect("/dashboard")
	browser.Delete(path + "/" + entry.ID + "/permanent?confirmId=" + entry.ID).AssertStatus(http.StatusForbidden)
	admin.Get(path + "/" + entry.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return value.ID == entry.ID && value.DraftID == entry.DraftID && value.Status == "in_trash"
		}).Etc()
	})
}
