package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestEntryEditOnlyShowsLocalesAllowedByActiveRole(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	article := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr","de"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	values, err := json.Marshal(map[string]string{article.Fields[0].ID: "Title"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/dashboard/content/" + article.ID
	admin.Post(path, url.Values{"schemaRevision": {article.CandidateID}, "locale": {"en"}, "operationId": {"create-english"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	var english models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(entry models.Entry) bool { english = entry; return entry.ID != "" }).Etc()
	})
	base := path + "/" + english.ID
	for _, locale := range []string{"fr", "de"} {
		admin.Patch(base, url.Values{"schemaRevision": {article.CandidateID}, "locale": {locale}, "expectedDraft": {""}, "operationId": {"create-" + locale}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	}
	var german models.Entry
	admin.Get(base + "/edit?locale=de").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool { german = entry; return entry.DraftID != "" }).Etc()
	})

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"French editor"}, "email": {"french-editor@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "french-editor@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin.Post("/dashboard/roles", url.Values{"name": {"French editor"}, "key": {"french_editor"}, "contentScope": {"all"}, "contentActionsJson": {`{"articles":["read"]}`}, "localeRestricted": {"true"}, "allowedLocalesJson": {`["fr"]`}}).AssertRedirect("/dashboard/users")
	roles, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var roleID string
	for _, role := range roles {
		if role.Key == "french_editor" {
			roleID = role.ID
		}
	}
	if roleID == "" {
		t.Fatal("French editor role not found")
	}
	if _, err := models.AssignRole(ctx, user.ID, roleID); err != nil {
		t.Fatal(err)
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	edit := base + "/edit?locale=fr"
	t.Run("active translation", func(t *testing.T) {
		staff.Get(edit).AssertOK().AssertProp("entry.availableLocales", []string{"fr"}).AssertPropMissing("entry.trashedLocales")
	})

	admin.Post(base+"/trash-translation", url.Values{"locale": {"de"}, "schemaRevision": {article.CandidateID}, "expectedDraft": {german.DraftID}, "expectedPublished": {""}}).AssertValid()
	admin.Get(base+"/edit?locale=en").AssertOK().AssertProp("entry.trashedLocales", []string{"de"})
	t.Run("trashed translation", func(t *testing.T) {
		staff.Get(edit).AssertOK().AssertProp("entry.availableLocales", []string{"fr"}).AssertPropMissing("entry.trashedLocales")
	})
}
