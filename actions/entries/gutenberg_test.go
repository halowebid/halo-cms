package entries

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestConvertGutenbergToLexicalRoundTripAndDiagnostics(t *testing.T) {
	wpContent := `
<!-- wp:heading {"level":2} -->
<h2>Welcome to Halo</h2>
<!-- /wp:heading -->

<!-- wp:paragraph -->
<p>Read <strong>bold</strong>, <em>italic</em>, <code>inline()</code>, and <a href="https://example.com/docs">docs</a>.</p>
<!-- /wp:paragraph -->

<!-- wp:list {"ordered":true} -->
<ol><li>First item</li><li>Second item</li></ol>
<!-- /wp:list -->

<!-- wp:quote -->
<blockquote class="wp-block-quote"><p>Keep content portable.</p></blockquote>
<!-- /wp:quote -->

<!-- wp:code -->
<pre class="wp-block-code"><code>fmt.Println("hi")</code></pre>
<!-- /wp:code -->

<!-- wp:table -->
<figure class="wp-block-table"><table><thead><tr><th>Plan</th><th>Price</th></tr></thead><tbody><tr><td>Starter</td><td>$10</td></tr></tbody></table></figure>
<!-- /wp:table -->

<!-- wp:image {"id":42} -->
<figure class="wp-block-image"><img src="https://legacy.example/wp-content/uploads/hero.png" alt="Hero photo"/><figcaption>Launch day</figcaption></figure>
<!-- /wp:image -->

<!-- wp:separator /-->

<!-- wp:embed {"url":"https://example.com/widget"} -->
<figure class="wp-block-embed">Unsupported widget</figure>
<!-- /wp:embed -->
`

	result := ConvertGutenbergToLexical(wpContent, map[string]string{
		"https://legacy.example/wp-content/uploads/hero.png": "assetNanoId0000000001",
	})

	if len(result.Diagnostics) != 1 || result.Diagnostics[0].BlockName != "core/embed" {
		t.Fatalf("expected 1 diagnostic for core/embed, got %+v", result.Diagnostics)
	}

	encoded, err := json.Marshal(result.Document)
	if err != nil {
		t.Fatal(err)
	}

	field := models.Field{
		Key:         "body",
		Kind:        "richtext",
		Constraints: &models.Constraints{EditorPreset: "page"},
	}
	if _, msg := validateRichTextValue(field, encoded); msg != "" {
		t.Fatalf("converted Lexical JSON failed page preset validation: %s", msg)
	}

	rendered, err := RenderLexicalHTML(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<h2>Welcome to Halo</h2>",
		"<strong>bold</strong>",
		"<em>italic</em>",
		"<code>inline()</code>",
		`href="https://example.com/docs"`,
		"<ol><li>First item</li><li>Second item</li></ol>",
		"<blockquote>Keep content portable.</blockquote>",
		`<pre><code>fmt.Println(&#34;hi&#34;)</code></pre>`,
		"<table><tbody><tr><th><p>Plan</p></th><th><p>Price</p></th></tr><tr><td><p>Starter</p></td><td><p>$10</p></td></tr></tbody></table>",
		`/dashboard/media/assets/assetNanoId0000000001/file`,
		`alt="Hero photo"`,
		"<figcaption>Launch day</figcaption>",
		"<hr>",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected rendered HTML to contain %q, got %s", want, rendered)
		}
	}
}

func TestConvertGutenbergReportsUnmappedImagesAndStripsUnsafeLinks(t *testing.T) {
	wpContent := `
<!-- wp:paragraph -->
<p><a href="javascript:alert(1)">Bad link</a> and safe text</p>
<!-- /wp:paragraph -->
<!-- wp:image -->
<figure><img src="https://legacy.example/missing.png" alt="Missing"/></figure>
<!-- /wp:image -->
`
	result := ConvertGutenbergToLexical(wpContent, nil)
	if len(result.Diagnostics) != 1 || result.Diagnostics[0].BlockName != "core/image" {
		t.Fatalf("expected unmapped image diagnostic, got %+v", result.Diagnostics)
	}
	encoded, _ := json.Marshal(result.Document)
	rendered, err := RenderLexicalHTML(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rendered, "javascript:") {
		t.Fatalf("unsafe javascript link must not survive conversion: %s", rendered)
	}
	if !strings.Contains(rendered, "safe text") {
		t.Fatalf("expected safe text preserved, got %s", rendered)
	}
}

func TestGutenbergContainerOrder(t *testing.T) {
	source := `<!-- wp:group --><div><p>Before</p>
<!-- wp:group --><div><!-- wp:heading --><h2>Middle</h2><!-- /wp:heading -->
<!-- wp:separator /--></div><!-- /wp:group -->
<!-- wp:columns --><div><!-- wp:column --><div><!-- wp:paragraph --><p>After</p><!-- /wp:paragraph --></div><!-- /wp:column --></div><!-- /wp:columns -->
<p>Last</p></div><!--  /wp:group  -->`
	result := ConvertGutenbergToLexical(source, nil)
	if len(result.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", result.Diagnostics)
	}
	encoded, err := json.Marshal(result.Document)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := RenderLexicalHTML(encoded)
	if err != nil || rendered != "<p>Before</p><h2>Middle</h2><hr><p>After</p><p>Last</p>" {
		t.Fatalf("unexpected block order: %s (%v)", rendered, err)
	}
}

func TestGutenbergInvalidDelimiters(t *testing.T) {
	for _, source := range []string{
		`<!-- wp:list --><li>One</li><!-- /wp:list-item -->`,
		`<!-- wp:paragraph --><p>Incomplete</p><!-- /wp:paragraph`,
		`<!-- wp:group --><!-- wp:paragraph --><!-- /wp:group --><!-- /wp:paragraph -->`,
		`<!-- wp:heading {bad} --><h2>Invalid</h2><!-- /wp:heading -->`,
		`<!-- /wp:paragraph -->`,
		strings.Repeat(`<!-- wp:group -->`, 20) + strings.Repeat(`<!-- /wp:group -->`, 20),
	} {
		result := ConvertGutenbergToLexical(source, nil)
		if len(result.Diagnostics) == 0 {
			t.Errorf("missing diagnostic for %s", source)
		}
	}
}

func TestGutenbergMixedClassicPlacements(t *testing.T) {
	source := `Intro<p>Garden <strong>House</strong></p><img src="/garden.jpg" alt="Garden"><p>Rooms</p><img src="/missing.jpg"><img src="/missing.jpg">End`
	result := ConvertGutenbergToLexical(source, map[string]string{"/garden.jpg": "garden"})
	if len(result.Diagnostics) != 2 {
		t.Fatalf("expected both missing placements, got %+v", result.Diagnostics)
	}
	nodes := result.Document.Root.Children
	if len(nodes) != 5 || nodes[0].Children[0].Text != "Intro" || nodes[1].Children[1].Text != "House" || nodes[2].AssetID != "garden" || nodes[3].Children[0].Text != "Rooms" || nodes[4].Children[0].Text != "End" {
		t.Fatalf("lost mixed content: %+v", nodes)
	}
}

func TestGutenbergNestedListsStartNumberingQuoteCiteVerseAndAnchorsG06G07G10(t *testing.T) {
	source := `
<!-- wp:heading {"level":2} -->
<h2 id="overview-section">Overview Section</h2>
<!-- /wp:heading -->

<!-- wp:list {"ordered":true,"start":4} -->
<ol start="4">
  <li>Fourth item<ul><li>Nested bullet A</li><li>Nested bullet B</li></ul></li>
  <li>Fifth item</li>
</ol>
<!-- /wp:list -->

<!-- wp:quote -->
<blockquote class="wp-block-quote"><p>First quote paragraph.</p><p>Second quote paragraph.</p><cite>Ada Lovelace</cite></blockquote>
<!-- /wp:quote -->

<!-- wp:verse -->
<pre class="wp-block-verse">Line one
Line two with <em>emphasis</em></pre>
<!-- /wp:verse -->

<!-- wp:code -->
<pre class="wp-block-code"><code>&lt;script&gt;alert("inert")&lt;/script&gt;</code></pre>
<!-- /wp:code -->
`
	result := ConvertGutenbergToLexical(source, nil)
	if len(result.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", result.Diagnostics)
	}
	encoded, err := json.Marshal(result.Document)
	if err != nil {
		t.Fatal(err)
	}
	field := models.Field{Key: "body", Kind: "richtext", Constraints: &models.Constraints{EditorPreset: "article"}}
	if _, msg := validateRichTextValue(field, encoded); msg != "" {
		t.Fatalf("converted Lexical JSON failed article validation: %s", msg)
	}
	rendered, err := RenderLexicalHTML(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<h2 id="overview-section">Overview Section</h2>`,
		`<ol start="4"><li>Fourth item<ul><li>Nested bullet A</li><li>Nested bullet B</li></ul></li><li>Fifth item</li></ol>`,
		`<blockquote>First quote paragraph.<br>Second quote paragraph.<br><em>Ada Lovelace</em></blockquote>`,
		`<p>Line one<br>Line two with <em>emphasis</em></p>`,
		`<pre><code>&lt;script&gt;alert(&#34;inert&#34;)&lt;/script&gt;</code></pre>`,
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected rendered HTML to contain %q, got %s", want, rendered)
		}
	}
	if strings.Contains(rendered, "<script>") {
		t.Fatalf("G07: escaped script in code block must remain inert HTML: %s", rendered)
	}
}

func TestGutenbergSyncedPatternCycleShortcodesDynamicBlocksAndXSSStrippingG12G13G14(t *testing.T) {
	// G12: Synced pattern expansion + circular pattern cycle detection (10 -> 20 -> 10).
	patterns := map[string]string{
		"10": `<!-- wp:paragraph --><p>From pattern 10</p><!-- /wp:paragraph --><!-- wp:block {"ref":20} /-->`,
		"20": `<!-- wp:paragraph --><p>From pattern 20</p><!-- /wp:paragraph --><!-- wp:block {"ref":10} /-->`,
	}
	cycleSource := `<!-- wp:block {"ref":10} /-->`
	cycleRes := ConvertGutenbergToLexicalWithPatterns(cycleSource, nil, patterns)
	foundCycleDiag := false
	for _, d := range cycleRes.Diagnostics {
		if d.BlockName == "core/block" && strings.Contains(d.Reason, "10 -> 20 -> 10") {
			foundCycleDiag = true
		}
	}
	if !foundCycleDiag {
		t.Fatalf("G12: expected cycle dependency path diagnostic (10 -> 20 -> 10), got %+v", cycleRes.Diagnostics)
	}

	// G13: Self-closing dynamic query, form shortcode, and unknown plugin block must produce 3 diagnostics.
	g13Source := `
<!-- wp:query {"queryId":1} /-->
<!-- wp:shortcode -->[contact-form-7 id="99"]<!-- /wp:shortcode -->
<!-- wp:acme/pricing-widget {"plan":"pro"} /-->
`
	g13Res := ConvertGutenbergToLexical(g13Source, nil)
	if len(g13Res.Diagnostics) != 3 {
		t.Fatalf("G13: expected 3 diagnostics for query, shortcode, and unknown block, got %d: %+v", len(g13Res.Diagnostics), g13Res.Diagnostics)
	}

	// G14: Strip script tags, event handlers, and unsafe styles while preserving safe prose.
	g14Source := `<p onclick="evil()" style="color:expression(alert(1))">Safe prose</p><script>window.pwn=1</script><style>body{display:none}</style><p>Trailing prose</p>[gravityform id="7"]`
	g14Res := ConvertGutenbergToLexical(g14Source, nil)
	encoded, _ := json.Marshal(g14Res.Document)
	rendered, err := RenderLexicalHTML(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"<script", "window.pwn", "onclick", "expression(", "display:none"} {
		if strings.Contains(rendered, forbidden) {
			t.Fatalf("G14: unsafe content %q survived sanitization in rendered HTML: %s", forbidden, rendered)
		}
	}
	if !strings.Contains(rendered, "Safe prose") || !strings.Contains(rendered, "Trailing prose") {
		t.Fatalf("G14: safe prose must be preserved: %s", rendered)
	}
	hasRawHTMLDiag, hasShortcodeDiag := false, false
	for _, d := range g14Res.Diagnostics {
		if d.BlockName == "raw-html" {
			hasRawHTMLDiag = true
		}
		if d.BlockName == "shortcode" {
			hasShortcodeDiag = true
		}
	}
	if !hasRawHTMLDiag || !hasShortcodeDiag {
		t.Fatalf("G14/G13: expected raw-html and inline shortcode diagnostics, got %+v", g14Res.Diagnostics)
	}
}
