package feature_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/authoring"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestAdvancedAuthoringPresetsTablesEmbedsAndHTML(t *testing.T) {
	// Embed URL normalization enforces strict provider allowlist without suffix guessing.
	if prov, id, start, ok := entries.NormalizeEmbedURL("https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=42s"); !ok || prov != "youtube" || id != "dQw4w9WgXcQ" || start != 42 {
		t.Fatalf("expected valid youtube embed, got prov=%q id=%q start=%d ok=%v", prov, id, start, ok)
	}
	if prov, id, _, ok := entries.NormalizeEmbedURL("https://vimeo.com/123456789"); !ok || prov != "vimeo" || id != "123456789" {
		t.Fatalf("expected valid vimeo embed, got prov=%q id=%q ok=%v", prov, id, ok)
	}
	for _, bad := range []string{
		"https://youtube.com.evil.example/watch?v=dQw4w9WgXcQ",
		"https://evil-vimeo.com/123456789",
		"javascript:alert(1)",
		"<iframe src='https://youtube.com/embed/dQw4w9WgXcQ'></iframe>",
	} {
		if _, _, _, ok := entries.NormalizeEmbedURL(bad); ok {
			t.Fatalf("expected spoofed/unsafe embed URL %q to be rejected", bad)
		}
	}

	// Preset narrowing: compact rejects article/page nodes; article rejects page-only nodes.
	calloutDoc := entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "callout", Intent: "warning", Title: "Heads up", Children: []entries.LexicalNode{
				{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Check dates."}}},
			}},
		},
	}}
	calloutJSON, _ := json.Marshal(calloutDoc)
	if err := entries.ValidateLexicalDocument("compact", calloutJSON); err == nil {
		t.Fatal("expected compact preset to reject callout node")
	}
	if err := entries.ValidateLexicalDocument("article", calloutJSON); err != nil {
		t.Fatalf("expected article preset to allow callout node, got %v", err)
	}

	embedDoc := entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "embed", Provider: "youtube", EmbedID: "dQw4w9WgXcQ", Title: "Walkthrough", StartSeconds: 15},
		},
	}}
	embedJSON, _ := json.Marshal(embedDoc)
	if err := entries.ValidateLexicalDocument("article", embedJSON); err == nil {
		t.Fatal("expected article preset to reject page-only embed node")
	}
	if err := entries.ValidateLexicalDocument("page", embedJSON); err != nil {
		t.Fatalf("expected page preset to allow embed node, got %v", err)
	}

	// Reject malformed table spans (non-rectangular rows and overhanging rowSpan).
	badTableRect, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{{
			Type: "table",
			Children: []entries.LexicalNode{
				{Type: "tablerow", Children: []entries.LexicalNode{
					{Type: "tablecell", ColSpan: 2, Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Wide"}}}}},
				}},
				{Type: "tablerow", Children: []entries.LexicalNode{
					{Type: "tablecell", Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Short"}}}}},
				}},
			},
		}},
	}})
	if err := entries.ValidateLexicalDocument("article", badTableRect); err == nil {
		t.Fatal("expected non-rectangular table to be rejected")
	}

	badTableRowSpan, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{{
			Type: "table",
			Children: []entries.LexicalNode{
				{Type: "tablerow", Children: []entries.LexicalNode{
					{Type: "tablecell", RowSpan: 3, Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Overflow"}}}}},
				}},
			},
		}},
	}})
	if err := entries.ValidateLexicalDocument("article", badTableRowSpan); err == nil {
		t.Fatal("expected overhanging rowSpan to be rejected")
	}

	// Reject nested tabs inside a tab panel.
	nestedTabs, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{{
			Type: "tabs",
			Children: []entries.LexicalNode{{
				Type: "tab", TabID: "outer", Label: "Outer",
				Children: []entries.LexicalNode{{
					Type: "tabs",
					Children: []entries.LexicalNode{{
						Type: "tab", TabID: "inner", Label: "Inner",
						Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "No"}}}},
					}},
				}},
			}},
		}},
	}})
	if err := entries.ValidateLexicalDocument("page", nestedTabs); err == nil {
		t.Fatal("expected nested tabs to be rejected")
	}

	// Empty TOC without headings is omitted from public HTML (G6/L18).
	emptyTOCDoc, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "toc", Scope: "page", MaxDepth: 3},
			{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Body only."}}},
		},
	}})
	emptyTOCHTML, err := entries.RenderLexicalHTML(emptyTOCDoc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(emptyTOCHTML, "halo-toc") || strings.Contains(emptyTOCHTML, "<nav") {
		t.Fatalf("expected TOC without headings to be omitted, got %s", emptyTOCHTML)
	}

	// Full Appendix G page renders accessible initial HTML with zero JS, zero iframes, and zero scripts.
	fullPage := entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "toc", Scope: "page", MaxDepth: 3},
			{Type: "heading", Tag: "h2", Anchor: "overview", Children: []entries.LexicalNode{{Type: "text", Text: "Overview"}}},
			{Type: "paragraph", Children: []entries.LexicalNode{
				{Type: "text", Text: "Verified claim"},
				{Type: "footnote", NoteID: "src-1", NoteText: "Primary registry 2026."},
			}},
			{Type: "callout", Intent: "tip", Title: "Editor Tip", Children: []entries.LexicalNode{
				{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Use stable anchors."}}},
			}},
			{Type: "table", Children: []entries.LexicalNode{
				{Type: "tablerow", Children: []entries.LexicalNode{
					{Type: "tablecell", Header: 1, ColSpan: 2, Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Summary"}}}}},
				}},
				{Type: "tablerow", Children: []entries.LexicalNode{
					{Type: "tablecell", Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "A"}}}}},
					{Type: "tablecell", Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "B"}}}}},
				}},
			}},
			{Type: "columns", Ratio: "50-50", Children: []entries.LexicalNode{
				{Type: "column", Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Left"}}}}},
				{Type: "column", Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Right"}}}}},
			}},
			{Type: "accordion", Children: []entries.LexicalNode{
				{Type: "accordionitem", ItemID: "faq-1", Summary: "How does it work?", Children: []entries.LexicalNode{
					{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Without client JS."}}},
				}},
			}},
			{Type: "tabs", Children: []entries.LexicalNode{
				{Type: "tab", TabID: "spec", Label: "Specs", Children: []entries.LexicalNode{
					{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "120 sqm"}}},
				}},
			}},
			{Type: "embed", Provider: "youtube", EmbedID: "dQw4w9WgXcQ", Title: "Property Tour", StartSeconds: 30},
		},
	}}
	fullPageJSON, _ := json.Marshal(fullPage)
	if err := entries.ValidateLexicalDocument("page", fullPageJSON); err != nil {
		t.Fatalf("expected full Appendix G page to validate, got %v", err)
	}
	rendered, err := entries.RenderLexicalHTML(fullPageJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<nav class="halo-toc" aria-label="Table of contents">`,
		`<a href="#overview">Overview</a>`,
		`<h2 id="overview">Overview</h2>`,
		`<sup><a id="fnref-1" href="#fn-1">[1]</a></sup>`,
		`<section class="halo-footnotes" aria-label="Footnotes">`,
		`Primary registry 2026.`,
		`<aside class="halo-callout" data-intent="tip" aria-label="Editor Tip">`,
		`<th colspan="2">`,
		`<div class="halo-columns" data-ratio="50-50">`,
		`<details id="acc-faq-1"><summary>How does it work?</summary>`,
		`<div role="tabpanel" id="tab-spec" aria-label="Specs">`,
		`data-embed-provider="youtube"`,
		`data-consent="required"`,
		`https://www.youtube.com/watch?v=dQw4w9WgXcQ&amp;t=30s`,
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected rendered HTML to contain %q, got:\n%s", want, rendered)
		}
	}
	for _, forbidden := range []string{"<iframe", "<script", `role="alert"`} {
		if strings.Contains(rendered, forbidden) {
			t.Fatalf("expected rendered HTML to exclude %q, got:\n%s", forbidden, rendered)
		}
	}
}

func TestAdvancedAuthoringSyncedBlocksCyclesAndRevocation(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Editorial"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	v1Payload, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Published Disclaimer v1"}}},
		},
	}})

	createResp := client.ActingAs(&admin).Post("/dashboard/synced-blocks", url.Values{
		"name":        {"Legal Disclaimer"},
		"locale":      {"en"},
		"payloadJson": {string(v1Payload)},
	}).AssertStatus(http.StatusCreated)
	var blockA models.SyncedBlock
	if err := json.Unmarshal([]byte(createResp.Body), &blockA); err != nil {
		t.Fatal(err)
	}

	// Public resolution fails before publish.
	adminScope := models.AccessScope{FullAdmin: true, CanManageContent: true, CanPublishContent: true, Actor: admin.Email}
	if _, _, err := authoring.ResolveSyncedBlock(client.Context(), adminScope, blockA.ID, "", true, nil); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected unpublished synced block to be hidden from public resolution, got %v", err)
	}

	// Publish block A, then edit draft to v2: published payload stays v1!
	pubResp := client.ActingAs(&admin).Post("/dashboard/synced-blocks/"+blockA.ID+"/publish", url.Values{}).AssertOK()
	var publishedA models.SyncedBlock
	if err := json.Unmarshal([]byte(pubResp.Body), &publishedA); err != nil {
		t.Fatal(err)
	}
	if publishedA.PublishedRevision == "" {
		t.Fatal("expected publishedRevision after publish")
	}

	v2Payload, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Unapproved Draft v2"}}},
		},
	}})
	updResp := client.ActingAs(&admin).Patch("/dashboard/synced-blocks/"+blockA.ID, url.Values{
		"name":        {"Legal Disclaimer"},
		"payloadJson": {string(v2Payload)},
	}).AssertOK()
	var updatedA models.SyncedBlock
	if err := json.Unmarshal([]byte(updResp.Body), &updatedA); err != nil {
		t.Fatal(err)
	}
	if updatedA.PublishedRevision != publishedA.PublishedRevision {
		t.Fatal("expected draft edit to keep publishedRevision pinned")
	}
	pubResolved, _, err := authoring.ResolveSyncedBlock(client.Context(), adminScope, blockA.ID, publishedA.PublishedRevision, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pubResolved), "Published Disclaimer v1") || strings.Contains(string(pubResolved), "Unapproved Draft v2") {
		t.Fatalf("expected public resolution to return published v1 only, got %s", string(pubResolved))
	}

	// Revoked access scope fails resolution even with a pinned revision (L20).
	revokedScope := models.AccessScope{Actor: "former@example.com"}
	if _, _, err := authoring.ResolveSyncedBlock(client.Context(), revokedScope, blockA.ID, publishedA.PublishedRevision, false, nil); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("expected revoked access to block synced block resolution, got %v", err)
	}

	// Detach returns an independent copy of the approved content.
	detachResp := client.ActingAs(&admin).Post("/dashboard/synced-blocks/"+blockA.ID+"/detach", url.Values{}).AssertOK()
	if !strings.Contains(detachResp.Body, "Published Disclaimer v1") {
		t.Fatalf("expected detached copy to contain published text, got %s", detachResp.Body)
	}

	// Create block B referencing block A, then attempt to make A reference B -> indirect cycle rejected!
	refAPayload, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "syncedblock", BlockID: blockA.ID, PinnedRevision: publishedA.PublishedRevision},
		},
	}})
	createB := client.ActingAs(&admin).Post("/dashboard/synced-blocks", url.Values{
		"name":        {"Wrapper Block"},
		"payloadJson": {string(refAPayload)},
	}).AssertStatus(http.StatusCreated)
	var blockB models.SyncedBlock
	if err := json.Unmarshal([]byte(createB.Body), &blockB); err != nil {
		t.Fatal(err)
	}

	cyclePayload, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "syncedblock", BlockID: blockB.ID},
		},
	}})
	client.ActingAs(&admin).Patch("/dashboard/synced-blocks/"+blockA.ID, url.Values{
		"name":        {"Legal Disclaimer"},
		"payloadJson": {string(cyclePayload)},
	}).AssertInvalid("payload")
}

func TestAdvancedAuthoringCommentsSuggestionsAndCollaboration(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Editorial"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
		{Key: "body", Label: "Body", Kind: "richtext", Required: true, Constraints: &models.Constraints{EditorPreset: "page"}},
	})
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Guide"}, "plural": {"Guides"}, "key": {"guides"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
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

	initialBody := entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "heading", Tag: "h2", Anchor: "intro-sec", Children: []entries.LexicalNode{{Type: "text", Text: "Intro Phrase"}}},
			{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Intro Phrase repeated elsewhere."}}},
		},
	}}
	changes, _ := json.Marshal(map[string]any{ids["title"]: "Guide One", ids["slug"]: "guide-one", ids["body"]: initialBody})
	client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"advAuthCreate00000001"}, "changesJson": {string(changes)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID string
	client.ActingAs(&admin).Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	// 1. Anchored private review comment stays outside public HTML and moves to unplaced when anchored block is deleted.
	commentResp := client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/anchored-comments", url.Values{
		"fieldId":   {ids["body"]},
		"anchorId":  {"intro-sec"},
		"quoteText": {"Intro Phrase"},
		"body":      {"PRIVATE REVIEW NOTE: verify statistics"},
	}).AssertStatus(http.StatusCreated)
	var comment models.EditorialComment
	if err := json.Unmarshal([]byte(commentResp.Body), &comment); err != nil {
		t.Fatal(err)
	}
	if !comment.Placed || comment.AnchorID != "intro-sec" {
		t.Fatalf("expected placed anchored comment, got %+v", comment)
	}

	// Publish and verify public page never leaks private comments.
	var draftRevID string
	client.ActingAs(&admin).Get("/dashboard/content/" + pt.ID + "/" + docID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.draftId", func(v string) bool { draftRevID = v; return v != "" }).Etc()
	})
	client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision":    {pt.CandidateID},
		"expectedDraft":     {draftRevID},
		"expectedPublished": {""},
	}).AssertValid()
	publicHTML := client.Get("/content/guides/guide-one").AssertOK().Body
	if strings.Contains(publicHTML, "PRIVATE REVIEW NOTE") {
		t.Fatal("private anchored comment leaked into public HTML")
	}

	// Delete the anchored heading (even though "Intro Phrase" still appears in another paragraph) -> comment becomes unplaced!
	editedBody, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Intro Phrase repeated elsewhere."}}},
		},
	}})
	unplaced, err := authoring.ReconcileCommentAnchors(client.Context(), docID, "", ids["body"], editedBody)
	if err != nil {
		t.Fatal(err)
	}
	if unplaced != 1 {
		t.Fatalf("expected 1 unplaced comment after deleting anchored block, got %d", unplaced)
	}
	comments, err := authoring.ListAnchoredComments(client.Context(), docID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].Placed {
		t.Fatalf("expected comment to be marked placed=false, got %+v", comments)
	}

	// 2. Tracked suggestions lifecycle (create -> accept -> audit).
	suggResp := client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/suggestions", url.Values{
		"fieldId":      {ids["body"]},
		"anchorId":     {"intro-sec"},
		"baseRevision": {draftRevID},
		"kind":         {"replace"},
		"originalText": {"Intro Phrase"},
		"proposedText": {"Executive Summary"},
	}).AssertStatus(http.StatusCreated)
	var sugg models.EditorialSuggestion
	if err := json.Unmarshal([]byte(suggResp.Body), &sugg); err != nil {
		t.Fatal(err)
	}
	if sugg.Status != "open" {
		t.Fatalf("expected open suggestion, got %+v", sugg)
	}
	resSugg := client.ActingAs(&admin).Patch("/dashboard/content/"+pt.ID+"/"+docID+"/suggestions/"+sugg.ID, url.Values{
		"decision": {"accept"},
	}).AssertOK()
	var accepted models.EditorialSuggestion
	if err := json.Unmarshal([]byte(resSugg.Body), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.Status != "accepted" || accepted.ResolvedBy == "" {
		t.Fatalf("expected accepted suggestion with resolvedBy, got %+v", accepted)
	}

	// 3. Collaboration sessions: viewer cannot edit, independent paragraph edits converge, conflicts surface, revocation blocks writes.
	viewerJoin := client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/collab/join", url.Values{
		"fieldId": {ids["body"]}, "role": {"viewer"}, "cursorPath": {"root.0"},
	}).AssertStatus(http.StatusCreated)
	var viewerSess models.CollabSession
	_ = json.Unmarshal([]byte(viewerJoin.Body), &viewerSess)

	editorJoin := client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/collab/join", url.Values{
		"fieldId": {ids["body"]}, "role": {"editor"}, "cursorPath": {"root.1"},
	}).AssertStatus(http.StatusCreated)
	var editorSess models.CollabSession
	_ = json.Unmarshal([]byte(editorJoin.Body), &editorSess)

	// Presence shows both active sessions.
	presenceResp := client.ActingAs(&admin).Get("/dashboard/content/" + pt.ID + "/" + docID + "/collab/presence?fieldId=" + ids["body"]).AssertOK()
	if !strings.Contains(presenceResp.Body, viewerSess.ID) || !strings.Contains(presenceResp.Body, editorSess.ID) {
		t.Fatalf("expected both active sessions in presence, got %s", presenceResp.Body)
	}

	baseJSON, _ := json.Marshal(map[string]string{"p1": "Alpha", "p2": "Beta"})
	currJSON, _ := json.Marshal(map[string]string{"p1": "Alpha updated by A", "p2": "Beta"})
	incIndependentJSON, _ := json.Marshal(map[string]string{"p1": "Alpha", "p2": "Beta updated by B"})
	incConflictJSON, _ := json.Marshal(map[string]string{"p1": "Alpha conflicting edit by B", "p2": "Beta"})

	// Viewer cannot submit edits.
	client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/collab/merge", url.Values{
		"sessionId": {viewerSess.ID}, "baseJson": {string(baseJSON)}, "currentJson": {string(currJSON)}, "incomingJson": {string(incIndependentJSON)},
	}).AssertStatus(http.StatusForbidden)

	// Editor independent paragraph edits converge cleanly!
	mergeOK := client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/collab/merge", url.Values{
		"sessionId": {editorSess.ID}, "baseJson": {string(baseJSON)}, "currentJson": {string(currJSON)}, "incomingJson": {string(incIndependentJSON)},
	}).AssertOK()
	var merged models.ParagraphMergeResult
	_ = json.Unmarshal([]byte(mergeOK.Body), &merged)
	if !merged.Converged || merged.Merged["p1"] != "Alpha updated by A" || merged.Merged["p2"] != "Beta updated by B" {
		t.Fatalf("expected converged paragraph merge, got %+v", merged)
	}

	// Same-paragraph concurrent edits produce an explicit conflict without silent clobbering.
	mergeConflict := client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/collab/merge", url.Values{
		"sessionId": {editorSess.ID}, "baseJson": {string(baseJSON)}, "currentJson": {string(currJSON)}, "incomingJson": {string(incConflictJSON)},
	}).AssertOK()
	var conflicted models.ParagraphMergeResult
	_ = json.Unmarshal([]byte(mergeConflict.Body), &conflicted)
	if conflicted.Converged || len(conflicted.Conflicts) != 1 || conflicted.Conflicts[0].ParagraphKey != "p1" {
		t.Fatalf("expected explicit conflict on p1, got %+v", conflicted)
	}

	// Revoke editor session -> immediate disconnect; heartbeat and subsequent merge fail with 403.
	client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/collab/revoke", url.Values{
		"sessionId": {editorSess.ID},
	}).AssertOK()
	client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/collab/heartbeat", url.Values{
		"sessionId": {editorSess.ID}, "cursorPath": {"root.2"},
	}).AssertStatus(http.StatusForbidden)
	client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID+"/"+docID+"/collab/merge", url.Values{
		"sessionId": {editorSess.ID}, "baseJson": {string(baseJSON)}, "currentJson": {string(currJSON)}, "incomingJson": {string(incIndependentJSON)},
	}).AssertStatus(http.StatusForbidden)

	presenceAfter := client.ActingAs(&admin).Get("/dashboard/content/" + pt.ID + "/" + docID + "/collab/presence?fieldId=" + ids["body"]).AssertOK()
	if strings.Contains(presenceAfter.Body, editorSess.ID) {
		t.Fatalf("expected revoked session to disappear from active presence, got %s", presenceAfter.Body)
	}
}

func TestAdvancedAuthoringPresetNarrowingBlocked(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Editorial"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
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

	// Save a record containing an article-only callout node.
	articleBody := entries.LexicalDocument{Root: entries.LexicalNode{
		Type: "root",
		Children: []entries.LexicalNode{
			{Type: "callout", Intent: "note", Title: "Gallery note", Children: []entries.LexicalNode{
				{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Existing rich content"}}},
			}},
		},
	}}
	changes, _ := json.Marshal(map[string]any{ids["title"]: "Rich Article", ids["body"]: articleBody})
	client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"l01Create000000000001"}, "changesJson": {string(changes)}, "clearJson": {"[]"},
	}).AssertValid()

	// Narrow candidate preset from article -> compact; save candidate succeeds, activation is BLOCKED with affected record details (L01)!
	narrowedFields := append([]models.Field(nil), pt.Fields...)
	for i := range narrowedFields {
		if narrowedFields[i].Key == "body" {
			narrowedFields[i].Constraints = &models.Constraints{EditorPreset: "compact"}
		}
	}
	narrowedJSON, _ := json.Marshal(narrowedFields)
	client.ActingAs(&admin).Patch(postTypesPath+"/"+pt.ID, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"},
		"candidateId": {pt.CandidateID}, "activeId": {pt.CandidateID}, "fieldsJson": {string(narrowedJSON)},
	}).AssertValid()

	var updatedPT models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { updatedPT = value; return value.ID != "" }).Etc()
	})
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {updatedPT.CandidateID}, "activeId": {updatedPT.ActiveID},
	}).AssertInvalid("form")
}

func TestAdvancedAuthoringScaleFixtures(t *testing.T) {
	// G10 / L30 Fixture 1: 5,000-word article with 20 images, headings, and TOC.
	wordChunk := strings.Repeat("editorial ", 50) // 50 words per paragraph
	fixture1Nodes := make([]entries.LexicalNode, 0, 140)
	fixture1Nodes = append(fixture1Nodes, entries.LexicalNode{Type: "toc", Scope: "page", MaxDepth: 3})
	for i := 0; i < 100; i++ {
		if i%10 == 0 {
			fixture1Nodes = append(fixture1Nodes, entries.LexicalNode{
				Type: "heading", Tag: "h2", Anchor: fmt.Sprintf("sec-%d", i/10+1),
				Children: []entries.LexicalNode{{Type: "text", Text: fmt.Sprintf("Section %d", i/10+1)}},
			})
		}
		fixture1Nodes = append(fixture1Nodes, entries.LexicalNode{
			Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: wordChunk}},
		})
		if i%5 == 0 {
			fixture1Nodes = append(fixture1Nodes, entries.LexicalNode{
				Type: "image", AssetID: fmt.Sprintf("asset_%02d", i/5+1), Alt: fmt.Sprintf("Photo %d", i/5+1),
			})
		}
	}
	f1JSON, err := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{Type: "root", Children: fixture1Nodes}})
	if err != nil {
		t.Fatal(err)
	}
	start1 := time.Now()
	if err := entries.ValidateLexicalDocument("article", f1JSON); err != nil {
		t.Fatalf("fixture 1 validation failed: %v", err)
	}
	html1, err := entries.RenderLexicalHTML(f1JSON)
	if err != nil {
		t.Fatalf("fixture 1 HTML render failed: %v", err)
	}
	dur1 := time.Since(start1)
	if !strings.Contains(html1, `class="halo-toc"`) || strings.Count(html1, "<img ") != 20 {
		t.Fatalf("expected TOC and 20 images in fixture 1 HTML")
	}

	// G10 / L30 Fixture 2: 50,000-word article with 500 blocks (headings, paragraphs, callouts, tables, footnotes, code).
	hundredWords := strings.Repeat("publishing ", 100)
	fixture2Nodes := make([]entries.LexicalNode, 0, 505)
	fixture2Nodes = append(fixture2Nodes, entries.LexicalNode{Type: "toc", Scope: "page", MaxDepth: 4})
	for i := 0; i < 500; i++ {
		switch {
		case i%50 == 0:
			fixture2Nodes = append(fixture2Nodes, entries.LexicalNode{
				Type: "heading", Tag: "h2", Anchor: fmt.Sprintf("chapter-%d", i/50+1),
				Children: []entries.LexicalNode{{Type: "text", Text: fmt.Sprintf("Chapter %d", i/50+1)}},
			})
		case i%40 == 0:
			fixture2Nodes = append(fixture2Nodes, entries.LexicalNode{
				Type: "callout", Intent: "note", Title: fmt.Sprintf("Note %d", i),
				Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: hundredWords}}}},
			})
		case i%45 == 0:
			fixture2Nodes = append(fixture2Nodes, entries.LexicalNode{
				Type: "table",
				Children: []entries.LexicalNode{
					{Type: "tablerow", Children: []entries.LexicalNode{
						{Type: "tablecell", Header: 1, Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Metric"}}}}},
						{Type: "tablecell", Header: 1, Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Value"}}}}},
					}},
					{Type: "tablerow", Children: []entries.LexicalNode{
						{Type: "tablecell", Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Rows"}}}}},
						{Type: "tablecell", Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: fmt.Sprintf("%d", i)}}}}},
					}},
				},
			})
		default:
			fixture2Nodes = append(fixture2Nodes, entries.LexicalNode{
				Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: hundredWords}},
			})
		}
	}
	f2JSON, err := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{Type: "root", Children: fixture2Nodes}})
	if err != nil {
		t.Fatal(err)
	}
	start2 := time.Now()
	if err := entries.ValidateLexicalDocument("page", f2JSON); err != nil {
		t.Fatalf("fixture 2 validation failed: %v", err)
	}
	html2, err := entries.RenderLexicalHTML(f2JSON)
	if err != nil {
		t.Fatalf("fixture 2 HTML render failed: %v", err)
	}
	dur2 := time.Since(start2)
	if len(html2) < 400_000 {
		t.Fatalf("expected large rendered HTML for 50k-word fixture, got %d bytes", len(html2))
	}
	t.Logf("G10/L30 scale timings: 5k-word/20-img=%s (%d bytes HTML), 50k-word/500-block=%s (%d bytes HTML)", dur1, len(html1), dur2, len(html2))
}
