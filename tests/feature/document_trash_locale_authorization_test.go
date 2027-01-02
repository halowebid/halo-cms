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

func TestDocumentTrashRequiresPermissionForEveryLocale(t *testing.T) {
	for _, tc := range []struct {
		name          string
		french        bool
		publishFrench bool
		status        int
	}{
		{name: "English only", status: http.StatusSeeOther},
		{name: "French draft", french: true, status: http.StatusForbidden},
		{name: "French published", french: true, publishFrench: true, status: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, admin, _ := setupDeliveryEnv(t)
			ctx := client.Context()
			article := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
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
				props.Where("entries.0", func(entry models.Entry) bool { english = entry; return entry.ID != "" && entry.DraftID != "" }).Etc()
			})
			base := path + "/" + english.ID
			var french models.Entry
			if tc.french {
				admin.Patch(base, url.Values{"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "expectedDraft": {""}, "operationId": {"create-french"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
				admin.Get(base + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
					props.Where("entry", func(entry models.Entry) bool { french = entry; return entry.DraftID != "" }).Etc()
				})
				if tc.publishFrench {
					admin.Post(base+"/publish", url.Values{"schemaRevision": {article.CandidateID}, "locale": {"en"}, "expectedDraft": {english.DraftID}, "expectedPublished": {""}}).AssertValid()
					english.PublishedID = english.DraftID
					admin.Post(base+"/publish", url.Values{"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "expectedDraft": {french.DraftID}, "expectedPublished": {""}}).AssertValid()
					french.PublishedID = french.DraftID
				}
			}
			const password = "sufficiently long password"
			admin.Post("/dashboard/users", url.Values{"name": {"English editor"}, "email": {"english-editor@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
			user, err := model.Query[models.User]().WhereEq("email", "english-editor@example.com").First(ctx)
			if err != nil {
				t.Fatal(err)
			}
			admin.Post("/dashboard/roles", url.Values{"name": {"English editor"}, "key": {"english_editor"}, "contentScope": {"all"}, "contentActionsJson": {`{"articles":["read","delete","publish"]}`}, "localeRestricted": {"true"}, "allowedLocalesJson": {`["en"]`}}).AssertRedirect("/dashboard/users")
			roles, err := models.ListRoles(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var roleID string
			for _, role := range roles {
				if role.Key == "english_editor" {
					roleID = role.ID
				}
			}
			if roleID == "" {
				t.Fatal("English editor role not found")
			}
			if _, err := models.AssignRole(ctx, user.ID, roleID); err != nil {
				t.Fatal(err)
			}
			staff := client.NewBrowser()
			staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
			response := staff.Post(base+"/trash", url.Values{"schemaRevision": {article.CandidateID}, "locale": {"en"}, "expectedDraft": {english.DraftID}, "operationId": {"trash-document"}})
			if tc.status == http.StatusSeeOther {
				response.AssertRedirect(path)
			} else {
				response.AssertStatus(tc.status)
			}
			if tc.french {
				admin.Get(base + "/edit?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
					props.Where("entry", func(entry models.Entry) bool {
						return entry.Status == english.Status && entry.DraftID == english.DraftID && entry.PublishedID == english.PublishedID
					}).Etc()
				})
				admin.Get(base + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
					props.Where("entry", func(entry models.Entry) bool {
						return entry.Status == french.Status && entry.DraftID == french.DraftID && entry.PublishedID == french.PublishedID
					}).Etc()
				})
			} else {
				admin.Get(base+"/edit?locale=en").AssertOK().AssertProp("entry.status", "in_trash")
			}
		})
	}
}
