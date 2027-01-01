package entries

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/halowebid/halo-cms/models"
)

const (
	maxRichTextDepth  = 16
	maxRichTextNodes  = 5000
	maxTableRows      = 200
	maxTableCols      = 40
	maxTableCellTotal = 2000
)

var (
	youtubeIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	vimeoIDPattern    = regexp.MustCompile(`^[0-9]{4,16}$`)
	anchorSlugPattern = regexp.MustCompile(`[^a-z0-9-]+`)
	stableIDPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

type LexicalDocument struct {
	Root LexicalNode `json:"root"`
}

type LexicalNode struct {
	Type           string        `json:"type"`
	Version        int           `json:"version,omitempty"`
	Text           string        `json:"text,omitempty"`
	Format         any           `json:"format,omitempty"`
	Tag            string        `json:"tag,omitempty"`
	Anchor         string        `json:"anchor,omitempty"`
	ListType       string        `json:"listType,omitempty"`
	Start          int           `json:"start,omitempty"`
	URL            string        `json:"url,omitempty"`
	Target         string        `json:"target,omitempty"`
	Language       string        `json:"language,omitempty"`
	AssetID        string        `json:"assetId,omitempty"`
	Alt            string        `json:"alt,omitempty"`
	Caption        string        `json:"caption,omitempty"`
	Header         int           `json:"headerState,omitempty"`
	ColSpan        int           `json:"colSpan,omitempty"`
	RowSpan        int           `json:"rowSpan,omitempty"`
	Intent         string        `json:"intent,omitempty"`
	Title          string        `json:"title,omitempty"`
	NoteID         string        `json:"noteId,omitempty"`
	NoteText       string        `json:"noteText,omitempty"`
	Scope          string        `json:"scope,omitempty"`
	MaxDepth       int           `json:"maxDepth,omitempty"`
	Ratio          string        `json:"ratio,omitempty"`
	ItemID         string        `json:"itemId,omitempty"`
	Summary        string        `json:"summary,omitempty"`
	TabID          string        `json:"tabId,omitempty"`
	Label          string        `json:"label,omitempty"`
	Provider       string        `json:"provider,omitempty"`
	EmbedID        string        `json:"embedId,omitempty"`
	StartSeconds   int           `json:"startSeconds,omitempty"`
	BlockID        string        `json:"blockId,omitempty"`
	PinnedRevision string        `json:"pinnedRevision,omitempty"`
	Children       []LexicalNode `json:"children,omitempty"`
}

// A missing text property and an explicit empty string decode to the same Go string.
// Check presence only after the document passes the depth and node limits.
type lexicalTextShape struct {
	Type     string             `json:"type"`
	Text     *string            `json:"text"`
	Children []lexicalTextShape `json:"children"`
}

func (node lexicalTextShape) missingText() string {
	if (node.Type == "text" || node.Type == "code-highlight") && node.Text == nil {
		return "text is required."
	}
	for i, child := range node.Children {
		if msg := child.missingText(); msg != "" {
			return fmt.Sprintf("children[%d]: %s", i, msg)
		}
	}
	return ""
}

func presetFor(c *models.Constraints) string {
	if c != nil && c.EditorPreset != "" {
		return c.EditorPreset
	}
	return "article"
}

func allowedRichTextNode(preset, nodeType string) bool {
	switch nodeType {
	case "root", "paragraph", "text", "linebreak", "link":
		return true
	case "heading", "list", "listitem", "quote", "code", "code-highlight",
		"table", "tablerow", "tablecell", "image", "callout", "footnote", "toc":
		return preset == "article" || preset == "page"
	case "horizontalrule", "columns", "column", "accordion", "accordionitem",
		"tabs", "tab", "embed", "syncedblock":
		return preset == "page"
	default:
		return false
	}
}

func validateRichTextURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 || strings.ContainsAny(trimmed, "\\\r\n\t\x00") {
		return false
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "#") {
		return !strings.HasPrefix(trimmed, "//")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https", "http":
		return parsed.Host != ""
	case "mailto", "tel":
		return strings.TrimSpace(parsed.Opaque) != ""
	default:
		return false
	}
}

// NormalizeEmbedURL extracts an allowlisted YouTube or Vimeo embed identifier without raw HTML or suffix guessing.
func NormalizeEmbedURL(raw string) (provider, embedID string, startSeconds int, ok bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil {
		return "", "", 0, false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", "", 0, false
	}
	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "youtube.com", "www.youtube.com", "m.youtube.com", "youtube-nocookie.com", "www.youtube-nocookie.com":
		id := parsed.Query().Get("v")
		if id == "" && strings.HasPrefix(parsed.Path, "/embed/") {
			id = strings.TrimPrefix(parsed.Path, "/embed/")
			id = strings.Split(id, "/")[0]
		}
		if id == "" && strings.HasPrefix(parsed.Path, "/shorts/") {
			id = strings.TrimPrefix(parsed.Path, "/shorts/")
			id = strings.Split(id, "/")[0]
		}
		if !youtubeIDPattern.MatchString(id) {
			return "", "", 0, false
		}
		start := parseEmbedStart(parsed.Query().Get("t"))
		if start == 0 {
			start = parseEmbedStart(parsed.Query().Get("start"))
		}
		return "youtube", id, start, true
	case "youtu.be":
		id := strings.TrimPrefix(parsed.Path, "/")
		id = strings.Split(id, "/")[0]
		if !youtubeIDPattern.MatchString(id) {
			return "", "", 0, false
		}
		return "youtube", id, parseEmbedStart(parsed.Query().Get("t")), true
	case "vimeo.com", "www.vimeo.com", "player.vimeo.com":
		path := strings.Trim(parsed.Path, "/")
		path = strings.TrimPrefix(path, "video/")
		id := strings.Split(path, "/")[0]
		if !vimeoIDPattern.MatchString(id) {
			return "", "", 0, false
		}
		return "vimeo", id, 0, true
	default:
		return "", "", 0, false
	}
}

func parseEmbedStart(raw string) int {
	raw = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(raw), "s"))
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func ValidateLexicalDocument(preset string, raw json.RawMessage) error {
	if preset == "" {
		preset = "page"
	}
	_, msg := validateRichTextValue(models.Field{Constraints: &models.Constraints{EditorPreset: preset}}, raw)
	if msg != "" {
		return &models.ValidationError{
			Message: msg,
			Fields:  map[string][]string{"payload": {msg}},
		}
	}
	return nil
}

func validateRichTextValue(field models.Field, raw json.RawMessage) (json.RawMessage, string) {
	var doc LexicalDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, "Invalid rich text format."
	}
	if doc.Root.Type != "root" {
		return nil, "The rich text document is incomplete."
	}
	preset := presetFor(field.Constraints)
	count := 0
	if msg := validateLexicalNode(doc.Root, preset, 0, &count, false); msg != "" {
		return nil, msg
	}
	var shape struct {
		Root lexicalTextShape `json:"root"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return nil, "Invalid rich text format."
	}
	if msg := shape.Root.missingText(); msg != "" {
		return nil, msg
	}
	return raw, ""
}

func validateLexicalNode(node LexicalNode, preset string, depth int, count *int, insideTabs bool) string {
	if depth > maxRichTextDepth {
		return "Rich text content exceeds maximum nesting depth."
	}
	*count++
	if *count > maxRichTextNodes {
		return "Rich text content exceeds maximum node limit."
	}
	if node.Version < 0 || node.Version > 1 {
		return "This editor does not support the node version."
	}
	if !allowedRichTextNode(preset, node.Type) {
		return fmt.Sprintf("Rich text node %q is not allowed by the %s preset.", node.Type, preset)
	}
	switch node.Type {
	case "text", "code-highlight":
		if node.Format != nil {
			bits, ok := node.Format.(float64)
			if !ok || bits < 0 || bits > 31 || bits != float64(int(bits)) {
				return "This editor does not support the text format."
			}
		}
	case "heading":
		switch node.Tag {
		case "h1", "h2", "h3", "h4", "h5", "h6":
		default:
			return "Heading nodes must use tags h1 through h6."
		}
		if node.Anchor != "" && !stableIDPattern.MatchString(node.Anchor) {
			return "Heading anchors must use letters, digits, hyphens, or underscores."
		}
	case "link":
		if node.Target != "" && node.Target != "_self" && node.Target != "_blank" {
			return "Open the link in this tab or a new tab."
		}
		if !validateRichTextURL(node.URL) {
			return "Link URLs must use https, http, mailto, tel, or a safe relative path."
		}
	case "list":
		if node.ListType != "bullet" && node.ListType != "number" && node.ListType != "check" {
			return "List nodes must use bullet, number, or check listType."
		}
		if node.Start < 0 {
			return "List start number must be non-negative."
		}
		if len(node.Children) == 0 {
			return "List nodes must contain at least one list item."
		}
	case "image":
		if strings.TrimSpace(node.AssetID) == "" || len(node.AssetID) > 64 {
			return "Image blocks must reference a valid media library asset."
		}
	case "table":
		if msg := validateTableGrid(node); msg != "" {
			return msg
		}
	case "tablecell":
		if node.ColSpan < 0 || node.RowSpan < 0 {
			return "Table cell spans must be positive integers."
		}
	case "callout":
		switch node.Intent {
		case "note", "tip", "warning", "important":
		default:
			return "Callout intent must be note, tip, warning, or important."
		}
		if len(strings.TrimSpace(node.Title)) > 160 {
			return "Callout title must be 160 characters or fewer."
		}
	case "footnote":
		if !stableIDPattern.MatchString(strings.TrimSpace(node.NoteID)) {
			return "Footnotes require a stable noteId."
		}
		if strings.TrimSpace(node.NoteText) == "" || len(node.NoteText) > 2000 {
			return "Footnotes require non-empty noteText up to 2000 characters."
		}
	case "toc":
		if node.Scope != "" && node.Scope != "page" && node.Scope != "section" {
			return "Table of contents scope must be page or section."
		}
		if node.MaxDepth != 0 && (node.MaxDepth < 2 || node.MaxDepth > 6) {
			return "Table of contents maxDepth must be between 2 and 6."
		}
	case "columns":
		expected := 0
		switch node.Ratio {
		case "50-50", "66-33", "33-66":
			expected = 2
		case "33-33-33":
			expected = 3
		default:
			return "Columns ratio must be 50-50, 66-33, 33-66, or 33-33-33."
		}
		if len(node.Children) != expected {
			return fmt.Sprintf("Columns with ratio %s must contain exactly %d column children.", node.Ratio, expected)
		}
	case "accordion":
		if len(node.Children) == 0 {
			return "Accordion blocks must contain at least one item."
		}
		seen := map[string]bool{}
		for _, child := range node.Children {
			id := strings.TrimSpace(child.ItemID)
			if !stableIDPattern.MatchString(id) || seen[id] {
				return "Each accordion item requires a unique stable itemId."
			}
			if strings.TrimSpace(child.Summary) == "" || len(child.Summary) > 200 {
				return "Each accordion item requires a summary up to 200 characters."
			}
			seen[id] = true
		}
	case "tabs":
		if insideTabs {
			return "Tabs cannot be nested inside another tabs container."
		}
		if len(node.Children) == 0 {
			return "Tabs blocks must contain at least one tab."
		}
		seenIDs := map[string]bool{}
		seenLabels := map[string]bool{}
		for _, child := range node.Children {
			id := strings.TrimSpace(child.TabID)
			label := strings.TrimSpace(child.Label)
			if !stableIDPattern.MatchString(id) || seenIDs[id] {
				return "Each tab requires a unique stable tabId."
			}
			if label == "" || len(label) > 120 || seenLabels[strings.ToLower(label)] {
				return "Each tab requires a unique label up to 120 characters."
			}
			seenIDs[id] = true
			seenLabels[strings.ToLower(label)] = true
		}
	case "embed":
		switch node.Provider {
		case "youtube":
			if !youtubeIDPattern.MatchString(node.EmbedID) {
				return "YouTube embeds require a valid 11-character video ID."
			}
		case "vimeo":
			if !vimeoIDPattern.MatchString(node.EmbedID) {
				return "Vimeo embeds require a numeric video ID."
			}
		default:
			return "Embed provider must be youtube or vimeo."
		}
		if node.StartSeconds < 0 {
			return "Embed startSeconds must be zero or positive."
		}
		if len(strings.TrimSpace(node.Title)) > 200 {
			return "Embed title must be 200 characters or fewer."
		}
	case "syncedblock":
		if !stableIDPattern.MatchString(strings.TrimSpace(node.BlockID)) {
			return "Synchronized blocks require a valid blockId."
		}
		if node.PinnedRevision != "" && !stableIDPattern.MatchString(strings.TrimSpace(node.PinnedRevision)) {
			return "Synchronized block pinnedRevision is invalid."
		}
	}
	nextInsideTabs := insideTabs || node.Type == "tabs" || node.Type == "tab"
	for i, child := range node.Children {
		if !validLexicalChild(node.Type, child.Type) {
			return fmt.Sprintf("children[%d]: A %s node cannot contain a %s node.", i, node.Type, child.Type)
		}
		if msg := validateLexicalNode(child, preset, depth+1, count, nextInsideTabs); msg != "" {
			return fmt.Sprintf("children[%d]: %s", i, msg)
		}
	}
	return ""
}

func validateTableGrid(table LexicalNode) string {
	rowCount := len(table.Children)
	if rowCount == 0 {
		return "Tables must contain at least one row."
	}
	if rowCount > maxTableRows {
		return "Tables cannot exceed 200 rows."
	}
	occupied := map[int]map[int]bool{}
	expectedCols := -1
	totalCells := 0
	for rIdx, row := range table.Children {
		if row.Type != "tablerow" {
			return fmt.Sprintf("A table node cannot contain a %s node.", row.Type)
		}
		if occupied[rIdx] == nil {
			occupied[rIdx] = map[int]bool{}
		}
		col := 0
		for _, cell := range row.Children {
			if cell.Type != "tablecell" {
				return fmt.Sprintf("A tablerow node cannot contain a %s node.", cell.Type)
			}
			for occupied[rIdx][col] {
				col++
			}
			colSpan := cell.ColSpan
			if colSpan == 0 {
				colSpan = 1
			}
			rowSpan := cell.RowSpan
			if rowSpan == 0 {
				rowSpan = 1
			}
			if colSpan < 1 || rowSpan < 1 {
				return "Table cell spans must be positive integers."
			}
			if rIdx+rowSpan > rowCount {
				return "Table cell rowSpan exceeds table row count."
			}
			if col+colSpan > maxTableCols {
				return "Tables cannot exceed 40 columns."
			}
			totalCells++
			if totalCells > maxTableCellTotal {
				return "Tables cannot exceed 2000 cells."
			}
			for dr := 0; dr < rowSpan; dr++ {
				if occupied[rIdx+dr] == nil {
					occupied[rIdx+dr] = map[int]bool{}
				}
				for dc := 0; dc < colSpan; dc++ {
					if occupied[rIdx+dr][col+dc] {
						return "Table cells cannot overlap."
					}
					occupied[rIdx+dr][col+dc] = true
				}
			}
			col += colSpan
		}
		for occupied[rIdx][col] {
			col++
		}
		if col == 0 {
			return "Table rows must contain at least one cell."
		}
		if expectedCols == -1 {
			expectedCols = col
		} else if col != expectedCols {
			return "Table rows must form a rectangular grid with matching column counts."
		}
	}
	return ""
}

func isRichTextEmpty(raw json.RawMessage) bool {
	var doc LexicalDocument
	if json.Unmarshal(raw, &doc) != nil || doc.Root.Type != "root" {
		return true
	}
	return !lexicalNodeHasContent(doc.Root)
}

func lexicalNodeHasContent(node LexicalNode) bool {
	switch node.Type {
	case "text":
		return strings.TrimSpace(node.Text) != ""
	case "image", "horizontalrule", "embed", "syncedblock", "toc", "footnote":
		return true
	}
	for _, child := range node.Children {
		if lexicalNodeHasContent(child) {
			return true
		}
	}
	return false
}

func validLexicalChild(parent, child string) bool {
	switch parent {
	case "root":
		switch child {
		case "paragraph", "heading", "quote", "code", "list", "image", "horizontalrule",
			"table", "callout", "toc", "columns", "accordion", "tabs", "embed", "syncedblock":
			return true
		}
	case "column", "accordionitem", "tab":
		switch child {
		case "paragraph", "heading", "quote", "code", "list", "image", "horizontalrule",
			"table", "callout", "embed", "syncedblock", "accordion":
			return true
		case "tabs":
			return parent != "tab"
		}
	case "callout":
		switch child {
		case "paragraph", "list", "quote", "code":
			return true
		}
	case "tablecell":
		switch child {
		case "paragraph", "heading", "quote", "code", "list", "image", "horizontalrule":
			return true
		}
	case "columns":
		return child == "column"
	case "accordion":
		return child == "accordionitem"
	case "tabs":
		return child == "tab"
	case "table":
		return child == "tablerow"
	case "tablerow":
		return child == "tablecell"
	case "list":
		return child == "listitem"
	case "code":
		return child == "code-highlight" || child == "text" || child == "linebreak"
	case "listitem", "paragraph", "heading", "quote", "link":
		switch child {
		case "text", "linebreak", "image", "footnote":
			return true
		case "link":
			return parent != "link"
		case "list":
			return parent == "listitem"
		}
	}
	return false
}

func collectRichTextAssetIDs(raw json.RawMessage) []string {
	var doc LexicalDocument
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	var ids []string
	var walk func(LexicalNode)
	walk = func(node LexicalNode) {
		if node.Type == "image" && strings.TrimSpace(node.AssetID) != "" {
			ids = append(ids, strings.TrimSpace(node.AssetID))
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(doc.Root)
	return ids
}

// CollectSyncedBlockIDs returns all syncedblock IDs referenced in a Lexical document.
func CollectSyncedBlockIDs(raw json.RawMessage) []string {
	var doc LexicalDocument
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	var ids []string
	var walk func(LexicalNode)
	walk = func(node LexicalNode) {
		if node.Type == "syncedblock" && strings.TrimSpace(node.BlockID) != "" {
			ids = append(ids, strings.TrimSpace(node.BlockID))
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(doc.Root)
	return ids
}

func textFormatBits(raw any) int {
	switch v := raw.(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return 0
	}
}

type renderedHeading struct {
	Level  int
	Anchor string
	Text   string
}

type renderedFootnote struct {
	Index  int
	NoteID string
	Text   string
}

type renderState struct {
	hasTOC        bool
	headingIndex  int
	headings      []renderedHeading
	footnoteByID  map[string]int
	footnotes     []renderedFootnote
	resolveSynced func(blockID, pinnedRevision string) (json.RawMessage, error)
	activeSynced  []string
	cycleErr      error
}

func plainTextOf(node LexicalNode) string {
	if node.Type == "text" || node.Type == "code-highlight" {
		return node.Text
	}
	var b strings.Builder
	for _, child := range node.Children {
		b.WriteString(plainTextOf(child))
	}
	return b.String()
}

func slugifyAnchor(text string) string {
	s := strings.ToLower(strings.TrimSpace(text))
	s = strings.ReplaceAll(s, " ", "-")
	s = anchorSlugPattern.ReplaceAllString(s, "")
	s = strings.Trim(s, "-")
	if s == "" {
		return "section"
	}
	return s
}

func headingLevel(tag string) int {
	switch tag {
	case "h1":
		return 1
	case "h2":
		return 2
	case "h3":
		return 3
	case "h4":
		return 4
	case "h5":
		return 5
	case "h6":
		return 6
	default:
		return 2
	}
}

func scanRenderMetadata(root LexicalNode) *renderState {
	st := &renderState{
		footnoteByID: map[string]int{},
	}
	usedAnchors := map[string]int{}
	var walk func(LexicalNode)
	walk = func(node LexicalNode) {
		switch node.Type {
		case "toc":
			st.hasTOC = true
			return
		case "heading":
			txt := strings.TrimSpace(plainTextOf(node))
			base := strings.TrimSpace(node.Anchor)
			if base == "" {
				base = slugifyAnchor(txt)
			}
			usedAnchors[base]++
			anchor := base
			if usedAnchors[base] > 1 {
				anchor = fmt.Sprintf("%s-%d", base, usedAnchors[base])
			}
			st.headings = append(st.headings, renderedHeading{
				Level:  headingLevel(node.Tag),
				Anchor: anchor,
				Text:   txt,
			})
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)
	return st
}

func RenderLexicalHTML(raw json.RawMessage) (string, error) {
	return RenderLexicalHTMLWithResolver(raw, nil)
}

func RenderLexicalHTMLWithResolver(raw json.RawMessage, resolver func(blockID, pinnedRevision string) (json.RawMessage, error)) (string, error) {
	var doc LexicalDocument
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Root.Type != "root" {
		return "", invalid("Invalid rich text document.")
	}
	st := scanRenderMetadata(doc.Root)
	st.resolveSynced = resolver
	var b strings.Builder
	for _, child := range doc.Root.Children {
		renderLexicalNode(&b, child, st)
		if st.cycleErr != nil {
			return "", st.cycleErr
		}
	}
	if len(st.footnotes) > 0 {
		b.WriteString(`<section class="halo-footnotes" aria-label="Footnotes"><ol>`)
		for _, fn := range st.footnotes {
			id := fmt.Sprintf("fn-%d", fn.Index)
			ref := fmt.Sprintf("fnref-%d", fn.Index)
			b.WriteString(`<li id="` + id + `">` + html.EscapeString(fn.Text) + ` <a href="#` + ref + `" aria-label="Back to reference ` + strconv.Itoa(fn.Index) + `">↩</a></li>`)
		}
		b.WriteString(`</ol></section>`)
	}
	return b.String(), nil
}

func renderLexicalNode(b *strings.Builder, node LexicalNode, st *renderState) {
	switch node.Type {
	case "paragraph":
		b.WriteString("<p>")
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</p>")
	case "heading":
		tag := node.Tag
		if tag != "h1" && tag != "h2" && tag != "h3" && tag != "h4" && tag != "h5" && tag != "h6" {
			tag = "h2"
		}
		anchor := ""
		if st.headingIndex < len(st.headings) {
			anchor = st.headings[st.headingIndex].Anchor
			st.headingIndex++
		}
		if (st.hasTOC || node.Anchor != "") && anchor != "" {
			b.WriteString(`<` + tag + ` id="` + html.EscapeString(anchor) + `">`)
		} else {
			b.WriteString("<" + tag + ">")
		}
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</" + tag + ">")
	case "quote":
		b.WriteString("<blockquote>")
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</blockquote>")
	case "list":
		tag := "ul"
		if node.ListType == "number" {
			tag = "ol"
		}
		if node.ListType == "number" && node.Start > 1 {
			b.WriteString(`<ol start="` + strconv.Itoa(node.Start) + `">`)
		} else {
			b.WriteString("<" + tag + ">")
		}
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</" + tag + ">")
	case "listitem":
		b.WriteString("<li>")
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</li>")
	case "code":
		b.WriteString("<pre><code>")
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</code></pre>")
	case "code-highlight":
		b.WriteString(html.EscapeString(node.Text))
	case "table":
		b.WriteString("<table><tbody>")
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</tbody></table>")
	case "tablerow":
		b.WriteString("<tr>")
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</tr>")
	case "tablecell":
		tag := "td"
		if node.Header > 0 {
			tag = "th"
		}
		b.WriteString("<" + tag)
		if node.ColSpan > 1 {
			b.WriteString(` colspan="` + strconv.Itoa(node.ColSpan) + `"`)
		}
		if node.RowSpan > 1 {
			b.WriteString(` rowspan="` + strconv.Itoa(node.RowSpan) + `"`)
		}
		b.WriteString(">")
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</" + tag + ">")
	case "callout":
		intent := node.Intent
		if intent == "" {
			intent = "note"
		}
		label := strings.ToUpper(intent[:1]) + intent[1:]
		if strings.TrimSpace(node.Title) != "" {
			label = strings.TrimSpace(node.Title)
		}
		b.WriteString(`<aside class="halo-callout" data-intent="` + html.EscapeString(intent) + `" aria-label="` + html.EscapeString(label) + `">`)
		b.WriteString(`<p class="halo-callout-title"><strong>` + html.EscapeString(label) + `</strong></p>`)
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</aside>")
	case "footnote":
		noteID := strings.TrimSpace(node.NoteID)
		idx, ok := st.footnoteByID[noteID]
		if !ok {
			idx = len(st.footnotes) + 1
			st.footnoteByID[noteID] = idx
			st.footnotes = append(st.footnotes, renderedFootnote{
				Index:  idx,
				NoteID: noteID,
				Text:   strings.TrimSpace(node.NoteText),
			})
		}
		b.WriteString(`<sup><a id="fnref-` + strconv.Itoa(idx) + `" href="#fn-` + strconv.Itoa(idx) + `">[` + strconv.Itoa(idx) + `]</a></sup>`)
	case "toc":
		maxDepth := node.MaxDepth
		if maxDepth == 0 {
			maxDepth = 4
		}
		items := make([]renderedHeading, 0, len(st.headings))
		for _, h := range st.headings {
			if h.Level <= maxDepth && h.Text != "" {
				items = append(items, h)
			}
		}
		if len(items) == 0 {
			return
		}
		b.WriteString(`<nav class="halo-toc" aria-label="Table of contents"><ol>`)
		for _, h := range items {
			b.WriteString(`<li><a href="#` + html.EscapeString(h.Anchor) + `">` + html.EscapeString(h.Text) + `</a></li>`)
		}
		b.WriteString(`</ol></nav>`)
	case "columns":
		b.WriteString(`<div class="halo-columns" data-ratio="` + html.EscapeString(node.Ratio) + `">`)
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</div>")
	case "column":
		b.WriteString(`<div class="halo-column">`)
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</div>")
	case "accordion":
		b.WriteString(`<div class="halo-accordion">`)
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</div>")
	case "accordionitem":
		b.WriteString(`<details id="acc-` + html.EscapeString(node.ItemID) + `"><summary>` + html.EscapeString(node.Summary) + `</summary>`)
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</details>")
	case "tabs":
		b.WriteString(`<section class="halo-tabs"><div role="tablist">`)
		for _, child := range node.Children {
			b.WriteString(`<a role="tab" href="#tab-` + html.EscapeString(child.TabID) + `">` + html.EscapeString(child.Label) + `</a>`)
		}
		b.WriteString(`</div>`)
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString(`</section>`)
	case "tab":
		b.WriteString(`<div role="tabpanel" id="tab-` + html.EscapeString(node.TabID) + `" aria-label="` + html.EscapeString(node.Label) + `">`)
		for _, child := range node.Children {
			renderLexicalNode(b, child, st)
		}
		b.WriteString("</div>")
	case "embed":
		var fallbackURL string
		switch node.Provider {
		case "youtube":
			fallbackURL = "https://www.youtube.com/watch?v=" + node.EmbedID
			if node.StartSeconds > 0 {
				fallbackURL += "&t=" + strconv.Itoa(node.StartSeconds) + "s"
			}
		case "vimeo":
			fallbackURL = "https://vimeo.com/" + node.EmbedID
		default:
			return
		}
		title := strings.TrimSpace(node.Title)
		if title == "" {
			title = "Watch video on " + node.Provider
		}
		b.WriteString(`<figure class="halo-embed" data-embed-provider="` + html.EscapeString(node.Provider) + `" data-embed-id="` + html.EscapeString(node.EmbedID) + `" data-consent="required">`)
		b.WriteString(`<a href="` + html.EscapeString(fallbackURL) + `" rel="noopener noreferrer">` + html.EscapeString(title) + `</a>`)
		b.WriteString(`</figure>`)
	case "syncedblock":
		if st.cycleErr != nil {
			return
		}
		if st.resolveSynced != nil {
			if slices.Contains(st.activeSynced, node.BlockID) {
				cyclePath := append(slices.Clone(st.activeSynced), node.BlockID)
				st.cycleErr = invalid("Circular synced block reference detected: " + strings.Join(cyclePath, " -> "))
				return
			}
			if resolved, err := st.resolveSynced(node.BlockID, node.PinnedRevision); err == nil && len(resolved) > 0 {
				var nested LexicalDocument
				if json.Unmarshal(resolved, &nested) == nil && nested.Root.Type == "root" {
					st.activeSynced = append(st.activeSynced, node.BlockID)
					b.WriteString(`<div class="halo-synced-block" data-block-id="` + html.EscapeString(node.BlockID) + `" data-pinned-revision="` + html.EscapeString(node.PinnedRevision) + `">`)
					for _, child := range nested.Root.Children {
						renderLexicalNode(b, child, st)
						if st.cycleErr != nil {
							break
						}
					}
					b.WriteString(`</div>`)
					st.activeSynced = st.activeSynced[:len(st.activeSynced)-1]
					return
				}
			}
		}
		b.WriteString(`<div class="halo-synced-block" data-block-id="` + html.EscapeString(node.BlockID) + `" data-pinned-revision="` + html.EscapeString(node.PinnedRevision) + `"></div>`)
	case "link":
		if validateRichTextURL(node.URL) {
			b.WriteString(`<a href="` + html.EscapeString(strings.TrimSpace(node.URL)) + `"`)
			if node.Target == "_blank" {
				b.WriteString(` target="_blank"`)
			}
			b.WriteString(` rel="noopener noreferrer">`)
			for _, child := range node.Children {
				renderLexicalNode(b, child, st)
			}
			b.WriteString("</a>")
		}
	case "image":
		if strings.TrimSpace(node.AssetID) != "" {
			b.WriteString(`<figure><img src="/dashboard/media/assets/` + html.EscapeString(strings.TrimSpace(node.AssetID)) + `/file" alt="` + html.EscapeString(node.Alt) + `">`)
			if strings.TrimSpace(node.Caption) != "" {
				b.WriteString("<figcaption>" + html.EscapeString(node.Caption) + "</figcaption>")
			}
			b.WriteString("</figure>")
		}
	case "horizontalrule":
		b.WriteString("<hr>")
	case "linebreak":
		b.WriteString("<br>")
	case "text":
		out := html.EscapeString(node.Text)
		bits := textFormatBits(node.Format)
		if bits&16 != 0 {
			out = "<code>" + out + "</code>"
		}
		if bits&1 != 0 {
			out = "<strong>" + out + "</strong>"
		}
		if bits&2 != 0 {
			out = "<em>" + out + "</em>"
		}
		if bits&8 != 0 {
			out = "<u>" + out + "</u>"
		}
		if bits&4 != 0 {
			out = "<s>" + out + "</s>"
		}
		b.WriteString(out)
	}
}
