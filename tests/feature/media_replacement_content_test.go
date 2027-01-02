package feature_test

import (
	"bytes"
	"encoding/json"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"testing"

	intactions "github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestMediaReplacementServesNewFileAndThumbnail(t *testing.T) {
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
	_, token, err := intactions.CreateTokenWithOptions(client.Context(), intactions.TokenOptions{
		Name: "Media token", Audience: models.TokenAudienceContent,
		Scopes: []string{"media:read", "media:write"}, Creator: admin.Email,
	})
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithHeader("Authorization", "Bearer "+token)
	original := tinyPNG(t, 400, 800, color.RGBA{B: 255, A: 255})
	upload := api.Upload("/api/upload", nil, webtest.File{Field: "files", Name: "portrait.png", Content: original}).AssertStatus(http.StatusCreated)
	var result struct {
		Data models.MediaAsset `json:"data"`
	}
	if err := json.Unmarshal([]byte(upload.Body), &result); err != nil || result.Data.ID == "" {
		t.Fatalf("decode uploaded asset: %v", err)
	}
	id := result.Data.ID
	replacement := tinyPNG(t, 200, 400, color.RGBA{R: 255, A: 255})
	api.Upload("/api/upload?id="+id, nil, webtest.File{Field: "files", Name: "replacement.png", Content: replacement}).AssertOK()

	file := client.ActingAs(&admin).Get("/dashboard/media/assets/" + id + "/file").AssertOK()
	if !bytes.Equal([]byte(file.Body), replacement) {
		t.Fatal("file endpoint did not serve replacement bytes")
	}
	thumbnail := api.Get("/api/upload/files/" + id + "/thumbnail").AssertOK()
	image, err := png.Decode(bytes.NewReader([]byte(thumbnail.Body)))
	if err != nil {
		t.Fatalf("decode replacement thumbnail: %v", err)
	}
	if image.Bounds().Dx() != 78 || image.Bounds().Dy() != 156 {
		t.Fatalf("replacement thumbnail dimensions: %v", image.Bounds())
	}
	r, _, b, _ := image.At(0, 0).RGBA()
	if r != 0xffff || b != 0 {
		t.Fatalf("thumbnail did not show replacement image: red=%d blue=%d", r, b)
	}
}
