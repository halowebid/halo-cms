package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func encodeU11[T interface{ ~map[string]string | ~[]string }](t *testing.T, value T) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestU11SingleRoleLocaleFieldGrants(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "body", Label: "Body", Kind: "textarea", Localized: true},
	})
	ids := map[string]string{}
	for _, field := range pt.Fields {
		ids[field.Key] = field.ID
	}
	path := "/dashboard/content/" + pt.ID
	admin.Post(path, url.Values{"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"u11-create"}, "changesJson": {encodeU11(t, map[string]string{ids["title"]: "English title", ids["body"]: "English secret body"})}, "clearJson": {"[]"}}).AssertValid()
	var id string
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(value string) bool { id = value; return id != "" }).Etc()
	})
	admin.Patch(path+"/"+id, url.Values{"schemaRevision": {pt.CandidateID}, "locale": {"fr"}, "operationId": {"u11-french"}, "changesJson": {encodeU11(t, map[string]string{ids["title"]: "French secret title", ids["body"]: "French body"})}, "clearJson": {"[]"}}).AssertValid()

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Translator"}, "email": {"u11@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "u11@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	role, err := models.CreateRole(client.Context(), models.Role{
		Key: "u11-translator", Name: "Translator", ManageContent: true, ContentScope: "all", AllowedTypes: []string{"articles"},
		LocaleFieldGrants: []models.LocaleFieldGrant{
			{TypeKey: "articles", Locale: "en", Fields: []string{"title"}},
			{TypeKey: "articles", Locale: "fr", Fields: []string{"body"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), user.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	writer := client.NewBrowser()
	writer.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")

	t.Run("list", func(t *testing.T) {
		response := writer.Get(path)
		if response.Status != http.StatusOK {
			t.Fatalf("list: got status %d, want 200", response.Status)
		}
		response.AssertProp("entries.0.id", id).AssertProp("entries.0.title", "English title")
		for _, secret := range []string{"English secret body", "French secret title", "French body"} {
			if strings.Contains(response.Body, secret) {
				t.Errorf("list serialized hidden value %q", secret)
			}
		}
	})

	for _, tc := range []struct {
		locale, visibleKey, visibleValue, hiddenKey, hiddenValue string
	}{
		{"en", "title", "English title", "body", "English secret body"},
		{"fr", "body", "French body", "title", "French secret title"},
	} {
		t.Run("detail-"+tc.locale, func(t *testing.T) {
			response := writer.Get(path + "/" + id + "/edit?locale=" + tc.locale)
			if response.Status != http.StatusOK {
				t.Fatalf("detail: got status %d, want 200", response.Status)
			}
			response.AssertProp("entry.values."+ids[tc.visibleKey], tc.visibleValue).AssertPropMissing("entry.values." + ids[tc.hiddenKey])
			if strings.Contains(response.Body, tc.hiddenValue) {
				t.Errorf("%s detail serialized hidden value %q", tc.locale, tc.hiddenValue)
			}
		})
	}

	for _, tc := range []struct {
		locale, allowedKey, allowedValue, deniedKey, originalHidden string
	}{
		{"en", "title", "Updated English title", "body", "English secret body"},
		{"fr", "body", "Updated French body", "title", "French secret title"},
	} {
		t.Run("writes-"+tc.locale, func(t *testing.T) {
			editPath := path + "/" + id + "/edit?locale=" + tc.locale
			var draft string
			admin.Get(editPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry.draftId", func(value string) bool { draft = value; return value != "" }).Etc()
			})
			form := url.Values{"schemaRevision": {pt.CandidateID}, "locale": {tc.locale}, "expectedDraft": {draft}, "operationId": {"u11-denied-" + tc.locale}, "changesJson": {encodeU11(t, map[string]string{ids[tc.deniedKey]: "Unauthorized change"})}, "clearJson": {"[]"}}
			writer.Patch(path+"/"+id, form).AssertStatus(http.StatusForbidden)
			form.Set("operationId", "u11-mixed-"+tc.locale)
			form.Set("changesJson", encodeU11(t, map[string]string{ids[tc.allowedKey]: "Unauthorized mixed change", ids[tc.deniedKey]: "Unauthorized change"}))
			writer.Patch(path+"/"+id, form).AssertStatus(http.StatusForbidden)
			form.Set("operationId", "u11-clear-"+tc.locale)
			form.Set("changesJson", "{}")
			form.Set("clearJson", encodeU11(t, []string{ids[tc.deniedKey]}))
			writer.Patch(path+"/"+id, form).AssertStatus(http.StatusForbidden)
			admin.Get(editPath).AssertOK().AssertProp("entry.values."+ids[tc.deniedKey], tc.originalHidden)
			form.Set("operationId", "u11-allowed-"+tc.locale)
			form.Set("changesJson", encodeU11(t, map[string]string{ids[tc.allowedKey]: tc.allowedValue}))
			form.Set("clearJson", "[]")
			writer.Patch(path+"/"+id, form).AssertValid()
			admin.Get(editPath).AssertOK().AssertProp("entry.values."+ids[tc.allowedKey], tc.allowedValue).AssertProp("entry.values."+ids[tc.deniedKey], tc.originalHidden)
		})
	}
}
