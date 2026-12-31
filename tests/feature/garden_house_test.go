package feature_test

import (
	"encoding/json"
	"image/color"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestGardenHouseMixedContentRecovery(t *testing.T) {
	const password = "sufficiently long password"
	const imageURL = "https://legacy.example/garden-house.png"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"SETUP_TOKEN": setupToken, "AUTH_MODE": "on", "DATABASE_URL": "sqlite::memory:",
	}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"garden@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Garden House"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "garden@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Upload("/dashboard/media/assets", url.Values{"name": {"Garden"}}, webtest.File{
		Field: "file", Name: "garden.png", Content: tinyPNG(t, 5, 5, color.RGBA{R: 30, G: 120, B: 60, A: 255}),
	}).AssertRedirect("/dashboard/media")
	var assets []models.MediaAsset
	client.ActingAs(&admin).Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets", func(value []models.MediaAsset) bool { assets = value; return len(value) == 1 }).Etc()
	})

	fields, err := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "body", Label: "Body", Kind: "richtext", Required: true, Constraints: &models.Constraints{EditorPreset: "article"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fields)},
	}).AssertValid()
	var pt models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()
	ids := map[string]string{}
	for _, field := range pt.Fields {
		ids[field.Key] = field.ID
	}
	if ids["title"] == "" || ids["body"] == "" {
		t.Fatalf("missing field IDs: %+v", ids)
	}

	const source = `<!-- wp:heading {"level":2} --><h2>Garden House</h2><!-- /wp:heading -->
<!-- wp:paragraph --><p>Welcome to the <strong>garden</strong>.</p><!-- /wp:paragraph -->
<!-- wp:paragraph --><p>The flowers open each morning.</p><!-- /wp:paragraph -->
<!-- wp:list --><ul><li>Plant seeds</li><li>Water beds</li></ul><!-- /wp:list -->
<!-- wp:image --><figure><img src="https://legacy.example/garden-house.png" alt="Garden beds"/><figcaption>Spring garden</figcaption></figure><!-- /wp:image -->`
	converted := entries.ConvertGutenbergToLexical(source, map[string]string{imageURL: assets[0].ID})
	if len(converted.Diagnostics) != 0 {
		t.Fatalf("conversion diagnostics: %+v", converted.Diagnostics)
	}
	encode := func(value interface{}) json.RawMessage {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var original entries.LexicalDocument
	if err := json.Unmarshal(encode(converted.Document), &original); err != nil {
		t.Fatal(err)
	}
	workspace := "/dashboard/content/" + pt.ID
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"gardenCreate000000001"},
		"changesJson": {string(encode(map[string]json.RawMessage{ids["title"]: encode("Garden House"), ids["body"]: encode(original)}))}, "clearJson": {"[]"},
	}).AssertValid()
	var list []models.Entry
	client.ActingAs(&admin).Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { list = value; return len(value) == 1 }).Etc()
	})
	docID := list[0].ID
	var first models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + docID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { first = value; return value.DraftID != "" }).Etc()
	})
	var edited entries.LexicalDocument
	if err := json.Unmarshal(first.Values[ids["body"]], &edited); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, edited) {
		t.Fatalf("reopened document differs from conversion: %+v", edited)
	}
	if len(edited.Root.Children) < 3 || len(edited.Root.Children[2].Children) != 1 || edited.Root.Children[2].Children[0].Text != "The flowers open each morning." {
		t.Fatalf("unexpected paragraph: %+v", edited.Root.Children)
	}
	edited.Root.Children[2].Children[0].Text = "The flowers open at sunrise."
	client.ActingAs(&admin).Patch(workspace+"/"+docID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {first.DraftID}, "operationId": {"gardenEdit00000000001"},
		"changesJson": {string(encode(map[string]json.RawMessage{ids["body"]: encode(edited)}))}, "clearJson": {"[]"},
	}).AssertValid()
	var current models.Entry
	var revisions []models.EntryRevision
	client.ActingAs(&admin).Get(workspace + "/" + docID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { current = value; return value.DraftID != first.DraftID }).
			Where("revisions", func(value []models.EntryRevision) bool { revisions = value; return len(value) == 2 }).Etc()
	})
	var saved entries.LexicalDocument
	if err := json.Unmarshal(current.Values[ids["body"]], &saved); err != nil || !reflect.DeepEqual(saved, edited) {
		t.Fatalf("edited document differs: %+v, err=%v", saved, err)
	}
	if revisions[1].ID != first.DraftID || !revisions[0].Current {
		t.Fatalf("unexpected revisions: %+v", revisions)
	}
	client.ActingAs(&admin).Get(workspace + "/" + docID + "/preview?revision=" + current.DraftID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("document", func(document entries.RenderedDocument) bool {
			if !document.IsPreview || document.Title != "Garden House" {
				return false
			}
			for _, field := range document.Fields {
				if field.Key != "body" {
					continue
				}
				for _, want := range []string{"<h2>Garden House</h2>", "<strong>garden</strong>", "The flowers open at sunrise.", "<ul><li>Plant seeds</li><li>Water beds</li></ul>", `/dashboard/media/assets/` + assets[0].ID + `/file`, `alt="Garden beds"`, "<figcaption>Spring garden</figcaption>"} {
					if !strings.Contains(field.HTML, want) {
						t.Errorf("preview missing %q: %s", want, field.HTML)
						return false
					}
				}
				return true
			}
			return false
		}).Etc()
	})
	client.ActingAs(&admin).Post(workspace+"/"+docID+"/revisions/"+first.DraftID+"/restore", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {current.DraftID}, "operationId": {"gardenRestore00000001"},
	}).AssertValid()
	var restored models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + docID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { restored = value; return value.Title == "Garden House" }).
			Where("revisions", func(value []models.EntryRevision) bool { revisions = value; return len(value) == 3 }).Etc()
	})
	if restored.DraftID == first.DraftID || restored.DraftID == current.DraftID || revisions[0].ID != restored.DraftID || !revisions[0].Current || revisions[0].Origin != "restore_revision" || revisions[0].ParentID != current.DraftID {
		t.Fatalf("restore did not create a new draft: entry=%+v revisions=%+v", restored, revisions)
	}
	var recovered entries.LexicalDocument
	if err := json.Unmarshal(restored.Values[ids["body"]], &recovered); err != nil || !reflect.DeepEqual(recovered, original) {
		t.Fatalf("restored document differs: %+v, err=%v", recovered, err)
	}
}
