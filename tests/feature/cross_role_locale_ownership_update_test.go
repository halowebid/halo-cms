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

func TestUpdatePermissionDoesNotCombineLocaleAndOwnershipAcrossRoles(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	article := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	values, err := json.Marshal(map[string]string{article.Fields[0].ID: "Original title"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/dashboard/content/" + article.ID
	admin.Post(path, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"en"}, "operationId": {"create-english"},
		"changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()
	var english models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(entry models.Entry) bool {
			english = entry
			return entry.ID != "" && entry.DraftID != ""
		}).Etc()
	})
	base := path + "/" + english.ID
	admin.Patch(base, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "expectedDraft": {""},
		"operationId": {"create-french"}, "changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()
	var french models.Entry
	admin.Get(base + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool {
			french = entry
			return entry.DraftID != ""
		}).Etc()
	})

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{
		"name": {"Scoped editor"}, "email": {"scoped-editor@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "scoped-editor@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []models.Role{
		{Name: "All English editors", Key: "all_english_editors", ContentScope: "all", ContentActions: map[string][]string{"articles": {"read", "update"}}, LocaleRestricted: true, AllowedLocales: []string{"en"}},
		{Name: "Own French editors", Key: "own_french_editors", ContentScope: "own", ContentActions: map[string][]string{"articles": {"read", "update"}}, LocaleRestricted: true, AllowedLocales: []string{"fr"}},
	} {
		created, err := models.CreateRole(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := models.AssignRole(ctx, user.ID, created.ID); err != nil {
			t.Fatal(err)
		}
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	changed, err := json.Marshal(map[string]string{article.Fields[0].ID: "Unauthorized change"})
	if err != nil {
		t.Fatal(err)
	}
	staff.Patch(base, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "expectedDraft": {french.DraftID},
		"operationId": {"unauthorized-french-update"}, "changesJson": {string(changed)}, "clearJson": {"[]"},
	}).AssertStatus(http.StatusNotFound)
	admin.Get(base+"/edit?locale=fr").AssertOK().AssertProp("entry.values."+article.Fields[0].ID, "Original title").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool {
			return entry.DraftID == french.DraftID && entry.PublishedID == french.PublishedID && entry.Status == french.Status
		}).Etc()
	})
}
