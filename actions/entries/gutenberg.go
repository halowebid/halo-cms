package entries

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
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
	wpDelimiter        = regexp.MustCompile(`^(/?)wp:([a-z0-9-]+(?:/[a-z0-9-]+)?)(?:\s+(\{[\s\S]*\}))?\s*(/?)$`)
	htmlTagRe          = regexp.MustCompile(`<(/?)([a-zA-Z0-9]+)([^>]*)>`)
	attrRe             = regexp.MustCompile(`([a-zA-Z0-9_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
	wpCommentStripRe   = regexp.MustCompile(`<!--\s*/?wp:[^>]*-->`)
	unsafeElementRe    = regexp.MustCompile(`(?is)<(script|style|iframe|object|embed)\b[^>]*>[\s\S]*?</(?:script|style|iframe|object|embed)\s*>|<(?:script|style|iframe|object|embed)\b[^>]*/?>`)
	eventHandlerAttrRe = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'=<>` + "`" + `]+)`)
	unsafeStyleAttrRe  = regexp.MustCompile(`(?i)\s+style\s*=\s*(?:"[^"]*(?:expression\s*\(|javascript:|url\s*\()[^"]*"|'[^']*(?:expression\s*\(|javascript:|url\s*\()[^']*')`)
	wpShortcodeRe      = regexp.MustCompile(`\[([a-zA-Z][a-zA-Z0-9_-]{2,})(?:\s+[^\]]+)?\s*/?\]`)
)

func ConvertGutenbergToLexical(source string, mediaByURL map[string]string) GutenbergConversionResult {
	return ConvertGutenbergToLexicalWithPatterns(source, mediaByURL, nil)
}

// ConvertGutenbergToLexicalWithPatterns converts Gutenberg block markup and classic HTML into Lexical JSON,
// resolving synced reusable block patterns (core/block) while detecting circular references (G12).
func ConvertGutenbergToLexicalWithPatterns(source string, mediaByURL map[string]string, patterns map[string]string) GutenbergConversionResult {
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

	convertBlocks(source, mediaByURL, patterns, nil, &res)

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

func convertBlocks(source string, mediaByURL map[string]string, patterns map[string]string, patternStack []string, res *GutenbergConversionResult) {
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
			convertWPBlock(leaf, attrs, source[cursor:start], mediaByURL, patterns, patternStack, res)
			cursor = pos
			continue
		}
		if len(stack) == 0 {
			convertClassicHTML(source[cursor:start], mediaByURL, res)
			cursor = pos
			leaf, attrs = name, parts[3]
			if parts[4] != "" {
				convertWPBlock(name, attrs, "", mediaByURL, patterns, patternStack, res)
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

func stripUnsafeHTML(raw string, res *GutenbergConversionResult) string {
	cleaned := raw
	stripped := false
	if unsafeElementRe.MatchString(cleaned) {
		cleaned = unsafeElementRe.ReplaceAllString(cleaned, "")
		stripped = true
	}
	if eventHandlerAttrRe.MatchString(cleaned) {
		cleaned = eventHandlerAttrRe.ReplaceAllString(cleaned, "")
		stripped = true
	}
	if unsafeStyleAttrRe.MatchString(cleaned) {
		cleaned = unsafeStyleAttrRe.ReplaceAllString(cleaned, "")
		stripped = true
	}
	if stripped {
		res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
			BlockName: "raw-html",
			Reason:    "Stripped unsafe HTML markup (script, style, event handler, or unsafe style attribute).",
		})
	}
	return cleaned
}

func detectShortcodes(raw string, res *GutenbergConversionResult) {
	for _, match := range wpShortcodeRe.FindAllStringSubmatch(raw, -1) {
		tag := strings.TrimSpace(match[1])
		if tag == "" {
			continue
		}
		res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
			BlockName: "shortcode",
			Reason:    fmt.Sprintf("Unsupported WordPress shortcode [%s] requires replacement or reviewed exclusion.", tag),
			RawSample: truncateSample(match[0]),
		})
	}
}

func convertWPBlock(blockName, attrsJSON, innerHTML string, mediaByURL map[string]string, patterns map[string]string, patternStack []string, res *GutenbergConversionResult) {
	attrs := map[string]any{}
	if attrsJSON != "" {
		_ = json.Unmarshal([]byte(attrsJSON), &attrs)
	}
	switch blockName {
	case "core/group", "core/columns", "core/column":
		convertBlocks(innerHTML, mediaByURL, patterns, patternStack, res)
	case "core/block":
		ref := ""
		switch v := attrs["ref"].(type) {
		case float64:
			ref = strconv.Itoa(int(v))
		case string:
			ref = strings.TrimSpace(v)
		}
		if ref == "" {
			res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
				BlockName: "core/block",
				Reason:    "Synced pattern block is missing a ref identifier.",
			})
			return
		}
		if slices.Contains(patternStack, ref) {
			chain := append(append([]string{}, patternStack...), ref)
			res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
				BlockName: "core/block",
				Reason:    fmt.Sprintf("Circular synced pattern reference detected: %s.", strings.Join(chain, " -> ")),
			})
			return
		}
		patSource, ok := patterns[ref]
		if !ok {
			res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
				BlockName: "core/block",
				Reason:    fmt.Sprintf("Referenced synced pattern %s is missing and requires manual review.", ref),
			})
			return
		}
		convertBlocks(patSource, mediaByURL, patterns, append(patternStack, ref), res)
	case "core/paragraph":
		safeHTML := stripUnsafeHTML(innerHTML, res)
		body := extractTagInner(safeHTML, "p")
		if body == "" {
			body = strings.TrimSpace(safeHTML)
		}
		detectShortcodes(body, res)
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "paragraph",
			Version:  1,
			Children: parseInlineHTML(body),
		})
	case "core/heading":
		safeHTML := stripUnsafeHTML(innerHTML, res)
		tag := "h2"
		if level, ok := attrs["level"].(float64); ok && level >= 1 && level <= 6 {
			tag = "h" + string(rune('0'+int(level)))
		} else if detected := detectHeadingTag(safeHTML); detected != "" {
			tag = detected
		}
		headingAttrs := findFirstTagAttrs(safeHTML, tag)
		anchor := strings.TrimSpace(headingAttrs["id"])
		if anchor != "" && !stableIDPattern.MatchString(anchor) {
			anchor = ""
		}
		body := extractTagInner(safeHTML, tag)
		if body == "" {
			body = stripBlockWrapper(safeHTML)
		}
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "heading",
			Tag:      tag,
			Anchor:   anchor,
			Version:  1,
			Children: parseInlineHTML(body),
		})
	case "core/list":
		safeHTML := stripUnsafeHTML(wpCommentStripRe.ReplaceAllString(innerHTML, ""), res)
		ordered := false
		if v, ok := attrs["ordered"].(bool); ok && v {
			ordered = true
		} else if strings.Contains(strings.ToLower(safeHTML), "<ol") {
			ordered = true
		}
		startVal := 0
		if v, ok := attrs["start"].(float64); ok && v >= 1 {
			startVal = int(v)
		}
		if ordered {
			olAttrs := findFirstTagAttrs(safeHTML, "ol")
			if startVal == 0 && olAttrs["start"] != "" {
				if n, err := strconv.Atoi(strings.TrimSpace(olAttrs["start"])); err == nil && n >= 1 {
					startVal = n
				}
			}
			reversed, _ := attrs["reversed"].(bool)
			if reversed || strings.Contains(strings.ToLower(safeHTML), " reversed") {
				res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
					BlockName: "core/list",
					Reason:    "Reversed ordered list numbering is unsupported and requires editorial review.",
				})
			}
		}
		listNode := parseHTMLList(safeHTML, ordered, startVal)
		if len(listNode.Children) > 0 {
			res.Document.Root.Children = append(res.Document.Root.Children, listNode)
		}
	case "core/quote":
		safeHTML := stripUnsafeHTML(innerHTML, res)
		inner := extractTagInner(safeHTML, "blockquote")
		if inner == "" {
			inner = safeHTML
		}
		paragraphs := extractAllTagInners(inner, "p")
		cite := strings.TrimSpace(extractTagInner(inner, "cite"))
		var children []LexicalNode
		if len(paragraphs) > 0 {
			for i, p := range paragraphs {
				if i > 0 {
					children = append(children, LexicalNode{Type: "linebreak", Version: 1})
				}
				children = append(children, parseInlineHTML(p)...)
			}
		} else {
			withoutCite := inner
			if cite != "" {
				withoutCite = strings.Replace(inner, "<cite>"+cite+"</cite>", "", 1)
			}
			children = parseInlineHTML(withoutCite)
		}
		if cite != "" {
			if len(children) > 0 {
				children = append(children, LexicalNode{Type: "linebreak", Version: 1})
			}
			for _, cn := range parseInlineHTML(cite) {
				if cn.Type == "text" {
					if bits, ok := cn.Format.(int); ok {
						cn.Format = bits | 2
					} else {
						cn.Format = 2
					}
				}
				children = append(children, cn)
			}
		}
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "quote",
			Version:  1,
			Children: children,
		})
	case "core/verse":
		safeHTML := stripUnsafeHTML(innerHTML, res)
		body := extractTagInner(safeHTML, "pre")
		if body == "" {
			body = strings.TrimSpace(safeHTML)
		}
		lines := strings.Split(body, "\n")
		var children []LexicalNode
		for i, line := range lines {
			if i > 0 {
				children = append(children, LexicalNode{Type: "linebreak", Version: 1})
			}
			children = append(children, parseInlineHTML(line)...)
		}
		res.Document.Root.Children = append(res.Document.Root.Children, LexicalNode{
			Type:     "paragraph",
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
		safeHTML := stripUnsafeHTML(innerHTML, res)
		rows := parseHTMLTableRows(safeHTML)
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
	case "core/shortcode":
		res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
			BlockName: "core/shortcode",
			Reason:    "WordPress shortcode requires replacement or reviewed exclusion.",
			RawSample: truncateSample(innerHTML),
		})
	default:
		res.Diagnostics = append(res.Diagnostics, GutenbergDiagnostic{
			BlockName: blockName,
			Reason:    "Unsupported Gutenberg block type requires manual mapping or review.",
			RawSample: truncateSample(innerHTML),
		})
	}
}

func parseHTMLList(raw string, ordered bool, start int) LexicalNode {
	listType := "bullet"
	if ordered {
		listType = "number"
	}
	listInner := raw
	if ordered {
		if inner := extractTagInner(raw, "ol"); inner != "" {
			listInner = inner
		}
	} else {
		if inner := extractTagInner(raw, "ul"); inner != "" {
			listInner = inner
		}
	}
	items := extractTopLevelTagInners(listInner, "li")
	listChildren := make([]LexicalNode, 0, len(items))
	for _, item := range items {
		itemChildren := parseListItemChildren(item)
		listChildren = append(listChildren, LexicalNode{
			Type:     "listitem",
			Version:  1,
			Children: itemChildren,
		})
	}
	node := LexicalNode{
		Type:     "list",
		ListType: listType,
		Version:  1,
		Children: listChildren,
	}
	if ordered && start > 1 {
		node.Start = start
	}
	return node
}

func parseListItemChildren(itemHTML string) []LexicalNode {
	var children []LexicalNode
	pos := 0
	for pos < len(itemHTML) {
		m := htmlTagRe.FindStringSubmatchIndex(itemHTML[pos:])
		if m == nil {
			children = append(children, parseInlineHTML(itemHTML[pos:])...)
			break
		}
		closing := itemHTML[pos+m[2]:pos+m[3]] == "/"
		tag := strings.ToLower(itemHTML[pos+m[4] : pos+m[5]])
		if !closing && (tag == "ul" || tag == "ol") {
			if m[0] > 0 {
				children = append(children, parseInlineHTML(itemHTML[pos:pos+m[0]])...)
			}
			innerStart := pos + m[1]
			closeIdx := findTagClose(itemHTML[innerStart:], tag)
			if closeIdx < 0 {
				break
			}
			subOrdered := tag == "ol"
			subStart := 0
			if subOrdered {
				if rawStart := parseAttrs(itemHTML[pos+m[6] : pos+m[7]])["start"]; rawStart != "" {
					if n, err := strconv.Atoi(strings.TrimSpace(rawStart)); err == nil && n >= 1 {
						subStart = n
					}
				}
			}
			subList := parseHTMLList(itemHTML[innerStart:innerStart+closeIdx], subOrdered, subStart)
			if len(subList.Children) > 0 {
				children = append(children, subList)
			}
			pos = innerStart + closeIdx + len(tag) + 3
			continue
		}
		// Advance past this non-list tag while preserving inline parsing on the surrounding segment.
		nextNested := findNextListTagOffset(itemHTML[pos:])
		if nextNested < 0 {
			children = append(children, parseInlineHTML(itemHTML[pos:])...)
			break
		}
		children = append(children, parseInlineHTML(itemHTML[pos:pos+nextNested])...)
		pos += nextNested
	}
	return children
}

func findNextListTagOffset(s string) int {
	pos := 0
	for pos < len(s) {
		m := htmlTagRe.FindStringSubmatchIndex(s[pos:])
		if m == nil {
			return -1
		}
		closing := s[pos+m[2]:pos+m[3]] == "/"
		tag := strings.ToLower(s[pos+m[4] : pos+m[5]])
		if !closing && (tag == "ul" || tag == "ol") {
			return pos + m[0]
		}
		pos += m[1]
	}
	return -1
}

func extractTopLevelTagInners(raw, tag string) []string {
	var result []string
	pos := 0
	for pos < len(raw) {
		m := htmlTagRe.FindStringSubmatchIndex(raw[pos:])
		if m == nil {
			break
		}
		closing := raw[pos+m[2]:pos+m[3]] == "/"
		name := strings.ToLower(raw[pos+m[4] : pos+m[5]])
		if !closing && (name == "ul" || name == "ol") && tag == "li" {
			innerStart := pos + m[1]
			closeIdx := findTagClose(raw[innerStart:], name)
			if closeIdx < 0 {
				break
			}
			pos = innerStart + closeIdx + len(name) + 3
			continue
		}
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

func convertClassicHTML(raw string, mediaByURL map[string]string, res *GutenbergConversionResult) {
	raw = stripUnsafeHTML(raw, res)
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
	if trimmed != "" {
		detectShortcodes(trimmed, res)
	}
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
