package feature_test

import (
	"bytes"
	"encoding/json"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	intactions "github.com/halowebid/halo-cms/actions/integrations"
	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"
)

func TestStagedMediaReplacementObsoleteDerivativeCleanupAndExactIDMatching(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Media Replace Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Mint content API token with media:read, media:write, content:read, content:write.
	_, rawToken, err := intactions.CreateTokenWithOptions(client.Context(), intactions.TokenOptions{
		Name:     "Media API Token",
		Audience: models.TokenAudienceContent,
		Scopes:   []string{"media:read", "media:write", "content:read", "content:write", "content:draft"},
		Creator:  admin.Email,
	})
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithHeader("Authorization", "Bearer "+rawToken)

	// Create Articles with a media field `hero` and enable delivery policy.
	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "hero", Label: "Hero", Kind: "media"},
	})
	ids := map[string]string{}
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
	}

	// === M05: Large portrait upload -> thumbnail generated -> attach -> replace with small icon -> obsolete format removed! ===
	largePNG := tinyPNG(t, 400, 300, color.RGBA{R: 30, G: 110, B: 210, A: 255})
	upResp := api.Upload("/api/upload", url.Values{"name": {"Hero Portrait"}}, webtest.File{
		Field: "files", Name: "portrait.png", Content: largePNG,
	}).AssertStatus(http.StatusCreated)
	var upOut struct {
		Data models.MediaAsset `json:"data"`
	}
	if err := json.Unmarshal([]byte(upResp.Body), &upOut); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	portrait := upOut.Data
	if portrait.Width != 400 || portrait.Height != 300 {
		t.Fatalf("expected 400x300 portrait, got %dx%d", portrait.Width, portrait.Height)
	}
	portraitDB, err := mediaactions.GetAsset(client.Context(), portrait.ID)
	if err != nil || portraitDB.StoragePath == "" {
		t.Fatalf("load stored portrait: %v", err)
	}
	oldThumbPath := mediaactions.ThumbnailPath(portrait.ID, portrait.SHA256)
	disk := storage.From(client.Context())
	if exists, _ := disk.Exists(client.Context(), oldThumbPath); !exists {
		t.Fatalf("expected thumbnail derivative %q to exist for 400x300 portrait", oldThumbPath)
	}
	// Thumbnail endpoint serves resized <=240px PNG with no-store cache headers (M07).
	thumbResp := api.Get("/api/upload/files/"+portrait.ID+"/thumbnail").
		AssertOK().
		AssertHeader("Cache-Control", "no-store")
	thumbImg, err := png.Decode(bytes.NewReader([]byte(thumbResp.Body)))
	if err != nil {
		t.Fatalf("decode thumbnail png: %v", err)
	}
	if thumbImg.Bounds().Dx() != 208 || thumbImg.Bounds().Dy() != 156 {
		t.Fatalf("expected 208x156 aspect-preserving thumbnail (245x156 fit), got %dx%d", thumbImg.Bounds().Dx(), thumbImg.Bounds().Dy())
	}

	// Create draft article and attach the portrait via M06 attach endpoint!
	artVals, _ := json.Marshal(map[string]any{ids["title"]: "Portrait Feature"})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"m05-art-1"}, "changesJson": {string(artVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})
	api.PostJSON("/api/upload/files/"+portrait.ID+"/attach", map[string]any{
		"typeKey":    "articles",
		"documentId": docID,
		"fieldKey":   "hero",
	}).AssertOK()

	// Failed replacement with corrupt PNG leaves old bytes and old thumbnail 100% intact!
	api.Upload("/api/upload?id="+portrait.ID, url.Values{}, webtest.File{
		Field: "files", Name: "corrupt.png", Content: []byte("\x89PNG\r\n\x1a\nCORRUPT"),
	}).AssertStatus(http.StatusBadRequest)
	if exists, _ := disk.Exists(client.Context(), portraitDB.StoragePath); !exists {
		t.Fatal("failed replacement must not delete old primary bytes")
	}
	if exists, _ := disk.Exists(client.Context(), oldThumbPath); !exists {
		t.Fatal("failed replacement must not delete old thumbnail")
	}

	// Replace 400x300 portrait with smaller 16x16 icon -> preserves attachment, removes old bytes & obsolete thumbnail (Case 23)!
	smallIcon := tinyPNG(t, 16, 16, color.RGBA{R: 220, G: 80, B: 40, A: 255})
	repResp := api.Upload("/api/upload?id="+portrait.ID, url.Values{}, webtest.File{
		Field: "files", Name: "icon.png", Content: smallIcon,
	}).AssertOK()
	var repOut struct {
		Data models.MediaAsset `json:"data"`
	}
	_ = json.Unmarshal([]byte(repResp.Body), &repOut)
	replaced := repOut.Data
	if replaced.Width != 16 || replaced.Height != 16 || replaced.SHA256 == portrait.SHA256 {
		t.Fatalf("expected updated 16x16 icon metadata, got %+v", replaced)
	}
	if exists, _ := disk.Exists(client.Context(), portraitDB.StoragePath); exists {
		t.Fatal("old primary object should be deleted after committed replacement")
	}
	if exists, _ := disk.Exists(client.Context(), oldThumbPath); exists {
		t.Fatal("obsolete 400x300 thumbnail derivative must be removed when replaced by 16x16 icon (Case 23)")
	}
	// Attachment on draft entry is preserved!
	attachedEntry, err := entries.Get(client.Context(), models.FullAccess(admin.Email), articleType.ID, docID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(attachedEntry.Values[ids["hero"]]), portrait.ID) {
		t.Fatalf("expected attachment to portrait ID %q preserved after replacement, got %+v", portrait.ID, attachedEntry.Values)
	}

	// === M06: Exact identifier matching (numeric file ID + digit-prefixed document ID) & missing target ===
	now := date.Now(client.Context()).UTC()
	// Seed numeric asset ID "100" and digit-prefixed asset ID "100abc".
	for _, item := range []struct{ id, name string }{{"100", "Numeric Asset"}, {"100abc", "Digit Prefix Asset"}} {
		p := "media/" + item.id + ".png"
		_ = disk.Put(client.Context(), p, smallIcon)
		if err := db.Table("media_assets").Insert(client.Context(), db.Values{
			"id": item.id, "folder_id": "", "name": item.name, "filename": item.id + ".png",
			"storage_path": p, "mime_type": "image/png", "size_bytes": int64(len(smallIcon)),
			"sha256": replaced.SHA256, "width": 16, "height": 16, "alt_text": "", "caption": "",
			"creator": admin.Email, "created_at": now, "updated_at": now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	api.Get("/api/upload/files/100").AssertOK().AssertSee("Numeric Asset").AssertDontSee("Digit Prefix Asset")
	api.Get("/api/upload/files/100abc").AssertOK().AssertSee("Digit Prefix Asset").AssertDontSee("Numeric Asset")
	api.Get("/api/upload/files/100xyz").AssertStatus(http.StatusNotFound)

	// Seed a digit-prefixed document ID "42abc" and confirm exact matching (never parsed as numeric prefix "42")!
	digitDocID := "42abc"
	if err := db.Table("documents").Insert(client.Context(), db.Values{
		"id": digitDocID, "type_id": articleType.ID, "slot": "collection", "title": "Digit Prefix Doc",
		"status": "draft", "creator": admin.Email, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("document_variants").Insert(client.Context(), db.Values{
		"id": "var-42abc", "document_id": digitDocID, "locale": "", "draft_id": "rev-42abc",
		"published_id": "", "version": 1,
	}); err != nil {
		t.Fatal(err)
	}
	payload42, _ := json.Marshal(map[string]any{ids["title"]: "Digit Prefix Doc"})
	if err := db.Table("content_revisions").Insert(client.Context(), db.Values{
		"id": "rev-42abc", "variant_id": "var-42abc", "schema_id": articleType.CandidateID,
		"parent_id": "", "payload": string(payload42), "origin": "manual", "actor": admin.Email, "created_at": now,
	}); err != nil {
		t.Fatal(err)
	}
	// Exact full match succeeds; numeric prefix "42" and missing target "42missing" return 404!
	api.Get("/api/v2/articles/42abc?status=draft").AssertOK().AssertSee("Digit Prefix Doc")
	api.Get("/api/v2/articles/42?status=draft").AssertStatus(http.StatusNotFound)
	api.PostJSON("/api/upload/files/100abc/attach", map[string]any{
		"typeKey":    "articles",
		"documentId": "42abc",
		"fieldKey":   "hero",
	}).AssertOK()
	api.PostJSON("/api/upload/files/100abc/attach", map[string]any{
		"typeKey":    "articles",
		"documentId": "42",
		"fieldKey":   "hero",
	}).AssertStatus(http.StatusNotFound)
}
