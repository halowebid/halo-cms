package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestEditorValidationLinksMalformedNodesAndSanitizationE02E03E10E17E28(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)

	pt := createAndActivateType(t, auth, "Post", "Posts", "posts", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "notes", Label: "Notes", Kind: "textarea"},
		{Key: "body", Label: "Body", Kind: "richtext", Required: true, Constraints: &models.Constraints{EditorPreset: "article"}},
	})
	titleID := pt.Fields[0].ID
	notesID := pt.Fields[1].ID
	bodyID := pt.Fields[2].ID

	// 1. E02 + E10 + E28: Save literal "**sale**", safe links (https, http, mailto, tel, /guide, #start),
	//    and literal HTML/script examples in a code block.
	validBody := map[string]any{
		"root": map[string]any{
			"type":    "root",
			"version": 1,
			"children": []any{
				map[string]any{
					"type": "paragraph", "version": 1,
					"children": []any{
						map[string]any{"type": "text", "version": 1, "text": "**sale** "},
						map[string]any{"type": "link", "version": 1, "url": "https://example.com", "children": []any{map[string]any{"type": "text", "version": 1, "text": "web"}}},
						map[string]any{"type": "link", "version": 1, "url": "http://example.com", "children": []any{map[string]any{"type": "text", "version": 1, "text": "http"}}},
						map[string]any{"type": "link", "version": 1, "url": "mailto:team@example.com", "children": []any{map[string]any{"type": "text", "version": 1, "text": "mail"}}},
						map[string]any{"type": "link", "version": 1, "url": "tel:+15551234567", "children": []any{map[string]any{"type": "text", "version": 1, "text": "phone"}}},
						map[string]any{"type": "link", "version": 1, "url": "/guide", "children": []any{map[string]any{"type": "text", "version": 1, "text": "rel"}}},
						map[string]any{"type": "link", "version": 1, "url": "#start", "children": []any{map[string]any{"type": "text", "version": 1, "text": "frag"}}},
					},
				},
				map[string]any{
					"type": "code", "version": 1, "language": "html",
					"children": []any{
						map[string]any{"type": "text", "version": 1, "text": `<script>alert("xss")</script><img src=x onerror=alert(1)>`},
					},
				},
			},
		},
	}

	initVals, _ := json.Marshal(map[string]any{
		titleID: "**sale**",
		notesID: "**sale**\nsecond line",
		bodyID:  validBody,
	})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"e02-create"}, "changesJson": {string(initVals)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})
	saved, err := entries.Get(ctx, scope, pt.ID, docID, "")
	if err != nil {
		t.Fatalf("get saved entry: %v", err)
	}

	// E02: Literal **sale** stays literal across plain text, notes, and Blocks (not silently parsed to <strong>).
	if !strings.Contains(string(saved.Values[titleID]), "**sale**") || !strings.Contains(string(saved.Values[bodyID]), "**sale**") {
		t.Fatalf("expected literal **sale** preserved in title and blocks: title=%s body=%s", saved.Values[titleID], saved.Values[bodyID])
	}

	// E28: Rendered HTML escapes script/onerror tags so output is completely inert while preserving code text.
	rendered, err := entries.BuildDraftPreview(ctx, scope, pt.ID, docID, "", saved.DraftID)
	if err != nil {
		t.Fatalf("build preview: %v", err)
	}
	var bodyHTML string
	for _, f := range rendered.Fields {
		if f.Key == "body" {
			bodyHTML = f.HTML
		}
	}
	if strings.Contains(bodyHTML, "<script>") || strings.Contains(bodyHTML, "<img ") {
		t.Fatalf("rendered HTML did not escape active script/img tags: %s", bodyHTML)
	}
	if !strings.Contains(bodyHTML, "&lt;script&gt;") || !strings.Contains(bodyHTML, `href="tel:+15551234567"`) || !strings.Contains(bodyHTML, `href="/guide"`) || !strings.Contains(bodyHTML, `href="#start"`) {
		t.Fatalf("rendered HTML missing escaped code or safe links: %s", bodyHTML)
	}

	// 2. E03: Empty placeholder paragraph MUST NOT satisfy required richtext field; bare array rejected!
	blankPara := map[string]any{
		"root": map[string]any{
			"type": "root", "version": 1,
			"children": []any{
				map[string]any{
					"type": "paragraph", "version": 1,
					"children": []any{map[string]any{"type": "text", "version": 1, "text": "   "}},
				},
			},
		},
	}
	blankVals, _ := json.Marshal(map[string]any{bodyID: blankPara})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {saved.DraftID}, "operationId": {"e03-blank"}, "changesJson": {string(blankVals)}, "clearJson": {"[]"},
	}).AssertInvalid()

	bareArrVals, _ := json.Marshal(map[string]any{bodyID: []any{map[string]any{"type": "paragraph"}}})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {saved.DraftID}, "operationId": {"e03-arr"}, "changesJson": {string(bareArrVals)}, "clearJson": {"[]"},
	}).AssertInvalid()

	// 3. E10: Unsafe URL schemes rejected on server write.
	for i, badURL := range []string{
		"javascript:alert(1)",
		"vbscript:msgbox(1)",
		"data:text/html,<script>alert(1)</script>",
		"ftp://files.example.com/a.zip",
		"//evil.example/phish",
	} {
		badDoc := map[string]any{
			"root": map[string]any{
				"type": "root", "version": 1,
				"children": []any{
					map[string]any{
						"type": "paragraph", "version": 1,
						"children": []any{
							map[string]any{"type": "link", "version": 1, "url": badURL, "children": []any{map[string]any{"type": "text", "version": 1, "text": "bad"}}},
						},
					},
				},
			},
		}
		badVals, _ := json.Marshal(map[string]any{titleID: "Should Not Mutate", bodyID: badDoc})
		auth.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
			"schemaRevision": {pt.CandidateID}, "expectedDraft": {saved.DraftID},
			"operationId": {"e10-bad-url-" + string(rune('a'+i))},
			"changesJson": {string(badVals)}, "clearJson": {"[]"},
		}).AssertInvalid()
	}

	// 4. E17: Malformed blocks directly submitted: h7, unknown block, nested link, empty list, invalid format -> all rejected with zero partial write!
	malformedCases := []struct {
		op   string
		node any
	}{
		{"e17-h7", map[string]any{"type": "heading", "version": 1, "tag": "h7", "children": []any{map[string]any{"type": "text", "version": 1, "text": "Bad H7"}}}},
		{"e17-unknown", map[string]any{"type": "raw_html_widget", "version": 1}},
		{"e17-nested-link", map[string]any{
			"type": "paragraph", "version": 1,
			"children": []any{
				map[string]any{
					"type": "link", "version": 1, "url": "https://example.com",
					"children": []any{
						map[string]any{"type": "link", "version": 1, "url": "https://nested.example.com", "children": []any{map[string]any{"type": "text", "version": 1, "text": "nested"}}},
					},
				},
			},
		}},
		{"e17-empty-list", map[string]any{"type": "list", "version": 1, "listType": "bullet", "children": []any{}}},
		{"e17-bad-format", map[string]any{
			"type": "paragraph", "version": 1,
			"children": []any{map[string]any{"type": "text", "version": 1, "text": "bad format", "format": 999}},
		}},
	}
	for _, tc := range malformedCases {
		badDoc := map[string]any{
			"root": map[string]any{"type": "root", "version": 1, "children": []any{tc.node}},
		}
		badVals, _ := json.Marshal(map[string]any{titleID: "Mutated Title " + tc.op, bodyID: badDoc})
		auth.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
			"schemaRevision": {pt.CandidateID}, "expectedDraft": {saved.DraftID},
			"operationId": {tc.op}, "changesJson": {string(badVals)}, "clearJson": {"[]"},
		}).AssertInvalid()
	}

	// Verify ZERO partial write occurred after all rejected writes!
	afterAll, _ := entries.Get(ctx, scope, pt.ID, docID, "")
	if afterAll.DraftID != saved.DraftID || afterAll.Title != "**sale**" {
		t.Fatalf("malformed editor writes mutated saved entry: before=%q after=%q title=%q", saved.DraftID, afterAll.DraftID, afterAll.Title)
	}
}
