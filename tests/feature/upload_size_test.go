package feature_test

import (
	"bytes"
	"image/color"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/bootstrap"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"
)

func TestUploadAPIRejectsOversizedFileWithoutOrphansA15(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Upload Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	_, raw, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Media Writer", Audience: models.TokenAudienceContent, Scopes: []string{"media:write"}, Creator: "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	image := tinyPNG(t, 4, 4, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	image = append(image, bytes.Repeat([]byte{0}, media.MaxUploadBytes+1-len(image))...)
	client.WithHeader("Authorization", "Bearer "+raw).Upload("/api/upload", url.Values{}, webtest.File{
		Field: "files", Name: "oversized.png", Content: image,
	}).AssertStatus(http.StatusRequestEntityTooLarge).AssertSee("The POST data is too large.")

	client.AssertDatabaseCount("media_assets", 0)
	for path, err := range storage.From(client.Context()).AllFiles(client.Context(), "") {
		if err != nil {
			t.Fatalf("list stored objects: %v", err)
		}
		t.Fatalf("unexpected stored object: %s", path)
	}
}

func TestUploadAPIRejectsFileOverApplicationLimit(t *testing.T) {
	options := bootstrap.Options()
	middleware := options.Middleware
	options.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
		middleware(m, cfg)
		m.Global.Prepend(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
			limits := r.Limits()
			limits.Uploads = 32 << 20
			r.SetLimits(limits)
			return next(r)
		}))
	}
	client := tests.InstalledWithOptions(t, options, laraveltest.FakeDisk())
	_, raw, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Media Writer", Audience: models.TokenAudienceContent, Scopes: []string{"media:write"}, Creator: "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	image := tinyPNG(t, 4, 4, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	image = append(image, bytes.Repeat([]byte{0}, media.MaxUploadBytes+1-len(image))...)
	client.WithHeader("Authorization", "Bearer "+raw).Upload("/api/upload", url.Values{}, webtest.File{
		Field: "files", Name: "oversized.png", Content: image,
	}).AssertStatus(http.StatusBadRequest).AssertSee("16 MiB")

	client.AssertDatabaseCount("media_assets", 0)
	for path, err := range storage.From(client.Context()).AllFiles(client.Context(), "") {
		if err != nil {
			t.Fatalf("list stored objects: %v", err)
		}
		t.Fatalf("unexpected stored object: %s", path)
	}

	client.WithHeader("Authorization", "Bearer "+raw).Upload("/api/upload", url.Values{}, webtest.File{
		Field: "files", Name: "maximum.png", Content: image[:media.MaxUploadBytes],
	}).AssertStatus(http.StatusCreated)
	client.AssertDatabaseCount("media_assets", 1)
}
