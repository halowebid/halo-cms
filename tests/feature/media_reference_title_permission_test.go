package feature_test

import (
	"encoding/json"
	"image/color"
	"net/url"
	"testing"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestMediaReferencesDoNotExposeDeniedTitle(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	admin.Upload("/dashboard/media/assets", url.Values{"name": {"Portrait"}}, webtest.File{
		Field: "file", Name: "portrait.png", Content: tinyPNG(t, 2, 2, color.RGBA{R: 100, A: 255}),
	}).AssertRedirect("/dashboard/media")
	assets, err := mediaactions.ListAssets(client.Context(), "", "Portrait", "")
	if err != nil || len(assets) != 1 {
		t.Fatalf("asset fixture: count=%d error=%v", len(assets), err)
	}
	article := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "photo", Label: "Photo", Kind: "media"},
	})
	const secretTitle = "Confidential reference title"
	values, err := json.Marshal(map[string]string{article.Fields[0].ID: secretTitle, article.Fields[1].ID: assets[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	admin.Post("/dashboard/content/"+article.ID, url.Values{
		"schemaRevision": {article.CandidateID}, "operationId": {"create-article"}, "changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Reader"}, "email": {"reader@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	reader, err := model.Query[models.User]().WhereEq("email", "reader@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	role, err := models.CreateRole(client.Context(), models.Role{Key: "reader", Name: "Reader", ManageContent: true, ContentScope: "all", AllowedTypes: []string{"articles"}, DeniedFields: []string{"articles.title"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), reader.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	browser := client.NewBrowser()
	browser.Post("/auth/login", url.Values{"email": {reader.Email}, "password": {password}}).AssertRedirect("/dashboard")
	path := "/dashboard/media/assets/" + assets[0].ID + "/references"
	admin.Get(path).AssertOK().AssertSee(secretTitle)
	admin.PostJSON("/dashboard/media/usage-impact", map[string]string{"assetIdsCsv": assets[0].ID}).AssertOK().AssertSee(secretTitle)

	impact := browser.PostJSON("/dashboard/media/usage-impact", map[string]string{"assetIdsCsv": assets[0].ID}).AssertOK().AssertDontSee(secretTitle)
	var report mediaactions.UsageImpactReport
	if err := json.Unmarshal([]byte(impact.Body), &report); err != nil {
		t.Fatal(err)
	}
	if report.TotalDocumentCount != 1 || len(report.VisibleDocuments) != 1 || report.VisibleDocuments[0].Title != "" {
		t.Fatalf("unexpected impact: %+v", report)
	}
	browser.Get(path).AssertOK().AssertDontSee(secretTitle)
	response := browser.Get(path + "?search=" + url.QueryEscape(secretTitle)).AssertOK().AssertDontSee(secretTitle)
	var page mediaactions.ReferencePage
	if err := json.Unmarshal([]byte(response.Body), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 || len(page.References) != 0 {
		t.Fatalf("title search exposed reference: %+v", page)
	}
}
