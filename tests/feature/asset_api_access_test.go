package feature_test

import (
	"image/color"
	"net/http"
	"net/url"
	"testing"
	"time"

	intactions "github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
)

func TestAssetAPIIdentifiersAndDeliveryAccess(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Asset Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	ctx := client.Context()
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	image := tinyPNG(t, 4, 4, color.RGBA{R: 30, G: 90, B: 150, A: 255})
	now := date.Now(ctx).UTC()
	for _, asset := range []struct{ id, name string }{{"100", "Numeric asset"}, {"100abc", "Digit-prefixed asset"}} {
		path := "media/" + asset.id + ".png"
		if err := storage.From(ctx).Put(ctx, path, image); err != nil {
			t.Fatal(err)
		}
		if err := db.Table("media_assets").Insert(ctx, db.Values{
			"id": asset.id, "folder_id": "", "name": asset.name, "filename": asset.id + ".png",
			"storage_path": path, "mime_type": "image/png", "size_bytes": int64(len(image)),
			"sha256": "", "width": 4, "height": 4, "alt_text": "", "caption": "",
			"creator": admin.Email, "created_at": now, "updated_at": now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	makeToken := func(name string, scopes []string, expires string) (models.APIToken, string) {
		t.Helper()
		token, raw, err := intactions.CreateTokenWithOptions(ctx, intactions.TokenOptions{
			Name: name, Audience: models.TokenAudienceContent, Scopes: scopes, ExpiresAt: expires, Creator: admin.Email,
		})
		if err != nil {
			t.Fatal(err)
		}
		return token, raw
	}
	token, raw := makeToken("Media reader", []string{"media:read"}, "")
	api := client.WithToken(raw)
	api.Get("/api/upload/files/100").AssertOK().AssertSee("Numeric asset").AssertDontSee("Digit-prefixed asset").AssertHeader("Cache-Control", "no-store")
	api.Get("/api/upload/files/100abc").AssertOK().AssertSee("Digit-prefixed asset").AssertDontSee("Numeric asset")
	api.Get("/api/upload/files/100missing").AssertStatus(http.StatusNotFound)
	api.Get("/api/upload/files/100abc/thumbnail").AssertOK().AssertHeader("Cache-Control", "no-store")

	_, restricted := makeToken("Draft only", []string{"content:draft"}, "")
	for _, path := range []string{"/api/upload/files/100abc", "/api/upload/files/100abc/thumbnail"} {
		client.Get(path).AssertStatus(http.StatusUnauthorized)
		client.WithToken(restricted).Get(path).AssertStatus(http.StatusForbidden)
	}
	_, expired := makeToken("Expired reader", []string{"media:read"}, now.Add(-time.Hour).Format(time.RFC3339))
	client.WithToken(expired).Get("/api/upload/files/100abc/thumbnail").AssertStatus(http.StatusUnauthorized)
	if err := intactions.RevokeToken(ctx, token.ID); err != nil {
		t.Fatal(err)
	}
	api.Get("/api/upload/files/100abc").AssertStatus(http.StatusUnauthorized)
	api.Get("/api/upload/files/100abc/thumbnail").AssertStatus(http.StatusUnauthorized)
}
