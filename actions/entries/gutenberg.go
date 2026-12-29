package entries

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"
)

type GutenbergDiagnostic struct {
	BlockName string `json:"blockName"`
	Reason    string `json:"reason"`
	RawSample string `json:"rawSample,omitempty"`
}

type GutenbergConversionResult struct {
	Document    LexicalDocument       `json:"document"`
	Diagnostics []GutenbergDiagnostic `json:"diagnostics"`
}

var (
	wpDelimiter = regexp.MustCompile(`^(/?)wp:([a-z0-9-]+(?:/[a-z0-9-]+)?)(?:\s+(\{[\s\S]*\}))?\s*(/?)$`)
	htmlTagRe   = regexp.MustCompile(`<(/?)([a-zA-Z0-9]+)([^>]*)>`)
	attrRe      = regexp.MustCompile(`([a-zA-Z0-9_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
)

func ConvertGutenbergToLexical(source string, mediaByURL map[string]string) GutenbergConversionResult {
	res := GutenbergConversionResult{
		Document: LexicalDocument{
			Root: LexicalNode{
				Type:     "root",
				Version:  1,
				Children: []LexicalNode{},
			},
		},
		Diagnostics: []GutenbergDiagnostic{},
	}

	convertBlocks(source, mediaByURL, &res)

	if len(res.Document.Root.Children) == 0 {
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "paragraph",
			Version:  1,
			Children: []LexicalNode{},
		})
	}
	return res
}

func normalizeWPBlockName(raw string) string {
	if strings.Contains(raw, "/") {
		return raw
	}
	return "core/" + raw
}

func convertBlocks(source string, mediaByURL map[string]string, res *GutenbergConversionResult) {
	var stack []string
	var leaf, attrs string
	cursor := 0
	for pos := 0; pos < len(source); {
		start := strings.Index(source[pos:], "<!--")
		if start < 0 {
			break
		}
		start += pos
		body, _, closed := strings.Cut(source[start+4:], "-->")
		pos = start + 4 + len(body) + 3
		body = strings.TrimSpace(body)
		if !strings.HasPrefix(body, "wp:") && !strings.HasPrefix(body, "/wp:") {
			continue
		}
		parts := wpDelimiter.FindStringSubmatch(body)
		if !closed || parts == nil || parts[3] != "" && !json.Valid([]byte(parts[3])) {
			res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{BlockName: "delimiter", Reason: "Invalid Gutenberg block comment.", RawSample: truncateSample(body)})
			return
		}
		name := normalizeWPBlockName(parts[2])
		if parts[1] == "/" {
			if len(stack) == 0 || stack[len(stack)-1] != name || parts[3] != "" || parts[4] != "" {
				res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{BlockName: name, Reason: "Unexpected Gutenberg closing comment."})
				return
			}
			stack = stack[:len(stack)-1]
			if len(stack) > 0 {
				continue
			}
			convertWPBlock(leaf, attrs, source[cursor:start], mediaByURL, res)
			cursor = pos
			continue
		}
		if len(stack) == 0 {
			convertClassicHTML(source[cursor:start], mediaByURL, res)
			cursor = pos
			leaf, attrs = name, parts[3]
			if parts[4] != "" {
				convertWPBlock(name, attrs, "", mediaByURL, res)
			}
		}
		if parts[4] == "" {
			if len(stack) >= maxRichTextDepth {
				res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{BlockName: name, Reason: "Gutenberg nesting limit exceeded."})
				return
			}
			stack = append(stack, name)
		}
	}
	if len(stack) != 0 {
		res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{BlockName: stack[len(stack)-1], Reason: "Unclosed Gutenberg block comment.", RawSample: truncateSample(source[cursor:])})
		return
	}
	convertClassicHTML(source[cursor:], mediaByURL, res)
}

func truncateSample(s string) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) > 120 {
		return trimmed[:117] + "..."
	}
	return trimmed
}

func convertWPBlock(blockName, attrsJSON, innerHTML string, mediaByURL map[string]string, res *GutenbergConversionResult) {
	attrs := map[string]any{}
	if attrsJSON != "" {
		_ = json.Unmarshal([]byte(attrsJSON), &attrs)
	}
	switch blockName {
	case "core/group", "core/columns", "core/column":
		convertBlocks(innerHTML, mediaByURL, res)
	case "core/paragraph":
		body := extractTagInner(innerHTML, "p")
		if body == "" {
			body = strings.TrimSpace(innerHTML)
		}
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "paragraph",
			Version:  1,
			Children: parseInlineHTML(body),
		})
	case "core/heading":
		tag := "h2"
		if level, ok := attrs["level"].(float64); ok && level >= 1 && level <= 6 {
			tag = "h" + string(rune('0'+int(level)))
		} else if detected := detectHeadingTag(innerHTML); detected != "" {
			tag = detected
		}
		body := extractTagInner(innerHTML, tag)
		if body == "" {
			body = stripBlockWrapper(innerHTML)
		}
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "heading",
			Tag:      tag,
			Version:  1,
			Children: parseInlineHTML(body),
		})
	case "core/list":
		listType := "bullet"
		if ordered, ok := attrs["ordered"].(bool); ok && ordered {
			listType = "number"
		} else if strings.Contains(strings.ToLower(innerHTML), "<ol") {
			listType = "number"
		}
		items := extractAllTagInners(innerHTML, "li")
		listChildren := make([]LexicalNode, 0, len(items))
		for _, item := range items {
			listChildren = append(listChildren, LexicalNode{
				Type:     "listitem",
				Version:  1,
				Children: parseInlineHTML(item),
			})
		}
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "list",
			ListType: listType,
			Version:  1,
			Children: listChildren,
		})
	case "core/quote":
		inner := extractTagInner(innerHTML, "blockquote")
		if inner == "" {
			inner = innerHTML
		}
		paragraphs := extractAllTagInners(inner, "p")
		var children []LexicalNode
		if len(paragraphs) > 0 {
			for i, p := range paragraphs {
				if i > 0 {
					children = append(children, LexicalNode{Type: "linebreak", Version: 1})
				}
				children = append(children, parseInlineHTML(p)...)
			}
		} else {
			children = parseInlineHTML(inner)
		}
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "quote",
			Version:  1,
			Children: children,
		})
	case "core/code":
		codeBody := extractTagInner(innerHTML, "code")
		if codeBody == "" {
			codeBody = extractTagInner(innerHTML, "pre")
		}
		codeText := html.UnescapeString(stripAllTags(codeBody))
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "code",
			Version:  1,
			Children: []LexicalNode{{Type: "code-highlight", Version: 1, Text: codeText}},
		})
	case "core/table":
		rows := parseHTMLTableRows(innerHTML)
		if len(rows) > 0 {
			res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
				Type:     "table",
				Version:  1,
				Children: rows,
			})
		}
	case "core/image":
		convertImageHTML(innerHTML, mediaByURL, res)
	case "core/separator":
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:    "horizontalrule",
			Version: 1,
		})
	default:
		res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
			BlockName: blockName,
			Reason:    "Unsupported Gutenberg block type requires manual mapping or review.",
			RawSample: truncateSample(innerHTML),
		})
	}
}

func convertClassicHTML(raw string, mediaByURL map[string]string, res *GutenbergConversionResult) {
	cursor := 0
	for _, tag := range htmlTagRe.FindAllStringSubmatchIndex(raw, -1) {
		if tag[0] < cursor {
			continue
		}
		name := strings.ToLower(raw[tag[4]:tag[5]])
		if name != "p" && name != "img" && name != "figure" {
			continue
		}
		appendClassicText(raw[cursor:tag[0]], res)
		cursor = tag[1]
		if name == "img" {
			convertImageHTML(raw[tag[0]:cursor], mediaByURL, res)
		}
		if name == "figure" {
			if end := strings.Index(raw[cursor:], "</figure>"); end >= 0 {
				figure := raw[cursor : cursor+end]
				if strings.Count(strings.ToLower(figure), "<img") == 1 {
					convertImageHTML(figure, mediaByURL, res)
					cursor += end + len("</figure>")
				}
			}
		}
	}
	appendClassicText(raw[cursor:], res)
}

func appendClassicText(raw string, res *GutenbergConversionResult) {
	trimmed := strings.TrimSpace(raw)
	nodes := parseInlineHTML(trimmed)
	if len(nodes) > 0 {
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "paragraph",
			Version:  1,
			Children: nodes,
		})
	}
}

func convertImageHTML(raw string, mediaByURL map[string]string, res *GutenbergConversionResult) {
	imgAttrs := findFirstTagAttrs(raw, "img")
	src := strings.TrimSpace(imgAttrs["src"])
	alt := html.UnescapeString(strings.TrimSpace(imgAttrs["alt"]))
	caption := strings.TrimSpace(html.UnescapeString(stripAllTags(extractTagInner(raw, "figcaption"))))
	assetID := ""
	if mediaByURL != nil && src != "" {
		assetID = mediaByURL[src]
	}
	if assetID == "" {
		res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
			BlockName: "core/image",
			Reason:    "Image source has no mapped Halo CMS media asset.",
			RawSample: src,
		})
		return
	}
	res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
		Type:    "image",
		Version: 1,
		AssetID: assetID,
		Alt:     alt,
		Caption: caption,
	})
}

func parseHTMLTableRows(raw string) []LexicalNode {
	trInners := extractAllTagInners(raw, "tr")
	rows := make([]LexicalNode, 0, len(trInners))
	for _, tr := range trInners {
		var cells []LexicalNode
		pos := 0
		for pos < len(tr) {
			m := htmlTagRe.FindStringSubmatchIndex(tr[pos:])
			if m == nil {
				break
			}
			closing := tr[pos+m[2]:pos+m[3]] == "/"
			tag := strings.ToLower(tr[pos+m[4] : pos+m[5]])
			if closing || (tag != "th" && tag != "td") {
				pos += m[1]
				continue
			}
			innerStart := pos + m[1]
			closeIdx := findTagClose(tr[innerStart:], tag)
			if closeIdx < 0 {
				break
			}
			cellInner := tr[innerStart : innerStart+closeIdx]
			headerState := 0
			if tag == "th" {
				headerState = 1
			}
			cells = append(cells, LexicalNode{
				Type:    "tablecell",
				Version: 1,
				Header:  headerState,
				Children: []LexicalNode{{
					Type:     "paragraph",
					Version:  1,
					Children: parseInlineHTML(cellInner),
				}},
			})
			pos = innerStart + closeIdx + len(tag) + 3
		}
		if len(cells) > 0 {
			rows = append(rows, LexicalNode{
				Type:     "tablerow",
				Version:  1,
				Children: cells,
			})
		}
	}
	return rows
}

func parseInlineHTML(raw string) []LexicalNode {
	var nodes []LexicalNode
	var activeLink *LexicalNode
	format := 0
	pos := 0

	appendNode := func(n LexicalNode) {
		if activeLink != nil {
			activeLink.Children = append(activeLink.Children, n)
			return
		}
		nodes = append(nodes, n)
	}

	for pos < len(raw) {
		m := htmlTagRe.FindStringSubmatchIndex(raw[pos:])
		if m == nil {
			text := html.UnescapeString(raw[pos:])
			if text != "" {
				appendNode(LexicalNode{Type: "text", Version: 1, Text: text, Format: format})
			}
			break
		}
		if m[0] > 0 {
			text := html.UnescapeString(raw[pos : pos+m[0]])
			if text != "" {
				appendNode(LexicalNode{Type: "text", Version: 1, Text: text, Format: format})
			}
		}
		closing := raw[pos+m[2]:pos+m[3]] == "/"
		tag := strings.ToLower(raw[pos+m[4] : pos+m[5]])
		rawAttrs := raw[pos+m[6] : pos+m[7]]
		pos += m[1]

		switch tag {
		case "strong", "b":
			format = toggleBit(format, 1, !closing)
		case "em", "i":
			format = toggleBit(format, 2, !closing)
		case "s", "del", "strike":
			format = toggleBit(format, 4, !closing)
		case "u":
			format = toggleBit(format, 8, !closing)
		case "code":
			format = toggleBit(format, 16, !closing)
		case "br":
			appendNode(LexicalNode{Type: "linebreak", Version: 1})
		case "a":
			if !closing {
				href := strings.TrimSpace(parseAttrs(rawAttrs)["href"])
				if validateRichTextURL(href) {
					activeLink = &LexicalNode{Type: "link", Version: 1, URL: href, Children: []LexicalNode{}}
				}
			} else if activeLink != nil {
				if len(activeLink.Children) > 0 {
					nodes = append(nodes, *activeLink)
				}
				activeLink = nil
			}
		}
	}
	if activeLink != nil && len(activeLink.Children) > 0 {
		nodes = append(nodes, *activeLink)
	}
	return nodes
}

func toggleBit(bits, mask int, enable bool) int {
	if enable {
		return bits | mask
	}
	return bits &^ mask
}

func detectHeadingTag(raw string) string {
	lower := strings.ToLower(raw)
	for _, tag := range []string{"h1", "h2", "h3", "h4", "h5", "h6"} {
		if strings.Contains(lower, "<"+tag) {
			return tag
		}
	}
	return ""
}

func extractTagInner(raw, tag string) string {
	items := extractAllTagInners(raw, tag)
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

func extractAllTagInners(raw, tag string) []string {
	var result []string
	pos := 0
	for pos < len(raw) {
		m := htmlTagRe.FindStringSubmatchIndex(raw[pos:])
		if m == nil {
			break
		}
		closing := raw[pos+m[2]:pos+m[3]] == "/"
		name := strings.ToLower(raw[pos+m[4] : pos+m[5]])
		if closing || name != tag {
			pos += m[1]
			continue
		}
		innerStart := pos + m[1]
		closeIdx := findTagClose(raw[innerStart:], tag)
		if closeIdx < 0 {
			break
		}
		result = append(result, raw[innerStart:innerStart+closeIdx])
		pos = innerStart + closeIdx + len(tag) + 3
	}
	return result
}

func findTagClose(s, tag string) int {
	depth := 1
	pos := 0
	for pos < len(s) {
		m := htmlTagRe.FindStringSubmatchIndex(s[pos:])
		if m == nil {
			return -1
		}
		closing := s[pos+m[2]:pos+m[3]] == "/"
		name := strings.ToLower(s[pos+m[4] : pos+m[5]])
		if name == tag {
			if closing {
				depth--
				if depth == 0 {
					return pos + m[0]
				}
			} else if !strings.HasSuffix(strings.TrimSpace(s[pos+m[6]:pos+m[7]]), "/") {
				depth++
			}
		}
		pos += m[1]
	}
	return -1
}

func findFirstTagAttrs(raw, tag string) map[string]string {
	pos := 0
	for pos < len(raw) {
		m := htmlTagRe.FindStringSubmatchIndex(raw[pos:])
		if m == nil {
			return map[string]string{}
		}
		closing := raw[pos+m[2]:pos+m[3]] == "/"
		name := strings.ToLower(raw[pos+m[4] : pos+m[5]])
		if !closing && name == tag {
			return parseAttrs(raw[pos+m[6] : pos+m[7]])
		}
		pos += m[1]
	}
	return map[string]string{}
}

func parseAttrs(raw string) map[string]string {
	attrs := map[string]string{}
	for _, match := range attrRe.FindAllStringSubmatch(raw, -1) {
		name := strings.ToLower(match[1])
		val := match[2]
		if val == "" {
			val = match[3]
		}
		if val == "" {
			val = match[4]
		}
		attrs[name] = html.UnescapeString(val)
	}
	return attrs
}

func stripAllTags(raw string) string {
	return htmlTagRe.ReplaceAllString(raw, "")
}

func stripBlockWrapper(raw string) string {
	return strings.TrimSpace(raw)
}
