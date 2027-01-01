package feature_test

import (
	"encoding/json"
	"image/color"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestRichTextLexicalValidationPresetsAndHTMLRender(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Editorial"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	client.ActingAs(&admin).Upload("/dashboard/media/assets", url.Values{"name": {"Inline Photo"}}, webtest.File{
		Field: "file", Name: "inline.png", Content: tinyPNG(t, 5, 5, color.RGBA{R: 50, G: 100, B: 220, A: 255}),
	}).AssertRedirect("/dashboard/media")

	var assets []models.MediaAsset
	client.ActingAs(&admin).Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets", func(value []models.MediaAsset) bool { assets = value; return len(value) == 1 }).Etc()
	})
	imgAsset := assets[0]

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "summary", Label: "Summary", Kind: "richtext", Required: true, Constraints: &models.Constraints{EditorPreset: "compact"}},
		{Key: "body", Label: "Body", Kind: "richtext", Required: true, Constraints: &models.Constraints{EditorPreset: "article"}},
	})
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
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

	emptyDoc := entries.LexicalDocument{Root: entries.LexicalNode{
		Type:     "root",
		Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "   "}}}},
	}}
	compactOK := entries.LexicalDocument{Root: entries.LexicalNode{
		Type:     "root",
		Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Short intro", Format: 1}}}},
	}}
	compactBadHeading := entries.LexicalDocument{Root: entries.LexicalNode{
		Type:     "root",
		Children: []entries.LexicalNode{{Type: "heading", Tag: "h2", Children: []entries.LexicalNode{{Type: "text", Text: "Not allowed"}}}},
	}}
	badLink := entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{{
			Type:     "paragraph",
			Children: []entries.LexicalNode{{Type: "link", URL: "javascript:alert(1)", Children: []entries.LexicalNode{{Type: "text", Text: "Click"}}}},
		}},
	}}

	// Empty paragraph tree fails required validation.
	payload1, _ := json.Marshal(map[string]any{ids["title"]: "Empty", ids["summary"]: emptyDoc, ids["body"]: compactOK})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"rtEmpty00000000000001"}, "changesJson": {string(payload1)}, "clearJson": {"[]"},
	}).AssertInvalid("summary")

	// Heading inside compact preset is rejected.
	payload2, _ := json.Marshal(map[string]any{ids["title"]: "BadPreset", ids["summary"]: compactBadHeading, ids["body"]: compactOK})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"rtPreset0000000000001"}, "changesJson": {string(payload2)}, "clearJson": {"[]"},
	}).AssertInvalid("summary")

	// javascript: link is rejected.
	payload3, _ := json.Marshal(map[string]any{ids["title"]: "BadLink", ids["summary"]: compactOK, ids["body"]: badLink})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"rtBadLink000000000001"}, "changesJson": {string(payload3)}, "clearJson": {"[]"},
	}).AssertInvalid("body")

	var invalidChanges map[string]json.RawMessage
	if err := json.Unmarshal(payload3, &invalidChanges); err != nil {
		t.Fatal(err)
	}
	for _, node := range []entries.LexicalNode{
		{Type: "paragraph", Version: 99},
		{Type: "root"},
		{Type: "unknown"},
		{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Bad mark", Format: 1.5}}},
		{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Bad mark", Format: 1024}}},
		{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Hidden", Children: compactOK.Root.Children}}},
		{Type: "table", Children: compactOK.Root.Children},
		{Type: "listitem", Children: compactOK.Root.Children},
	} {
		body := entries.LexicalDocument{Root: entries.LexicalNode{Type: "root", Children: []entries.LexicalNode{compactOK.Root.Children[0], node}}}
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		invalidChanges[ids["body"]] = encoded
		changes, err := json.Marshal(invalidChanges)
		if err != nil {
			t.Fatal(err)
		}
		client.ActingAs(&admin).Post(workspace, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {"invalidRichNode000001"}, "changesJson": {string(changes)}, "clearJson": {"[]"},
		}).AssertInvalid("body")
	}
	for _, invalidBody := range []string{`[]`, `null`} {
		invalidChanges[ids["body"]] = json.RawMessage(invalidBody)
		changes, err := json.Marshal(invalidChanges)
		if err != nil {
			t.Fatal(err)
		}
		response := client.ActingAs(&admin).Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"empty-blocks-check"}, "changesJson": {string(changes)}, "clearJson": {"[]"}})
		if invalidBody == "null" {
			response.AssertInvalid("form")
		} else {
			response.AssertInvalid("body")
		}
		client.AssertDatabaseCount("content_revisions", 0)
	}
	malformed := []struct {
		name string
		body string
	}{
		{"heading level 7", `{"type":"heading","tag":"h7","children":[{"type":"text","text":"Heading"}]}`},
		{"unknown block", `{"type":"unknown"}`},
		{"image without an asset", `{"type":"image","alt":"Missing"}`},
		{"missing text", `{"type":"paragraph","children":[{"type":"text"}]}`},
		{"null text", `{"type":"paragraph","children":[{"type":"text","text":null}]}`},
		{"missing code text", `{"type":"code","children":[{"type":"code-highlight"}]}`},
		{"nested link", `{"type":"paragraph","children":[{"type":"link","url":"/one","children":[{"type":"link","url":"/two","children":[{"type":"text","text":"Link"}]}]}]}`},
		{"empty list", `{"type":"list","listType":"bullet","children":[]}`},
		{"invalid format", `{"type":"paragraph","children":[{"type":"text","text":"Bad","format":1.5}]}`},
	}
	for _, tc := range malformed {
		t.Run(tc.name, func(t *testing.T) {
			invalidChanges[ids["body"]] = json.RawMessage(`{"root":{"type":"root","children":[` + tc.body + `]}}`)
			changes, err := json.Marshal(invalidChanges)
			if err != nil {
				t.Fatal(err)
			}
			client.ActingAs(&admin).Post(workspace, url.Values{
				"schemaRevision": {pt.CandidateID}, "operationId": {"invalidRichNode000001"}, "changesJson": {string(changes)}, "clearJson": {"[]"},
			}).AssertInvalid("body").AssertInvalidMessage("body", "children[0]")
			client.AssertDatabaseCount("content_revisions", 0)
		})
	}
	client.AssertDatabaseCount("content_revisions", 0)

	validEmptyText := json.RawMessage(`{"root":{"type":"root","children":[{"type":"paragraph","children":[{"type":"text","text":""}]},{"type":"code","children":[{"type":"code-highlight","text":""}]}]}}`)
	if err := entries.ValidateLexicalDocument("article", validEmptyText); err != nil {
		t.Fatalf("empty text is valid: %v", err)
	}

	// Rich article with heading, list, quote, link, code, table, and image saves cleanly and tracks media reference.
	richBody := entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "heading", Tag: "h2", Children: []entries.LexicalNode{{Type: "text", Text: "Section <One>"}}},
			{Type: "paragraph", Children: []entries.LexicalNode{
				{Type: "text", Text: "Bold ", Format: 1},
				{Type: "link", URL: "https://example.com", Children: []entries.LexicalNode{{Type: "text", Text: "Link"}}},
			}},
			{Type: "list", ListType: "bullet", Children: []entries.LexicalNode{
				{Type: "listitem", Children: []entries.LexicalNode{{Type: "text", Text: "Item 1"}}},
			}},
			{Type: "quote", Children: []entries.LexicalNode{{Type: "text", Text: "Wise words"}}},
			{Type: "code", Children: []entries.LexicalNode{{Type: "code-highlight", Text: "fmt.Println(1)"}}},
			{Type: "table", Children: []entries.LexicalNode{
				{Type: "tablerow", Children: []entries.LexicalNode{
					{Type: "tablecell", Header: 1, Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Col"}}}}},
				}},
			}},
			{Type: "image", AssetID: imgAsset.ID, Alt: "Inline photo", Caption: "Caption"},
		},
	}}

	payload4, _ := json.Marshal(map[string]any{ids["title"]: "Rich Story", ids["summary"]: compactOK, ids["body"]: richBody})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"rtGood000000000000001"}, "changesJson": {string(payload4)}, "clearJson": {"[]"},
	}).AssertValid()

	// Embedded image asset is tracked in media references.
	client.ActingAs(&admin).Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets", func(value []models.MediaAsset) bool {
			return len(value) == 1 && value[0].ReferenceCount == 1
		}).Etc()
	})

	// HTML renderer escapes text and renders semantic HTML.
	rawBody, _ := json.Marshal(richBody)
	rendered, err := entries.RenderLexicalHTML(rawBody)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h2>Section &lt;One&gt;</h2>", "<strong>Bold </strong>", `href="https://example.com"`, "<ul><li>Item 1</li></ul>", "<blockquote>Wise words</blockquote>", "<pre><code>fmt.Println(1)</code></pre>", "<table><tbody><tr><th><p>Col</p></th></tr></tbody></table>", `<figcaption>Caption</figcaption>`} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected rendered HTML to contain %q, got %s", want, rendered)
		}
	}
}
