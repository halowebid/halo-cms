package feature_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func tinyPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMediaLibraryUploadFoldersReplaceAndDelete(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Media Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Create a folder.
	client.ActingAs(&admin).Post("/dashboard/media/folders", url.Values{
		"name": {"Campaigns"},
	}).AssertRedirect("/dashboard/media")

	var folders []models.MediaFolder
	client.ActingAs(&admin).Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("folders", func(value []models.MediaFolder) bool {
			folders = value
			return len(value) == 1 && value[0].Name == "Campaigns"
		}).Etc()
	})
	folderID := folders[0].ID

	// Upload a valid PNG into the folder.
	imgBytes := tinyPNG(t, 4, 3, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	client.ActingAs(&admin).Upload("/dashboard/media/assets", url.Values{
		"name":     {"Hero Banner"},
		"altText":  {"Blue sky hero"},
		"caption":  {"Spring campaign"},
		"folderId": {folderID},
	}, webtest.File{
		Field:   "file",
		Name:    "hero.png",
		Content: imgBytes,
	}).AssertRedirect("/dashboard/media?folder=" + folderID)

	var assets []models.MediaAsset
	client.ActingAs(&admin).Get("/dashboard/media?folder=" + folderID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets", func(value []models.MediaAsset) bool { assets = value; return len(value) == 1 }).Etc()
	})
	asset := assets[0]
	if asset.Width != 4 || asset.Height != 3 || asset.MimeType != "image/png" || !asset.IsImage || asset.AltText != "Blue sky hero" {
		t.Fatalf("unexpected uploaded asset metadata: %+v", asset)
	}

	// File endpoint streams bytes with safe headers.
	fileRes := client.ActingAs(&admin).Get("/dashboard/media/assets/" + asset.ID + "/file").AssertOK()
	if got := fileRes.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff header, got %q", got)
	}
	if len(fileRes.Body) != len(imgBytes) {
		t.Fatalf("expected %d bytes, got %d", len(imgBytes), len(fileRes.Body))
	}

	// Disguised HTML/SVG upload named .png is rejected based on content sniffing.
	client.ActingAs(&admin).Upload("/dashboard/media/assets", url.Values{
		"name": {"Sneaky"},
	}, webtest.File{
		Field:   "file",
		Name:    "sneaky.png",
		Content: []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
	}).AssertInvalid("form")

	// Update metadata and move to root folder.
	client.ActingAs(&admin).Patch("/dashboard/media/assets/"+asset.ID, url.Values{
		"name":     {"Hero Banner Updated"},
		"altText":  {"Updated alt"},
		"caption":  {"Summer campaign"},
		"folderId": {""},
	}).AssertRedirect("/dashboard/media")

	// Replace the underlying file while preserving asset ID and updating dimensions.
	replacementBytes := tinyPNG(t, 8, 6, color.RGBA{R: 200, G: 50, B: 50, A: 255})
	client.ActingAs(&admin).Upload("/dashboard/media/assets/"+asset.ID+"/replace", nil, webtest.File{
		Field:   "file",
		Name:    "hero-v2.png",
		Content: replacementBytes,
	}).AssertRedirect("/dashboard/media")

	var updatedAssets []models.MediaAsset
	client.ActingAs(&admin).Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets", func(value []models.MediaAsset) bool { updatedAssets = value; return len(value) == 1 }).Etc()
	})
	if updatedAssets[0].ID != asset.ID || updatedAssets[0].Width != 8 || updatedAssets[0].Height != 6 || updatedAssets[0].Name != "Hero Banner Updated" {
		t.Fatalf("unexpected replaced asset: %+v", updatedAssets[0])
	}

	// Deleting the folder succeeds and deleting the asset removes it.
	client.ActingAs(&admin).Delete("/dashboard/media/folders/" + folderID).AssertRedirect("/dashboard/media")
	client.ActingAs(&admin).Delete("/dashboard/media/assets/" + asset.ID).AssertRedirect("/dashboard/media")
	client.ActingAs(&admin).Get("/dashboard/media/assets/" + asset.ID + "/file").AssertStatus(404)
}
