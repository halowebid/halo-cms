package feature_test

import (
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

func TestMediaBrowseCombinesFolderSearchAndKind(t *testing.T) {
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
	folder, err := mediaactions.CreateFolder(client.Context(), "Campaign", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := mediaactions.CreateFolder(client.Context(), "Archive", "")
	if err != nil {
		t.Fatal(err)
	}
	browser := client.ActingAs(&admin)
	image := tinyPNG(t, 4, 4, color.RGBA{R: 30, G: 90, B: 150, A: 255})
	for _, fixture := range []struct {
		name, folder, filename string
		content                []byte
	}{
		{"Campaign Hero", folder.ID, "hero.png", image},
		{"Campaign Notes", folder.ID, "notes.txt", []byte("notes")},
		{"Other Image", folder.ID, "other.png", image},
		{"Campaign Archive", other.ID, "archive.png", image},
	} {
		browser.Upload("/dashboard/media/assets", url.Values{"name": {fixture.name}, "folderId": {fixture.folder}}, webtest.File{
			Field: "file", Name: fixture.filename, Content: fixture.content,
		}).AssertRedirect("/dashboard/media?folder=" + fixture.folder)
	}

	for _, scenario := range []struct {
		kind, search, want string
	}{
		{"image", "Campaign", "Campaign Hero"},
		{"file", "Campaign", "Campaign Notes"},
		{"file", "Other", ""},
	} {
		t.Run(scenario.kind+"-"+scenario.search, func(t *testing.T) {
			query := url.Values{"folder": {folder.ID}, "search": {scenario.search}, "kind": {scenario.kind}}
			browser.Get("/dashboard/media?" + query.Encode()).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("currentFolder", func(value string) bool { return value == folder.ID }).
					Where("search", func(value string) bool { return value == scenario.search }).
					Where("kind", func(value string) bool { return value == scenario.kind }).
					Where("assets", func(assets []models.MediaAsset) bool {
						if scenario.want == "" {
							return len(assets) == 0
						}
						return len(assets) == 1 && assets[0].Name == scenario.want && assets[0].FolderID == folder.ID
					}).Etc()
			})
		})
	}
}
