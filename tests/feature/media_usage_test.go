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

func TestMediaUsageImpactDeduplicationAndPermissionFilteredReferences(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Media Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Create nested folders: Brand -> Photos, and upload one portrait inside Photos.
	parentFolder, err := mediaactions.CreateFolder(client.Context(), "Brand", "")
	if err != nil {
		t.Fatal(err)
	}
	childFolder, err := mediaactions.CreateFolder(client.Context(), "Photos", parentFolder.ID)
	if err != nil {
		t.Fatal(err)
	}
	auth.Upload("/dashboard/media/assets", url.Values{"name": {"Portrait"}, "folderId": {childFolder.ID}}, webtest.File{
		Field: "file", Name: "portrait.png", Content: tinyPNG(t, 6, 6, color.RGBA{R: 100, G: 80, B: 200, A: 255}),
	}).AssertRedirect("/dashboard/media?folder=" + childFolder.ID)

	var assets []models.MediaAsset
	auth.Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets", func(v []models.MediaAsset) bool { assets = v; return len(v) == 1 }).Etc()
	})
	portrait := assets[0]

	// Create two post types: Articles (localized en/fr, with hero + repeater gallery) and Confidential (restricted).
	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "hero", Label: "Hero", Kind: "media", Localized: true},
		{Key: "blocks", Label: "Blocks", Kind: "repeater", Localized: true, Fields: []models.Field{
			{Key: "photo", Label: "Photo", Kind: "media"},
		}},
	})
	secretType := createAndActivateType(t, auth, "Confidential", "Confidentials", "confidentials", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "photo", Label: "Photo", Kind: "media"},
	})

	aIDs := map[string]string{}
	var blockPhotoID string
	for _, f := range articleType.Fields {
		aIDs[f.Key] = f.ID
		if f.Key == "blocks" && len(f.Fields) > 0 {
			blockPhotoID = f.Fields[0].ID
		}
	}
	sIDs := map[string]string{}
	for _, f := range secretType.Fields {
		sIDs[f.Key] = f.ID
	}

	// Reference the SAME portrait directly AND inside a repeater block, across BOTH en and fr locales of one Article!
	enArticle, _ := json.Marshal(map[string]any{
		aIDs["title"]:  "Public Story",
		aIDs["hero"]:   portrait.ID,
		aIDs["blocks"]: []map[string]any{{"id": "row-1", "values": map[string]any{blockPhotoID: portrait.ID}}},
	})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {"m03-art-en"}, "changesJson": {string(enArticle)}, "clearJson": {"[]"},
	}).AssertValid()

	var artDocID string
	auth.Get("/dashboard/content/" + articleType.ID + "?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { artDocID = v; return v != "" }).Etc()
	})

	frArticle, _ := json.Marshal(map[string]any{
		aIDs["title"]: "Histoire Publique",
		aIDs["hero"]:  portrait.ID,
	})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+artDocID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "expectedDraft": {""}, "operationId": {"m03-art-fr"}, "changesJson": {string(frArticle)}, "clearJson": {"[]"},
	}).AssertValid()

	// Reference the same portrait in a Confidential document as well.
	secretVals, _ := json.Marshal(map[string]any{
		sIDs["title"]: "Secret Board Deck",
		sIDs["photo"]: portrait.ID,
	})
	auth.Post("/dashboard/content/"+secretType.ID, url.Values{
		"schemaRevision": {secretType.CandidateID}, "operationId": {"m03-sec-1"}, "changesJson": {string(secretVals)}, "clearJson": {"[]"},
	}).AssertValid()

	// M03: Selecting portrait directly + its folder + parent folder counts the asset ONCE (1) and each referencing document ONCE (2 total)!
	impactResp := auth.PostJSON("/dashboard/media/usage-impact", map[string]any{
		"assetIdsCsv":  portrait.ID,
		"folderIdsCsv": childFolder.ID + "," + parentFolder.ID,
	}).AssertOK()
	var fullImpact mediaactions.UsageImpactReport
	if err := json.Unmarshal([]byte(impactResp.Body), &fullImpact); err != nil {
		t.Fatalf("decode impact: %v", err)
	}
	if fullImpact.AffectedAssetCount != 1 || fullImpact.TotalDocumentCount != 2 || len(fullImpact.VisibleDocuments) != 2 || fullImpact.HiddenDocumentCount != 0 {
		t.Fatalf("expected 1 asset and 2 deduplicated docs, got %+v", fullImpact)
	}

	// M03 & M04: Restricted scope (articles only, no confidentials) sees 1 visible doc and 1 hidden count with ZERO secret title leakage!
	articleOnlyScope := models.AccessScope{
		Actor:            "editor@example.com",
		CanManageContent: true,
		AllowedTypes:     map[string]bool{"articles": true},
	}
	restrictedImpact, err := mediaactions.UsageImpact(client.Context(), articleOnlyScope, []string{portrait.ID}, []string{parentFolder.ID})
	if err != nil {
		t.Fatalf("restricted impact: %v", err)
	}
	if restrictedImpact.AffectedAssetCount != 1 || len(restrictedImpact.VisibleDocuments) != 1 || restrictedImpact.HiddenDocumentCount != 1 || restrictedImpact.TotalDocumentCount != 2 {
		t.Fatalf("expected 1 visible + 1 hidden doc, got %+v", restrictedImpact)
	}
	if restrictedImpact.VisibleDocuments[0].TypeKey != "articles" {
		t.Fatalf("unexpected visible doc: %+v", restrictedImpact.VisibleDocuments[0])
	}

	// M04: ReferenceDetails filters by status, searches by title, paginates, and never exposes hidden docs.
	refPage, err := mediaactions.ReferenceDetails(client.Context(), articleOnlyScope, portrait.ID, "draft", "Secret", 1, 10)
	if err != nil {
		t.Fatalf("reference details search secret: %v", err)
	}
	if refPage.Total != 0 || refPage.Hidden != 1 {
		t.Fatalf("hidden document leaked into search results: %+v", refPage)
	}
	auth.Get("/dashboard/media/assets/" + portrait.ID + "/references?status=draft&search=Public&page=1&pageSize=10").AssertOK().
		AssertSee("Public Story").AssertDontSee("Secret Board Deck")
}
