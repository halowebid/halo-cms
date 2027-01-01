package feature_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"testing"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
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

	export := client.ActingAs(&admin).Get("/dashboard/backups/export.json").AssertOK()
	export.AssertDontSee(`"storagePath"`).AssertDontSee(`"creator"`)
	var bundle models.BackupBundle
	if err := json.Unmarshal([]byte(export.Body), &bundle); err != nil {
		t.Fatal(err)
	}
	if len(bundle.Media) != 1 || bundle.Media[0].ID != asset.ID || bundle.Media[0].SHA256 != asset.SHA256 || bundle.Media[0].SizeBytes != int64(len(imgBytes)) {
		t.Fatalf("unexpected media manifest: %+v", bundle.Media)
	}

	const preview = "/dashboard/backups/preview"
	form := url.Values{"bundleJson": {export.Body}}
	client.ActingAs(&admin).Post(preview, form).AssertOK().
		AssertSee(`"missingMedia":[]`).AssertSee(`"mediaConflicts":[]`)

	storedAsset, err := mediaactions.GetAsset(client.Context(), asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	disk := storage.From(client.Context())
	changed := bytes.Clone(imgBytes)
	changed[0] ^= 0xff
	for _, content := range [][]byte{changed, imgBytes[:len(imgBytes)-1], append(bytes.Clone(imgBytes), 0)} {
		if err := disk.Put(client.Context(), storedAsset.StoragePath, content); err != nil {
			t.Fatal(err)
		}
		client.ActingAs(&admin).Post(preview, form).AssertOK().
			AssertSee(`"missingMedia":[]`).AssertSee(`"mediaConflicts":["` + asset.ID + `"]`)
	}
	if err := disk.Delete(client.Context(), storedAsset.StoragePath); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post(preview, form).AssertOK().
		AssertSee(`"missingMedia":["` + asset.ID + `"]`).AssertSee(`"mediaConflicts":[]`)
	if err := disk.Put(client.Context(), storedAsset.StoragePath, imgBytes); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post(preview, form).AssertOK().
		AssertSee(`"missingMedia":[]`).AssertSee(`"mediaConflicts":[]`)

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

	client.ActingAs(&admin).Post(preview, form).AssertOK().AssertSee(`"mediaConflicts":["` + asset.ID + `"]`)

	// Deleting the folder succeeds and deleting the asset removes it.
	client.ActingAs(&admin).Delete("/dashboard/media/folders/" + folderID).AssertRedirect("/dashboard/media")
	client.ActingAs(&admin).Delete("/dashboard/media/assets/" + asset.ID).AssertRedirect("/dashboard/media")
	client.ActingAs(&admin).Get("/dashboard/media/assets/" + asset.ID + "/file").AssertStatus(404)
	client.ActingAs(&admin).Post(preview, form).AssertOK().AssertSee(`"missingMedia":["` + asset.ID + `"]`)
}

func TestMediaFieldValidationGalleryAndReferenceTracking(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Gallery Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	// Upload one PNG image and one plain text document.
	client.ActingAs(&admin).Upload("/dashboard/media/assets", url.Values{"name": {"Cover Photo"}}, webtest.File{
		Field: "file", Name: "cover.png", Content: tinyPNG(t, 6, 4, color.RGBA{R: 10, G: 200, B: 80, A: 255}),
	}).AssertRedirect("/dashboard/media")
	client.ActingAs(&admin).Upload("/dashboard/media/assets", url.Values{"name": {"Spec Sheet"}}, webtest.File{
		Field: "file", Name: "spec.txt", Content: []byte("product specifications"),
	}).AssertRedirect("/dashboard/media")

	var assets []models.MediaAsset
	client.ActingAs(&admin).Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets", func(value []models.MediaAsset) bool { assets = value; return len(value) == 2 }).Etc()
	})
	var imgAsset, fileAsset models.MediaAsset
	for _, a := range assets {
		if a.IsImage {
			imgAsset = a
		} else {
			fileAsset = a
		}
	}

	// Define a Showcase post type with an image-only cover media field and an ordered gallery field.
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "cover", Label: "Cover", Kind: "media", Constraints: &models.Constraints{Cardinality: "one", MediaKinds: []string{"image"}}},
		{Key: "gallery", Label: "Gallery", Kind: "media", Constraints: &models.Constraints{Cardinality: "many"}},
	})
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Showcase"}, "plural": {"Showcases"}, "key": {"showcases"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()

	var pt models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	workspace := "/dashboard/content/" + pt.ID

	// Reject placing a text file into an image-only media field.
	badPayload, _ := json.Marshal(map[string]any{ids["title"]: "Bad", ids["cover"]: fileAsset.ID})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"mediaBadKind000000001"}, "changesJson": {string(badPayload)}, "clearJson": {"[]"},
	}).AssertInvalid("cover")

	badCardinality, _ := json.Marshal(map[string]any{ids["title"]: "Bad", ids["cover"]: []string{imgAsset.ID, fileAsset.ID}})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"mediaBadCount00000001"}, "changesJson": {string(badCardinality)}, "clearJson": {"[]"},
	}).AssertInvalid("cover")

	// Valid image cover + ordered gallery succeeds and increments referenceCount.
	goodPayload, _ := json.Marshal(map[string]any{
		ids["title"]:   "Launch Showcase",
		ids["cover"]:   imgAsset.ID,
		ids["gallery"]: []string{imgAsset.ID, fileAsset.ID},
	})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"mediaGood000000000001"}, "changesJson": {string(goodPayload)}, "clearJson": {"[]"},
	}).AssertValid()

	var refreshed []models.MediaAsset
	client.ActingAs(&admin).Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets", func(value []models.MediaAsset) bool { refreshed = value; return len(value) == 2 }).Etc()
	})
	for _, a := range refreshed {
		if a.ReferenceCount != 1 {
			t.Fatalf("expected referenceCount=1 for asset %s, got %d", a.Name, a.ReferenceCount)
		}
	}

	// Detaching cover from the entry leaves the library asset intact.
	var list []models.Entry
	client.ActingAs(&admin).Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { list = value; return len(value) == 1 }).Etc()
	})
	clearCover, _ := json.Marshal([]string{ids["cover"]})
	reordered, _ := json.Marshal(map[string]any{ids["gallery"]: []string{fileAsset.ID, imgAsset.ID}})
	client.ActingAs(&admin).Patch(workspace+"/"+list[0].ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {list[0].DraftID}, "operationId": {"mediaDetachCover00001"},
		"changesJson": {string(reordered)}, "clearJson": {string(clearCover)},
	}).AssertValid()
	var reopened models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + list[0].ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool {
			reopened = entry
			var gallery []string
			if err := json.Unmarshal(entry.Values[ids["gallery"]], &gallery); err != nil {
				t.Fatalf("decode gallery: %v", err)
			}
			if len(gallery) != 2 || gallery[0] != fileAsset.ID || gallery[1] != imgAsset.ID {
				t.Fatalf("unexpected gallery order: %v", gallery)
			}
			if value := string(entry.Values[ids["cover"]]); value != "" && value != "null" {
				t.Fatalf("cover was not detached: %s", value)
			}
			return true
		}).Etc()
	})
	remainingGallery, _ := json.Marshal(map[string]any{ids["gallery"]: []string{fileAsset.ID}})
	client.ActingAs(&admin).Patch(workspace+"/"+list[0].ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {reopened.DraftID}, "operationId": {"mediaClearGallery0001"},
		"changesJson": {string(remainingGallery)}, "clearJson": {"[]"},
	}).AssertValid()
	client.ActingAs(&admin).Get(workspace + "/" + list[0].ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool {
			var gallery []string
			if err := json.Unmarshal(entry.Values[ids["gallery"]], &gallery); err != nil {
				t.Fatalf("decode gallery: %v", err)
			}
			return len(gallery) == 1 && gallery[0] == fileAsset.ID
		}).Etc()
	})
	client.ActingAs(&admin).Get("/dashboard/media/assets/" + imgAsset.ID + "/file").AssertOK()

	// Deleting a globally referenced asset cleans up references safely.
	client.ActingAs(&admin).Delete("/dashboard/media/assets/" + fileAsset.ID).AssertRedirect("/dashboard/media")
	client.ActingAs(&admin).Get("/dashboard/media/assets/" + fileAsset.ID + "/file").AssertStatus(404)
}

func TestPublishedMediaCannotBeReplacedOrDeleted(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	original := tinyPNG(t, 4, 3, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	replacement := tinyPNG(t, 8, 6, color.RGBA{R: 200, G: 50, B: 50, A: 255})
	client.Upload("/dashboard/media/assets", url.Values{"name": {"Live image"}}, webtest.File{
		Field: "file", Name: "live.png", Content: original,
	}).AssertRedirect("/dashboard/media")
	var asset models.MediaAsset
	client.Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets.0", func(value models.MediaAsset) bool { asset = value; return value.ID != "" }).Etc()
	})

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
		{Key: "cover", Label: "Cover", Kind: "media", Constraints: &models.Constraints{Cardinality: "one"}},
	})
	client.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()
	ids := map[string]string{}
	for _, field := range pt.Fields {
		ids[field.Key] = field.ID
	}
	workspace := "/dashboard/content/" + pt.ID
	payload, _ := json.Marshal(map[string]any{ids["title"]: "Live article", ids["slug"]: "live-article", ids["cover"]: asset.ID})
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"mediaLiveCreate000001"}, "changesJson": {string(payload)}, "clearJson": {"[]"},
	}).AssertValid()
	var entry models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { entry = value; return value.ID != "" }).Etc()
	})
	publish := url.Values{"expectedPublished": {""}, "schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}}
	path := workspace + "/" + entry.ID
	stored, err := mediaactions.GetAsset(client.Context(), asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	disk := storage.From(client.Context())
	if err := disk.Delete(client.Context(), stored.StoragePath); err != nil {
		t.Fatal(err)
	}
	client.Post(path+"/publish", publish).AssertInvalid("form")
	corrupt := bytes.Clone(original)
	corrupt[0] ^= 1
	if err := disk.Put(client.Context(), stored.StoragePath, corrupt); err != nil {
		t.Fatal(err)
	}
	client.Post(path+"/publish", publish).AssertInvalid("form")
	client.Get(path+"/edit").AssertProp("entry.publicationState", "draft").AssertProp("entry.draftId", entry.DraftID)
	if err := disk.Put(client.Context(), stored.StoragePath, original); err != nil {
		t.Fatal(err)
	}
	client.Post(path+"/publish", publish).AssertValid()

	assertProtected := func() {
		t.Helper()
		client.Upload("/dashboard/media/assets/"+asset.ID+"/replace", nil, webtest.File{
			Field: "file", Name: "replacement.png", Content: replacement,
		}).AssertInvalid("form")
		client.Delete("/dashboard/media/assets/" + asset.ID).AssertInvalid("form")
		response := client.Get("/dashboard/media/assets/" + asset.ID + "/file").AssertOK()
		if !bytes.Equal([]byte(response.Body), original) {
			t.Fatal("published media bytes changed")
		}
		stored, err := mediaactions.GetAsset(client.Context(), asset.ID)
		if err != nil || stored.SHA256 != asset.SHA256 || stored.Width != asset.Width || stored.Height != asset.Height {
			t.Fatalf("published media metadata changed: %+v, %v", stored, err)
		}
	}
	assertProtected()

	clearCover, _ := json.Marshal([]string{ids["cover"]})
	client.Patch(workspace+"/"+entry.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "operationId": {"mediaLiveEdit0000001"},
		"changesJson": {"{}"}, "clearJson": {string(clearCover)},
	}).AssertValid()
	client.Get(workspace + "/" + entry.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { entry = value; return value.PublicationState == "modified" }).Etc()
	})
	assertProtected()

	client.Post(workspace+"/"+entry.ID+"/unpublish", url.Values{
		"expectedPublished": {entry.PublishedID},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "mode": {"keep_draft"},
	}).AssertValid()
	client.Upload("/dashboard/media/assets/"+asset.ID+"/replace", nil, webtest.File{
		Field: "file", Name: "replacement.png", Content: replacement,
	}).AssertRedirect("/dashboard/media")
	client.Delete("/dashboard/media/assets/" + asset.ID).AssertRedirect("/dashboard/media")
}
