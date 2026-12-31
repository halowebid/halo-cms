package entries

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestG04BrokenDelimiterInvalidJSONAndExcessiveNesting(t *testing.T) {
	// Broken end delimiter.
	res1 := ConvertGutenbergToLexical(`<!-- wp:paragraph --><p>Safe</p><!-- /wp:heading -->`, nil)
	if len(res1.Diagnostics) == 0 || !strings.Contains(res1.Diagnostics[0].Reason, "Unexpected Gutenberg closing comment") {
		t.Fatalf("G04: expected unexpected closing comment diagnostic, got %+v", res1.Diagnostics)
	}

	// Invalid attribute JSON.
	res2 := ConvertGutenbergToLexical(`<!-- wp:heading {"level":bad} --><h2>Hi</h2><!-- /wp:heading -->`, nil)
	if len(res2.Diagnostics) == 0 || !strings.Contains(res2.Diagnostics[0].Reason, "Invalid Gutenberg block comment") {
		t.Fatalf("G04: expected invalid attribute JSON diagnostic, got %+v", res2.Diagnostics)
	}

	// Excessive nesting exceeding maxRichTextDepth.
	var deep strings.Builder
	for i := 0; i < maxRichTextDepth+3; i++ {
		deep.WriteString(`<!-- wp:group -->`)
	}
	deep.WriteString(`<p>Too deep</p>`)
	for i := 0; i < maxRichTextDepth+3; i++ {
		deep.WriteString(`<!-- /wp:group -->`)
	}
	res3 := ConvertGutenbergToLexical(deep.String(), nil)
	if len(res3.Diagnostics) == 0 || !strings.Contains(res3.Diagnostics[0].Reason, "nesting limit exceeded") {
		t.Fatalf("G04: expected nesting limit diagnostic, got %+v", res3.Diagnostics)
	}
}

func TestG05OverlappingMarksEntitiesEmojiRTLNonbreakingSpaceAndSoftBreaks(t *testing.T) {
	source := `<!-- wp:paragraph --><p><strong>Bold <em>both</strong> italic</em> &amp; &nbsp; 👨‍👩‍👧‍👦 مرحبا بالعالم<br>Line two</p><!-- /wp:paragraph -->`
	res := ConvertGutenbergToLexical(source, nil)
	if len(res.Diagnostics) != 0 {
		t.Fatalf("G05: unexpected diagnostics: %+v", res.Diagnostics)
	}
	raw, err := json.Marshal(res.Document)
	if err != nil {
		t.Fatal(err)
	}
	htmlOut, err := RenderLexicalHTML(raw)
	if err != nil {
		t.Fatalf("G05 render: %v", err)
	}
	// Entities must not double decode, emoji & RTL preserved, soft break renders <br>.
	for _, want := range []string{"<strong>Bold </strong>", "<em><strong>both</strong></em>", "<em> italic</em>", "&amp;", "\u00a0", "👨‍👩‍👧‍👦", "مرحبا بالعالم", "<br>Line two"} {
		if !strings.Contains(htmlOut, want) {
			t.Fatalf("G05: expected %q in rendered HTML: %s", want, htmlOut)
		}
	}
}

func TestL05CrossSiteCopySanitizerFreshIDsAndReferenceGuards(t *testing.T) {
	doc := LexicalDocument{
		Root: LexicalNode{
			Type: "root", Version: 1,
			Children: []LexicalNode{
				{Type: "heading", Version: 1, Tag: "h2", Anchor: "intro-section", Children: []LexicalNode{{Type: "text", Version: 1, Text: "Intro"}}},
				{Type: "paragraph", Version: 1, Children: []LexicalNode{
					{Type: "text", Version: 1, Text: "Ref "},
					{Type: "footnote", Version: 1, NoteID: "old-fn-1", NoteText: "Source note"},
					{Type: "footnote", Version: 1, NoteID: "old-fn-1", NoteText: "Source note"},
				}},
				{Type: "image", Version: 1, AssetID: "asset-permitted", Alt: "Allowed"},
				{Type: "image", Version: 1, AssetID: "asset-other-site", Alt: "Foreign"},
				{Type: "syncedblock", Version: 1, BlockID: "blk-other-site", PinnedRevision: "rev-1"},
				{Type: "tabs", Version: 1, Children: []LexicalNode{
					{Type: "tab", Version: 1, TabID: "old-tab-1", Label: "Overview", Children: []LexicalNode{{Type: "paragraph", Version: 1, Children: []LexicalNode{{Type: "text", Version: 1, Text: "Body"}}}}},
				}},
			},
		},
	}
	raw, _ := json.Marshal(doc)
	sanitizedRaw, diags, err := SanitizeLexicalForCrossSiteCopy(raw, map[string]bool{"asset-permitted": true})
	if err != nil {
		t.Fatalf("L05 sanitize failed: %v", err)
	}
	if len(diags) != 2 {
		t.Fatalf("L05 expected 2 diagnostics (foreign image + synced block), got %v", diags)
	}
	var out LexicalDocument
	if err := json.Unmarshal(sanitizedRaw, &out); err != nil {
		t.Fatal(err)
	}
	// Heading anchor got fresh local ID; foreign image and synced block stripped; permitted image kept; both footnote refs remapped to same fresh ID.
	if out.Root.Children[0].Anchor == "intro-section" || !strings.HasPrefix(out.Root.Children[0].Anchor, "intro-section-") {
		t.Fatalf("L05 expected fresh heading anchor, got %q", out.Root.Children[0].Anchor)
	}
	fn1 := out.Root.Children[1].Children[1].NoteID
	fn2 := out.Root.Children[1].Children[2].NoteID
	if fn1 == "old-fn-1" || fn1 == "" || fn1 != fn2 {
		t.Fatalf("L05 expected remapped shared footnote ID, got %q and %q", fn1, fn2)
	}
	if strings.Contains(string(sanitizedRaw), "asset-other-site") || strings.Contains(string(sanitizedRaw), "blk-other-site") {
		t.Fatalf("L05 leaked foreign asset or synced block ID: %s", string(sanitizedRaw))
	}
	if !strings.Contains(string(sanitizedRaw), "asset-permitted") {
		t.Fatalf("L05 dropped permitted asset")
	}
	if out.Root.Children[3].Children[0].TabID == "old-tab-1" {
		t.Fatalf("L05 expected fresh tab ID")
	}
}

func TestL09TableRectangularMergeAndRejectNonRectangular(t *testing.T) {
	validTable := LexicalDocument{
		Root: LexicalNode{
			Type: "root", Version: 1,
			Children: []LexicalNode{{
				Type: "table", Version: 1,
				Children: []LexicalNode{
					{Type: "tablerow", Version: 1, Children: []LexicalNode{
						{Type: "tablecell", Version: 1, Header: 1, ColSpan: 2, Children: []LexicalNode{{Type: "paragraph", Version: 1, Children: []LexicalNode{{Type: "text", Version: 1, Text: "Merged Header"}}}}},
					}},
					{Type: "tablerow", Version: 1, Children: []LexicalNode{
						{Type: "tablecell", Version: 1, Children: []LexicalNode{{Type: "paragraph", Version: 1, Children: []LexicalNode{{Type: "text", Version: 1, Text: "Left"}}}}},
						{Type: "tablecell", Version: 1, Children: []LexicalNode{{Type: "paragraph", Version: 1, Children: []LexicalNode{{Type: "text", Version: 1, Text: "Right"}}}}},
					}},
				},
			}},
		},
	}
	validRaw, _ := json.Marshal(validTable)
	if err := ValidateLexicalDocument("article", validRaw); err != nil {
		t.Fatalf("L09: expected valid rectangular merged table to pass, got %v", err)
	}

	// Non-rectangular / overlapping merge: row 1 has 2 cols + rowSpan=2 on col 1, row 2 still has 2 cells -> 3 cols total!
	invalidTable := LexicalDocument{
		Root: LexicalNode{
			Type: "root", Version: 1,
			Children: []LexicalNode{{
				Type: "table", Version: 1,
				Children: []LexicalNode{
					{Type: "tablerow", Version: 1, Children: []LexicalNode{
						{Type: "tablecell", Version: 1, RowSpan: 2, Children: []LexicalNode{{Type: "paragraph", Version: 1, Children: []LexicalNode{{Type: "text", Version: 1, Text: "Span"}}}}},
						{Type: "tablecell", Version: 1, Children: []LexicalNode{{Type: "paragraph", Version: 1, Children: []LexicalNode{{Type: "text", Version: 1, Text: "B1"}}}}},
					}},
					{Type: "tablerow", Version: 1, Children: []LexicalNode{
						{Type: "tablecell", Version: 1, Children: []LexicalNode{{Type: "paragraph", Version: 1, Children: []LexicalNode{{Type: "text", Version: 1, Text: "B2"}}}}},
						{Type: "tablecell", Version: 1, Children: []LexicalNode{{Type: "paragraph", Version: 1, Children: []LexicalNode{{Type: "text", Version: 1, Text: "Overflow"}}}}},
					}},
				},
			}},
		},
	}
	invalidRaw, _ := json.Marshal(invalidTable)
	if err := ValidateLexicalDocument("article", invalidRaw); err == nil {
		t.Fatalf("L09: expected non-rectangular table merge to be rejected")
	}
}

func TestL17L18SharedFootnotesAndDeduplicatedHeadingAnchors(t *testing.T) {
	doc := LexicalDocument{
		Root: LexicalNode{
			Type: "root", Version: 1,
			Children: []LexicalNode{
				{Type: "toc", Version: 1, MaxDepth: 3},
				{Type: "heading", Version: 1, Tag: "h2", Anchor: "overview", Children: []LexicalNode{{Type: "text", Version: 1, Text: "Overview"}}},
				{Type: "heading", Version: 1, Tag: "h2", Anchor: "overview", Children: []LexicalNode{{Type: "text", Version: 1, Text: "Overview"}}},
				{Type: "paragraph", Version: 1, Children: []LexicalNode{
					{Type: "text", Version: 1, Text: "First"},
					{Type: "footnote", Version: 1, NoteID: "shared-note", NoteText: "Shared citation"},
					{Type: "text", Version: 1, Text: " Second"},
					{Type: "footnote", Version: 1, NoteID: "shared-note", NoteText: "Shared citation"},
				}},
			},
		},
	}
	raw, _ := json.Marshal(doc)
	htmlOut, err := RenderLexicalHTML(raw)
	if err != nil {
		t.Fatalf("L17/L18 render: %v", err)
	}
	// Duplicate heading anchors deduplicated as #overview and #overview-2 in both TOC and headings.
	if !strings.Contains(htmlOut, `id="overview"`) || !strings.Contains(htmlOut, `id="overview-2"`) {
		t.Fatalf("L18 expected deduplicated heading anchors, got: %s", htmlOut)
	}
	// Shared footnote appears only once in footnotes section even with 2 references.
	if strings.Count(htmlOut, "Shared citation") != 1 {
		t.Fatalf("L17 expected shared footnote emitted once, got: %s", htmlOut)
	}
}

func TestL20IndirectSyncedBlockCycleAndRevokedPinnedDependency(t *testing.T) {
	blockA, _ := json.Marshal(LexicalDocument{
		Root: LexicalNode{
			Type: "root", Version: 1,
			Children: []LexicalNode{{Type: "syncedblock", Version: 1, BlockID: "blk_b", PinnedRevision: "rev_b1"}},
		},
	})
	blockB, _ := json.Marshal(LexicalDocument{
		Root: LexicalNode{
			Type: "root", Version: 1,
			Children: []LexicalNode{{Type: "syncedblock", Version: 1, BlockID: "blk_a", PinnedRevision: "rev_a1"}},
		},
	})
	cyclicResolver := func(blockID, _ string) (json.RawMessage, error) {
		switch blockID {
		case "blk_a":
			return blockA, nil
		case "blk_b":
			return blockB, nil
		default:
			return nil, models.ErrNotFound
		}
	}

	// Graph validator catches indirect cycle blk_a -> blk_b -> blk_a.
	err := ValidateSyncedBlockGraph("blk_a", blockA, cyclicResolver)
	if err == nil || !errors.Is(err, models.ErrInvalid) || !strings.Contains(err.Error(), "blk_a -> blk_b -> blk_a") {
		t.Fatalf("L20: expected cycle path error from ValidateSyncedBlockGraph, got %v", err)
	}

	// RenderLexicalHTMLWithResolver also refuses to recurse infinitely and reports the cycle!
	docWithCycle, _ := json.Marshal(LexicalDocument{
		Root: LexicalNode{
			Type: "root", Version: 1,
			Children: []LexicalNode{{Type: "syncedblock", Version: 1, BlockID: "blk_a", PinnedRevision: "rev_a1"}},
		},
	})
	_, err = RenderLexicalHTMLWithResolver(docWithCycle, cyclicResolver)
	if err == nil || !strings.Contains(err.Error(), "Circular synced block reference") {
		t.Fatalf("L20: expected RenderLexicalHTMLWithResolver cycle error, got %v", err)
	}

	// Revoked access to a pinned dependency withholds its content instead of disclosing it.
	revokedResolver := func(_, _ string) (json.RawMessage, error) {
		return nil, models.ErrForbidden
	}
	htmlOut, err := RenderLexicalHTMLWithResolver(docWithCycle, revokedResolver)
	if err != nil {
		t.Fatalf("L20 revoked render should withhold gracefully, got %v", err)
	}
	if strings.Contains(htmlOut, "blk_b") {
		t.Fatalf("L20 revoked pinned dependency must not disclose nested content: %s", htmlOut)
	}
}
