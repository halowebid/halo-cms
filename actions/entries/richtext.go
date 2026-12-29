package entries

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/halowebid/halo-cms/models"
)

const (
	maxRichTextDepth = 16
	maxRichTextNodes = 5000
)

type LexicalDocument struct {
	Root LexicalNode `json:"root"`
}

type LexicalNode struct {
	Type     string        `json:"type"`
	Version  int           `json:"version,omitempty"`
	Text     string        `json:"text,omitempty"`
	Format   any           `json:"format,omitempty"`
	Tag      string        `json:"tag,omitempty"`
	ListType string        `json:"listType,omitempty"`
	URL      string        `json:"url,omitempty"`
	Language string        `json:"language,omitempty"`
	AssetID  string        `json:"assetId,omitempty"`
	Alt      string        `json:"alt,omitempty"`
	Caption  string        `json:"caption,omitempty"`
	Header   int           `json:"headerState,omitempty"`
	Children []LexicalNode `json:"children,omitempty"`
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
	case "heading", "list", "listitem", "quote", "code", "code-highlight", "table", "tablerow", "tablecell", "image":
		return preset == "article" || preset == "page"
	case "horizontalrule":
		return preset == "page"
	default:
		return false
	}
}

func validateRichTextURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 {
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
	case "https", "http", "mailto":
		return parsed.Host != "" || strings.ToLower(parsed.Scheme) == "mailto"
	default:
		return false
	}
}

func validateRichTextValue(field models.Field, raw json.RawMessage) (json.RawMessage, string) {
	var doc LexicalDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, "Rich text content must be valid Lexical JSON."
	}
	if doc.Root.Type != "root" {
		return nil, "Rich text content must contain a Lexical root node."
	}
	preset := presetFor(field.Constraints)
	count := 0
	if msg := validateLexicalNode(doc.Root, preset, 0, &count); msg != "" {
		return nil, msg
	}
	return raw, ""
}

func validateLexicalNode(node LexicalNode, preset string, depth int, count *int) string {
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
	case "link":
		if !validateRichTextURL(node.URL) {
			return "Link URLs must use https, http, mailto, or a safe relative path."
		}
	case "list":
		if node.ListType != "bullet" && node.ListType != "number" && node.ListType != "check" {
			return "List nodes must use bullet, number, or check listType."
		}
	case "image":
		if strings.TrimSpace(node.AssetID) == "" || len(node.AssetID) > 64 {
			return "Image blocks must reference a valid media library asset."
		}
	}
	for _, child := range node.Children {
		if !validLexicalChild(node.Type, child.Type) {
			return fmt.Sprintf("A %s node cannot contain a %s node.", node.Type, child.Type)
		}
		if msg := validateLexicalNode(child, preset, depth+1, count); msg != "" {
			return msg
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
	case "image", "horizontalrule":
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
	case "root", "tablecell":
		switch child {
		case "paragraph", "heading", "quote", "code", "list", "image", "horizontalrule":
			return true
		case "table":
			return parent == "root"
		}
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
		case "text", "linebreak", "image":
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

func RenderLexicalHTML(raw json.RawMessage) (string, error) {
	var doc LexicalDocument
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Root.Type != "root" {
		return "", invalid("Invalid Lexical document.")
	}
	var b strings.Builder
	for _, child := range doc.Root.Children {
		renderLexicalNode(&b, child)
	}
	return b.String(), nil
}

func renderLexicalNode(b *strings.Builder, node LexicalNode) {
	switch node.Type {
	case "paragraph":
		b.WriteString("<p>")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</p>")
	case "heading":
		tag := node.Tag
		if tag != "h1" && tag != "h2" && tag != "h3" && tag != "h4" && tag != "h5" && tag != "h6" {
			tag = "h2"
		}
		b.WriteString("<" + tag + ">")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</" + tag + ">")
	case "quote":
		b.WriteString("<blockquote>")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</blockquote>")
	case "list":
		tag := "ul"
		if node.ListType == "number" {
			tag = "ol"
		}
		b.WriteString("<" + tag + ">")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</" + tag + ">")
	case "listitem":
		b.WriteString("<li>")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</li>")
	case "code":
		b.WriteString("<pre><code>")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</code></pre>")
	case "code-highlight":
		b.WriteString(html.EscapeString(node.Text))
	case "table":
		b.WriteString("<table><tbody>")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</tbody></table>")
	case "tablerow":
		b.WriteString("<tr>")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</tr>")
	case "tablecell":
		tag := "td"
		if node.Header > 0 {
			tag = "th"
		}
		b.WriteString("<" + tag + ">")
		for _, child := range node.Children {
			renderLexicalNode(b, child)
		}
		b.WriteString("</" + tag + ">")
	case "link":
		if validateRichTextURL(node.URL) {
			b.WriteString(`<a href="` + html.EscapeString(strings.TrimSpace(node.URL)) + `" rel="noopener noreferrer">`)
			for _, child := range node.Children {
				renderLexicalNode(b, child)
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
