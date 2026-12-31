package feature_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"net/http"
	"net/url"
	"testing"

	intactions "github.com/halowebid/halo-cms/actions/integrations"
	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"
)

func TestResponsiveMediaDerivativesAndRecursiveSubtreeAuthScenario23And24(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Media Derivatives Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	ctx := client.Context()
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(ctx)
	if err != nil {
		t.Fatalf("load admin: %v", err)
	}
	auth := client.ActingAs(&admin)
	disk := storage.From(ctx)

	_, rawToken, err := intactions.CreateTokenWithOptions(ctx, intactions.TokenOptions{
		Name:     "Media Upload Token",
		Audience: models.TokenAudienceContent,
		Scopes:   []string{"media:read", "media:write"},
		Creator:  admin.Email,
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	api := client.WithHeader("Authorization", "Bearer "+rawToken)

	uploadViaAPI := func(w, h int, name, filename string) models.MediaAsset {
		t.Helper()
		pngBytes := tinyPNG(t, w, h, color.RGBA{R: 40, G: 110, B: 200, A: 255})
		resp := api.Upload("/api/upload", url.Values{"name": {name}}, webtest.File{
			Field: "files", Name: filename, Content: pngBytes,
		}).AssertStatus(http.StatusCreated)
		var out struct {
			Data models.MediaAsset `json:"data"`
		}
		if err := json.Unmarshal([]byte(resp.Body), &out); err != nil || out.Data.ID == "" {
			t.Fatalf("decode upload %s: err=%v body=%s", name, err, resp.Body)
		}
		return out.Data
	}

	assertStoredImageDims := func(path string, wantW, wantH int) {
		t.Helper()
		raw, err := disk.Get(ctx, path)
		if err != nil {
			t.Fatalf("expected derivative %q in storage: %v", path, err)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode derivative %q: %v", path, err)
		}
		if cfg.Width != wantW || cfg.Height != wantH {
			t.Fatalf("derivative %q dims: got %dx%d, want %dx%d", path, cfg.Width, cfg.Height, wantW, wantH)
		}
	}

	// 1. Scenario 23: Upload a 600 x 1200 portrait PNG -> expect 250x500, 375x750, 500x1000 derivatives + 78x156 thumbnail!
	portrait := uploadViaAPI(600, 1200, "Tall Portrait", "portrait.png")
	assertStoredImageDims(mediaactions.ThumbnailPath(portrait.ID, portrait.SHA256), 78, 156)
	assertStoredImageDims(mediaactions.ResponsiveDerivativePath(portrait.ID, portrait.SHA256, "small"), 250, 500)
	assertStoredImageDims(mediaactions.ResponsiveDerivativePath(portrait.ID, portrait.SHA256, "medium"), 375, 750)
	assertStoredImageDims(mediaactions.ResponsiveDerivativePath(portrait.ID, portrait.SHA256, "large"), 500, 1000)

	// Scenario 23: A 500 x 500 original must NOT produce a redundant 500 x 500 responsive copy!
	square500 := uploadViaAPI(500, 500, "Square 500", "square500.png")
	assertStoredImageDims(mediaactions.ThumbnailPath(square500.ID, square500.SHA256), 156, 156)
	for _, bp := range []string{"small", "medium", "large"} {
		if _, err := disk.Get(ctx, mediaactions.ResponsiveDerivativePath(square500.ID, square500.SHA256, bp)); err == nil {
			t.Fatalf("500x500 original must not generate redundant %q responsive derivative", bp)
		}
	}

	// Replacing 600x1200 portrait with a small 100x100 icon removes ALL obsolete responsive derivatives!
	oldSHA := portrait.SHA256
	smallIcon := tinyPNG(t, 100, 100, color.RGBA{R: 200, G: 80, B: 40, A: 255})
	api.Upload("/api/upload?id="+portrait.ID, url.Values{}, webtest.File{
		Field: "files", Name: "small-icon.png", Content: smallIcon,
	}).AssertOK()
	if _, err := disk.Get(ctx, mediaactions.ThumbnailPath(portrait.ID, oldSHA)); err == nil {
		t.Fatalf("obsolete thumbnail was not deleted on replace")
	}
	for _, bp := range []string{"small", "medium", "large"} {
		if _, err := disk.Get(ctx, mediaactions.ResponsiveDerivativePath(portrait.ID, oldSHA, bp)); err == nil {
			t.Fatalf("obsolete %q responsive derivative was not deleted on replace", bp)
		}
	}

	// 2. Scenario 24: Pre-delete full-subtree authorization check!
	ownRole, err := models.CreateRole(ctx, models.Role{
		Key: "own_media_writer", Name: "Own Media Writer", ManageContent: true, ContentScope: "own",
	})
	if err != nil {
		t.Fatalf("create own role: %v", err)
	}
	hashed, _ := hash.Make(ctx, "writer-subtree-password-123")
	_ = models.CreatePasswordMember(ctx, models.User{Name: "Own Writer", Email: "ownwriter@example.com", Password: hashed})
	writerUser, _ := model.Query[models.User]().WhereEq("email", "ownwriter@example.com").First(ctx)
	_, _ = models.AssignRole(ctx, writerUser.ID, ownRole.ID)

	parentFolder, err := mediaactions.CreateFolder(ctx, "Parent Subtree", "")
	if err != nil {
		t.Fatalf("create parent folder: %v", err)
	}
	childFolder, err := mediaactions.CreateFolder(ctx, "Nested Child", parentFolder.ID)
	if err != nil {
		t.Fatalf("create child folder: %v", err)
	}

	writerBrowser := client.NewBrowser()
	writerBrowser.Post("/auth/login", url.Values{
		"email": {"ownwriter@example.com"}, "password": {"writer-subtree-password-123"},
	}).AssertRedirect("/dashboard")

	// Writer uploads own asset into parentFolder; admin uploads asset into nested childFolder.
	writerPNG := tinyPNG(t, 64, 64, color.RGBA{R: 10, G: 200, B: 80, A: 255})
	writerBrowser.Upload("/dashboard/media/assets", url.Values{
		"name": {"Writer Own Sibling"}, "folderId": {parentFolder.ID},
	}, webtest.File{Field: "file", Name: "writer-own.png", Content: writerPNG}).AssertRedirect("/dashboard/media?folder=" + parentFolder.ID)

	adminPNG := tinyPNG(t, 64, 64, color.RGBA{R: 200, G: 10, B: 80, A: 255})
	auth.Upload("/dashboard/media/assets", url.Values{
		"name": {"Admin Protected Nested"}, "folderId": {childFolder.ID},
	}, webtest.File{Field: "file", Name: "admin-protected.png", Content: adminPNG}).AssertRedirect("/dashboard/media?folder=" + childFolder.ID)

	parentAssets, _ := mediaactions.ListAssets(ctx, parentFolder.ID, "", "")
	childAssets, _ := mediaactions.ListAssets(ctx, childFolder.ID, "", "")
	if len(parentAssets) != 1 || len(childAssets) != 1 {
		t.Fatalf("expected 1 asset in parent and 1 in child, got parent=%d child=%d", len(parentAssets), len(childAssets))
	}
	writerAssetID := parentAssets[0].ID
	adminAssetID := childAssets[0].ID

	// Writer attempts recursive deletion of parentFolder -> MUST be rejected 403 WITHOUT deleting accessible sibling!
	writerBrowser.Delete("/dashboard/media/folders/" + parentFolder.ID + "?recursive=true").AssertStatus(http.StatusForbidden)

	if _, err := mediaactions.GetAsset(ctx, writerAssetID); err != nil {
		t.Fatalf("accessible sibling asset must NOT be deleted when subtree check denies: %v", err)
	}
	if _, err := mediaactions.GetAsset(ctx, adminAssetID); err != nil {
		t.Fatalf("protected nested asset must remain intact: %v", err)
	}

	// Full admin succeeds in recursively deleting the entire subtree!
	auth.Delete("/dashboard/media/folders/" + parentFolder.ID + "?recursive=true").AssertRedirect("/dashboard/media")
	if _, err := mediaactions.GetAsset(ctx, writerAssetID); err == nil {
		t.Fatalf("expected writer asset removed after authorized recursive delete")
	}
	if _, err := mediaactions.GetAsset(ctx, adminAssetID); err == nil {
		t.Fatalf("expected admin asset removed after authorized recursive delete")
	}
}
