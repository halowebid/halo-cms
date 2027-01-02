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

func TestTranslationJobHistoryRespectsContentTypeAccess(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	article := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	changes, err := json.Marshal(map[string]string{article.Fields[0].ID: "Private article"})
	if err != nil {
		t.Fatal(err)
	}
	base := "/dashboard/content/" + article.ID
	admin.Post(base, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"en"}, "operationId": {"create-article"},
		"changesJson": {string(changes)}, "clearJson": {"[]"},
	}).AssertValid()
	var documentID string
	admin.Get(base).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(value string) bool { documentID = value; return value != "" }).Etc()
	})
	path := base + "/" + documentID + "/translation-jobs"
	admin.PostJSON(path, map[string]string{"targetLocalesCsv": "fr"}).AssertStatus(http.StatusCreated)
	admin.Get(path).AssertOK().AssertSee("queued")
	admin.Get(base + "/missing-document/translation-jobs").AssertStatus(http.StatusNotFound)
	other := createAndActivateType(t, admin, "Other", "Others", "other", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	admin.Get("/dashboard/content/" + other.ID + "/" + documentID + "/translation-jobs").AssertStatus(http.StatusNotFound)

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Limited editor"}, "email": {"limited@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "limited@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	role, err := models.CreateRole(client.Context(), models.Role{
		Key: "limited-editor", Name: "Limited editor", ManageContent: true, ContentScope: "all", AllowedTypes: []string{"other"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), user.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	writer := client.NewBrowser()
	writer.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	response := writer.Get(path)
	if response.Status != http.StatusForbidden && response.Status != http.StatusNotFound {
		t.Errorf("restricted editor received status %d, want 403 or 404", response.Status)
	}
	if strings.Contains(response.Body, `"documentId":"`+documentID+`"`) || strings.Contains(response.Body, "queued") {
		t.Error("restricted editor received translation job history")
	}
}
