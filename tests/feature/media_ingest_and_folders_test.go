package feature_test

import (
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestApprovedURLMediaIngestAndSafeFolderMovesPreserveGalleryOrder(t *testing.T) {
	validPNG := tinyPNG(t, 24, 18, color.RGBA{R: 50, G: 130, B: 210, A: 255})
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(validPNG)
		case "/empty.png":
			w.Header().Set("Content-Type", "image/png")
		case "/corrupt.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nBADBYTES"))
		case "/script.html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><script>alert(1)</script></html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer remote.Close()
	remoteURL, _ := url.Parse(remote.URL)

	// 1. First verify default SSRF guard blocks loopback URLs when HALO_MEDIA_ALLOWED_HOSTS is NOT set!
	const password = "sufficiently long password"
	clientUnapproved := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"SETUP_TOKEN": setupToken,
		"AUTH_MODE":   "on",
	}), laraveltest.FakeDisk())
	clientUnapproved.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Ingest Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin0, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(clientUnapproved.Context())
	auth0 := clientUnapproved.ActingAs(&admin0)
	auth0.PostJSON("/dashboard/media/assets/from-url", map[string]any{
		"url":  remote.URL + "/ok.png",
		"name": "Blocked SSRF",
	}).AssertStatus(http.StatusUnprocessableEntity)
	clientUnapproved.AssertDatabaseCount("media_assets", 0)

	// 2. Now approve remote host via HALO_MEDIA_ALLOWED_HOSTS and exercise M01 + M02!
	t.Setenv("HALO_MEDIA_ALLOWED_HOSTS", remoteURL.Hostname())
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"SETUP_TOKEN": setupToken,
		"AUTH_MODE":   "on",
	}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Ingest Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Valid approved URL ingest succeeds!
	okResp := auth.PostJSON("/dashboard/media/assets/from-url", map[string]any{
		"url":     remote.URL + "/ok.png",
		"name":    "Remote Hero",
		"altText": "Approved remote PNG",
	}).AssertStatus(http.StatusCreated)
	var okOut struct {
		Asset models.MediaAsset `json:"asset"`
	}
	if err := json.Unmarshal([]byte(okResp.Body), &okOut); err != nil {
		t.Fatalf("decode url ingest response: %v", err)
	}
	if okOut.Asset.Width != 24 || okOut.Asset.Height != 18 || okOut.Asset.Name != "Remote Hero" {
		t.Fatalf("unexpected ingested asset: %+v", okOut.Asset)
	}

	// Reject zero-byte, corrupt PNG, disallowed HTML, invalid traversal name, and 404 -> zero extra DB rows!
	for _, payload := range []map[string]any{
		{"url": remote.URL + "/empty.png", "name": "Zero Bytes"},
		{"url": remote.URL + "/corrupt.png", "name": "Corrupt Image"},
		{"url": remote.URL + "/script.html", "name": "Disallowed HTML"},
		{"url": remote.URL + "/ok.png", "name": "../escape"},
		{"url": remote.URL + "/missing.png", "name": "Missing"},
	} {
		auth.PostJSON("/dashboard/media/assets/from-url", payload).AssertStatus(http.StatusUnprocessableEntity)
	}
	client.AssertDatabaseCount("media_assets", 1)

	// === M02: Nested folder moves, unknown parent rejection, cycle guard, sibling collision, gallery order preserved ===
	rootFolder, err := mediaactions.CreateFolder(client.Context(), "Brand", "")
	if err != nil {
		t.Fatal(err)
	}
	childFolder, err := mediaactions.CreateFolder(client.Context(), "Photos", rootFolder.ID)
	if err != nil {
		t.Fatal(err)
	}
	grandchildFolder, err := mediaactions.CreateFolder(client.Context(), "2026", childFolder.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherRoot, err := mediaactions.CreateFolder(client.Context(), "Archive", "")
	if err != nil {
		t.Fatal(err)
	}
	// Create case-only duplicate folder name inside Archive to test collision block.
	if _, err := mediaactions.CreateFolder(client.Context(), "photos", otherRoot.ID); err != nil {
		t.Fatal(err)
	}

	// Reject unknown parent, self-parent, cycle into own descendant, and case-only sibling collision!
	auth.PatchJSON("/dashboard/media/folders/"+childFolder.ID, map[string]any{"parentId": "unknown-folder-id"}).AssertStatus(http.StatusUnprocessableEntity)
	auth.PatchJSON("/dashboard/media/folders/"+childFolder.ID, map[string]any{"parentId": childFolder.ID}).AssertStatus(http.StatusUnprocessableEntity)
	auth.PatchJSON("/dashboard/media/folders/"+childFolder.ID, map[string]any{"parentId": grandchildFolder.ID}).AssertStatus(http.StatusUnprocessableEntity)
	auth.PatchJSON("/dashboard/media/folders/"+childFolder.ID, map[string]any{"parentId": otherRoot.ID}).AssertStatus(http.StatusUnprocessableEntity)

	// Upload a second PNG into grandchildFolder and attach [asset2, asset1] to an ordered page gallery!
	up2 := auth.PostJSON("/dashboard/media/assets/from-url", map[string]any{
		"url":      remote.URL + "/ok.png",
		"name":     "Second Photo",
		"folderId": grandchildFolder.ID,
	}).AssertStatus(http.StatusCreated)
	var up2Out struct {
		Asset models.MediaAsset `json:"asset"`
	}
	_ = json.Unmarshal([]byte(up2.Body), &up2Out)
	asset1 := okOut.Asset
	asset2 := up2Out.Asset

	pageType := createAndActivateType(t, auth, "Page", "Pages", "pages", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "gallery", Label: "Gallery", Kind: "media", Constraints: &models.Constraints{Cardinality: "many"}},
	})
	pIDs := map[string]string{}
	for _, f := range pageType.Fields {
		pIDs[f.Key] = f.ID
	}
	pageVals, _ := json.Marshal(map[string]any{
		pIDs["title"]:   "Studio Gallery",
		pIDs["gallery"]: []string{asset2.ID, asset1.ID},
	})
	auth.Post("/dashboard/content/"+pageType.ID, url.Values{
		"schemaRevision": {pageType.CandidateID}, "operationId": {"m02-page-1"}, "changesJson": {string(pageVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var pageDocID string
	auth.Get("/dashboard/content/" + pageType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { pageDocID = v; return v != "" }).Etc()
	})

	// Move childFolder (`Photos`) to root -> grandchild (`2026`) stays attached to `Photos`!
	auth.PatchJSON("/dashboard/media/folders/"+childFolder.ID, map[string]any{"parentId": ""}).AssertOK()
	foldersAfter, err := mediaactions.ListFolders(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	parentByID := map[string]string{}
	for _, f := range foldersAfter {
		parentByID[f.ID] = f.ParentID
	}
	if parentByID[childFolder.ID] != "" || parentByID[grandchildFolder.ID] != childFolder.ID {
		t.Fatalf("expected Photos at root with 2026 descendant intact, got %+v", parentByID)
	}

	// Confirm library folder moves did NOT reorder the page gallery `[asset2.ID, asset1.ID]`!
	pageEntry, err := entries.Get(client.Context(), models.FullAccess(admin.Email), pageType.ID, pageDocID, "")
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := `["` + asset2.ID + `","` + asset1.ID + `"]`
	if !strings.EqualFold(strings.TrimSpace(string(pageEntry.Values[pIDs["gallery"]])), wantOrder) {
		t.Fatalf("library folder move reordered page gallery: want %s, got %s", wantOrder, pageEntry.Values[pIDs["gallery"]])
	}
}
