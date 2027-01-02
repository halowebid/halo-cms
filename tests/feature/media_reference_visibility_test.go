package feature_test

import (
	"encoding/json"
	"image/color"
	"net/url"
	"testing"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestMediaReferencesHideInaccessibleLocale(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Media Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.ActingAs(&admin)
	auth.Upload("/dashboard/media/assets", url.Values{"name": {"Portrait"}}, webtest.File{
		Field: "file", Name: "portrait.png", Content: tinyPNG(t, 2, 2, color.RGBA{R: 100, A: 255}),
	}).AssertRedirect("/dashboard/media")
	assets, err := mediaactions.ListAssets(client.Context(), "", "Portrait", "")
	if err != nil || len(assets) != 1 {
		t.Fatalf("asset fixture: count=%d error=%v", len(assets), err)
	}
	article := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "photo", Label: "Photo", Kind: "media", Localized: true},
	})
	fields := map[string]string{}
	for _, field := range article.Fields {
		fields[field.Key] = field.ID
	}
	initial, err := json.Marshal(map[string]string{fields["title"]: "English Title"})
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+article.ID, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"en"}, "operationId": {"english-entry"},
		"changesJson": {string(initial)}, "clearJson": {"[]"},
	}).AssertValid()
	var documentID string
	auth.Get("/dashboard/content/" + article.ID + "?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(id string) bool { documentID = id; return id != "" }).Etc()
	})
	values, err := json.Marshal(map[string]string{fields["title"]: "Secret French Title", fields["photo"]: assets[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	auth.Patch("/dashboard/content/"+article.ID+"/"+documentID, url.Values{
		"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "expectedDraft": {""}, "operationId": {"french-reference"},
		"changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()

	scope := models.AccessScope{
		Actor: "reader@example.com", CanManageContent: true, AllowedTypes: map[string]bool{"articles": true},
		ContentRoles: []models.Role{{AllowedTypes: []string{"articles"}, LocaleRestricted: true, AllowedLocales: []string{"en"}}},
	}
	impact, err := mediaactions.UsageImpact(client.Context(), scope, []string{assets[0].ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if impact.TotalDocumentCount != 1 || impact.HiddenDocumentCount != 1 || len(impact.VisibleDocuments) != 0 {
		t.Errorf("inaccessible locale exposed in impact: %+v", impact)
	}
	page, err := mediaactions.ReferenceDetails(client.Context(), scope, assets[0].ID, "", "", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 || page.Hidden != 1 || len(page.References) != 0 {
		t.Errorf("inaccessible locale exposed in references: %+v", page)
	}

	scope.ContentRoles[0].AllowedLocales = []string{"fr"}
	mixedPage, err := mediaactions.ReferenceDetails(client.Context(), scope, assets[0].ID, "", "", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if mixedPage.Total != 0 || mixedPage.Hidden != 1 || len(mixedPage.References) != 0 {
		t.Errorf("shared document title exposed across locales: %+v", mixedPage)
	}

	adminImpact, err := mediaactions.UsageImpact(client.Context(), models.FullAccess("admin@example.com"), []string{assets[0].ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if adminImpact.TotalDocumentCount != 1 || adminImpact.HiddenDocumentCount != 0 || len(adminImpact.VisibleDocuments) != 1 {
		t.Errorf("accessible locale missing from impact: %+v", adminImpact)
	}
}
