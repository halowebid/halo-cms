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

func TestRevisionAccessRespectsCreatorLocaleAndFieldGrants(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	article := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "notes", Label: "Notes", Kind: "text", Localized: true},
	})
	title, notes := article.Fields[0].ID, article.Fields[1].ID
	encode := func(titleValue, notesValue string) string {
		value, err := json.Marshal(map[string]string{title: titleValue, notes: notesValue})
		if err != nil {
			t.Fatal(err)
		}
		return string(value)
	}
	path := "/dashboard/content/" + article.ID
	admin.Post(path, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"en"}, "operationId": {"revision-create"},
		"changesJson": {encode("First", "First secret")}, "clearJson": {"[]"},
	}).AssertValid()
	var original models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(entry models.Entry) bool { original = entry; return entry.DraftID != "" }).Etc()
	})
	base := path + "/" + original.ID
	admin.Patch(base, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"en"}, "expectedDraft": {original.DraftID},
		"operationId": {"revision-update"}, "changesJson": {encode("Second", "Second secret")}, "clearJson": {"[]"},
	}).AssertValid()
	var current models.Entry
	admin.Get(base + "/edit?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool { current = entry; return entry.DraftID != original.DraftID }).Etc()
	})
	admin.Patch(base, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "operationId": {"revision-french"},
		"changesJson": {encode("Bonjour", "Secret français")}, "clearJson": {"[]"},
	}).AssertValid()
	var french models.Entry
	admin.Get(base + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool { french = entry; return entry.DraftID != "" }).Etc()
	})

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Revision editor"}, "email": {"revision-editor@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "revision-editor@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []models.Role{
		{Name: "All English titles", Key: "all_english_titles", ContentScope: "all", ContentActions: map[string][]string{"articles": {"read", "update"}}, LocaleFieldGrants: []models.LocaleFieldGrant{{TypeKey: "articles", Locale: "en", Fields: []string{"title"}}}},
		{Name: "Own translations", Key: "own_translations", ContentScope: "own", ContentActions: map[string][]string{"articles": {"read", "update"}}, LocaleFieldGrants: []models.LocaleFieldGrant{{TypeKey: "articles", Locale: "en", Fields: []string{"title", "notes"}}, {TypeKey: "articles", Locale: "fr", Fields: []string{"title", "notes"}}}},
	} {
		created, err := models.CreateRole(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := models.AssignRole(ctx, user.ID, created.ID); err != nil {
			t.Fatal(err)
		}
	}
	editor := client.NewBrowser()
	editor.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	editor.Get(base + "/edit?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("revisions", func(revisions []models.EntryRevision) bool {
			if len(revisions) != 2 {
				return false
			}
			for _, revision := range revisions {
				if _, leaked := revision.Values[notes]; leaked {
					return false
				}
				if _, visible := revision.Values[title]; !visible {
					return false
				}
			}
			return true
		}).Etc()
	})
	editor.Get(base + "/edit?locale=fr").AssertStatus(http.StatusForbidden)
	editor.Post(base+"/revisions/"+french.DraftID+"/restore", url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "expectedDraft": {french.DraftID}, "operationId": {"revision-denied"},
	}).AssertStatus(http.StatusForbidden)
	admin.Get(base+"/edit?locale=fr").AssertOK().AssertProp("entry.values."+notes, "Secret français")

	editor.Post(base+"/revisions/"+original.DraftID+"/restore", url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"en"}, "expectedDraft": {current.DraftID}, "operationId": {"revision-restore"},
	}).AssertValid()
	admin.Get(base+"/edit?locale=en").AssertOK().AssertProp("entry.values."+title, "First").AssertProp("entry.values."+notes, "Second secret")
}
