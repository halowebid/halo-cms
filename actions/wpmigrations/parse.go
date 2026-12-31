package wpmigrations

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/halowebid/halo-cms/models"
)

const MaxSourceBytes = 16 << 20

type NormalizedSnapshot struct {
	BlogID             int                         `json:"blogId,omitempty"`
	SourceKind         string                      `json:"sourceKind"`
	Installation       string                      `json:"installation"`
	Prefix             string                      `json:"prefix"`
	Timezone           string                      `json:"timezone"`
	PermalinkStructure string                      `json:"permalinkStructure,omitempty"`
	Languages          []string                    `json:"languages,omitempty"`
	Plugins            []string                    `json:"plugins,omitempty"`
	Posts              []NormalizedPost            `json:"posts"`
	TranslationGroups  []TranslationGroup          `json:"translationGroups,omitempty"`
	ACFFieldKeys       []string                    `json:"acfFieldKeys,omitempty"`
	Taxonomies         map[string][]string         `json:"taxonomies,omitempty"`
	CustomTables       map[string][]map[string]any `json:"customTables,omitempty"`
	MediaReferences    []MediaReference            `json:"mediaReferences,omitempty"`
	MediaManifest      MediaManifest               `json:"mediaManifest,omitempty"`
}

type NormalizedPost struct {
	ID            string              `json:"id"`
	Type          string              `json:"type"`
	Status        string              `json:"status"`
	Locale        string              `json:"locale,omitempty"`
	Slug          string              `json:"slug"`
	Title         string              `json:"title"`
	Content       string              `json:"content,omitempty"`
	Excerpt       string              `json:"excerpt,omitempty"`
	Author        string              `json:"author,omitempty"`
	PublishedAt   string              `json:"publishedAt,omitempty"`
	AttachmentURL string              `json:"attachmentUrl,omitempty"`
	TranslationOf string              `json:"translationOf,omitempty"`
	Blocks        []string            `json:"blocks,omitempty"`
	Terms         map[string][]string `json:"terms,omitempty"`
	Meta          map[string]any      `json:"meta,omitempty"`
}

type InventoryPostType struct {
	PostType   string         `json:"postType"`
	Count      int            `json:"count"`
	ByStatus   map[string]int `json:"byStatus"`
	MetaKeys   []string       `json:"metaKeys"`
	BlockTypes []string       `json:"blockTypes"`
	SampleIDs  []string       `json:"sampleIds"`
}

type InventoryTable struct {
	Name    string   `json:"name"`
	Rows    int      `json:"rows"`
	Columns []string `json:"columns"`
}

type MigrationInventory struct {
	Delta           *SnapshotDeltaReport `json:"delta,omitempty"`
	SourceKind      string               `json:"sourceKind"`
	Installation    string               `json:"installation"`
	Prefix          string               `json:"prefix"`
	Timezone        string               `json:"timezone"`
	TotalPosts      int                  `json:"totalPosts"`
	AttachmentCount int                  `json:"attachmentCount"`
	Languages       []string             `json:"languages"`
	Plugins         []string             `json:"plugins"`
	ACFFieldKeys    []string             `json:"acfFieldKeys"`
	PostTypes       []InventoryPostType  `json:"postTypes"`
	Taxonomies      map[string]int       `json:"taxonomies"`
	CustomTables    []InventoryTable     `json:"customTables"`
	Warnings        []string             `json:"warnings"`
}

var wpBlockCommentRe = regexp.MustCompile(`<!--\s*wp:([a-z0-9-]+(?:/[a-z0-9-]+)?)`)

func invalid(msg string) error { return fmt.Errorf("%w: %s", models.ErrInvalid, msg) }

// isSafeMigrationPath rejects escaping archive paths (../, ..\, null bytes, file://, or absolute paths) (W13).
func isSafeMigrationPath(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	if strings.ContainsRune(trimmed, 0) {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "file:") || strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") {
		return false
	}
	// Reject Windows drive-letter paths (C:\...) or UNC paths (\\...) or root-anchored paths (/etc/...).
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return false
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' && ((trimmed[0] >= 'a' && trimmed[0] <= 'z') || (trimmed[0] >= 'A' && trimmed[0] <= 'Z')) {
		return false
	}
	normalized := strings.ReplaceAll(trimmed, `\`, "/")
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}

func validateSnapshotPaths(snap NormalizedSnapshot) error {
	for _, att := range snap.MediaManifest.Attachments {
		if !isSafeMigrationPath(att.Path) {
			return invalid("Unsafe escaping file path in media manifest.")
		}
	}
	for _, ref := range snap.MediaReferences {
		if !isSafeMigrationPath(ref.Path) {
			return invalid("Unsafe escaping file path in media reference.")
		}
	}
	for _, post := range snap.Posts {
		if post.AttachmentURL != "" {
			lower := strings.ToLower(strings.TrimSpace(post.AttachmentURL))
			if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
				if !isSafeMigrationPath(post.AttachmentURL) {
					return invalid("Unsafe escaping attachment path in snapshot.")
				}
			}
		}
	}
	return nil
}

func ParseSource(data []byte) (NormalizedSnapshot, error) {
	if len(data) == 0 {
		return NormalizedSnapshot{}, invalid("Source file is empty.")
	}
	if len(data) > MaxSourceBytes {
		return NormalizedSnapshot{}, invalid("Source file exceeds the 16 MiB limit.")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return NormalizedSnapshot{}, invalid("Source file is empty.")
	}
	var snap NormalizedSnapshot
	var err error
	if trimmed[0] == '{' {
		snap, err = parseJSONSnapshot(trimmed)
	} else if trimmed[0] == '<' {
		snap, err = parseWXR(trimmed)
	} else {
		return NormalizedSnapshot{}, invalid("Unsupported WordPress source format. Upload WXR XML or a JSON snapshot.")
	}
	if err != nil {
		return NormalizedSnapshot{}, err
	}
	if err := validateSnapshotPaths(snap); err != nil {
		return NormalizedSnapshot{}, err
	}
	return snap, nil
}

type rawSnapshotFile struct {
	Installation  string        `json:"installation"`
	MediaManifest MediaManifest `json:"media_manifest"`
	Sites         []struct {
		BlogID             int                         `json:"blog_id"`
		Prefix             string                      `json:"prefix"`
		Timezone           string                      `json:"timezone"`
		PermalinkStructure string                      `json:"permalink_structure"`
		Languages          []string                    `json:"languages"`
		Plugins            []string                    `json:"plugins"`
		ACFFieldKeys       []string                    `json:"acf_field_keys"`
		Taxonomies         map[string][]string         `json:"taxonomies"`
		CustomTables       map[string][]map[string]any `json:"custom_tables"`
		MediaReferences    []MediaReference            `json:"media_references"`
		TranslationGroups  []struct {
			Plugin  string `json:"plugin"`
			ID      any    `json:"id"`
			Members []struct {
				PostID   any    `json:"post_id"`
				Language string `json:"language"`
			} `json:"members"`
		} `json:"translation_groups"`
		Posts []struct {
			ID            any                 `json:"id"`
			Type          string              `json:"type"`
			Status        string              `json:"status"`
			Locale        *string             `json:"locale"`
			Slug          string              `json:"slug"`
			Title         string              `json:"title"`
			Content       string              `json:"content"`
			Excerpt       string              `json:"excerpt"`
			Author        string              `json:"author"`
			PublishedAt   string              `json:"published_at"`
			AttachmentURL string              `json:"attachment_url"`
			TranslationOf any                 `json:"translation_of"`
			Blocks        []string            `json:"blocks"`
			Meta          map[string]any      `json:"meta"`
			Terms         map[string][]string `json:"terms"`
		} `json:"posts"`
	} `json:"sites"`
}

func stringifyID(raw any) string {
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func parseJSONSnapshot(data []byte) (NormalizedSnapshot, error) {
	var raw rawSnapshotFile
	if err := json.Unmarshal(data, &raw); err != nil {
		return NormalizedSnapshot{}, invalid("Could not parse WordPress JSON snapshot.")
	}
	if len(raw.Sites) == 0 {
		return NormalizedSnapshot{}, invalid("WordPress snapshot contains no sites.")
	}
	if len(raw.Sites) > 1 {
		return NormalizedSnapshot{}, invalid("Export one WordPress site at a time. The snapshot contains multiple sites.")
	}
	site := raw.Sites[0]
	tz := strings.TrimSpace(site.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	prefix := strings.TrimSpace(site.Prefix)
	if prefix == "" {
		prefix = "wp_"
	}
	snap := NormalizedSnapshot{
		SourceKind:         "snapshot",
		BlogID:             site.BlogID,
		Installation:       strings.TrimSpace(raw.Installation),
		Prefix:             prefix,
		Timezone:           tz,
		PermalinkStructure: site.PermalinkStructure,
		Languages:          site.Languages,
		Plugins:            site.Plugins,
		ACFFieldKeys:       site.ACFFieldKeys,
		Taxonomies:         site.Taxonomies,
		CustomTables:       site.CustomTables,
		MediaReferences:    site.MediaReferences,
		MediaManifest:      raw.MediaManifest,
		Posts:              make([]NormalizedPost, 0, len(site.Posts)),
	}
	for _, group := range site.TranslationGroups {
		g := TranslationGroup{Plugin: group.Plugin, ID: stringifyID(group.ID)}
		for _, member := range group.Members {
			g.Members = append(g.Members, TranslationMember{PostID: stringifyID(member.PostID), Language: strings.TrimSpace(member.Language)})
		}
		snap.TranslationGroups = append(snap.TranslationGroups, g)
	}
	for _, p := range site.Posts {
		loc := ""
		if p.Locale != nil {
			loc = strings.TrimSpace(*p.Locale)
		}
		blocks := p.Blocks
		if len(blocks) == 0 && p.Content != "" {
			blocks = detectBlockNames(p.Content)
		}
		snap.Posts = append(snap.Posts, NormalizedPost{
			ID:            stringifyID(p.ID),
			Type:          strings.TrimSpace(p.Type),
			Status:        strings.TrimSpace(p.Status),
			Locale:        loc,
			Slug:          strings.TrimSpace(p.Slug),
			Title:         p.Title,
			Content:       p.Content,
			Excerpt:       p.Excerpt,
			Author:        strings.TrimSpace(p.Author),
			PublishedAt:   strings.TrimSpace(p.PublishedAt),
			AttachmentURL: strings.TrimSpace(p.AttachmentURL),
			TranslationOf: stringifyID(p.TranslationOf),
			Blocks:        blocks,
			Meta:          decodeMetaMap(p.Meta),
			Terms:         p.Terms,
		})
	}
	if _, err := InventoryMedia(snap, snap.MediaManifest); err != nil {
		return NormalizedSnapshot{}, err
	}
	for _, ref := range snap.MediaReferences {
		matched := false
		for _, post := range snap.Posts {
			if mediaPlacementMatchesPost(ref.Path, post) {
				matched = true
				break
			}
		}
		if !matched {
			return NormalizedSnapshot{}, invalid("Media placement does not identify a snapshot post: " + ref.Path)
		}
	}
	return snap, nil
}

func parseWXR(data []byte) (NormalizedSnapshot, error) {
	if bytes.Contains(bytes.ToUpper(data), []byte("<!DOCTYPE")) || bytes.Contains(bytes.ToUpper(data), []byte("<!ENTITY")) {
		return NormalizedSnapshot{}, invalid("XML DOCTYPE and external entities are not permitted.")
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Entity = map[string]string{}
	dec.Strict = false

	snap := NormalizedSnapshot{
		SourceKind: "wxr",
		Prefix:     "wp_",
		Timezone:   "UTC",
		Posts:      []NormalizedPost{},
		Taxonomies: map[string][]string{},
	}

	var inChannel, inItem, inMeta bool
	var curPost NormalizedPost
	var curMetaKey, curMetaVal string
	var textBuf strings.Builder
	var curCatDomain, curCatSlug string
	acfKeySet := map[string]bool{}
	taxTermSet := map[string]map[string]bool{}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return NormalizedSnapshot{}, invalid("Could not parse WordPress WXR XML.")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := strings.ToLower(t.Name.Local)
			textBuf.Reset()
			switch local {
			case "channel":
				inChannel = true
			case "item":
				if inChannel {
					inItem = true
					curPost = NormalizedPost{
						Type:   "post",
						Status: "draft",
						Terms:  map[string][]string{},
						Meta:   map[string]any{},
					}
				}
			case "postmeta":
				if inItem {
					inMeta = true
					curMetaKey = ""
					curMetaVal = ""
				}
			case "category":
				if inItem {
					curCatDomain = ""
					curCatSlug = ""
					for _, a := range t.Attr {
						if strings.EqualFold(a.Name.Local, "domain") {
							curCatDomain = strings.TrimSpace(a.Value)
						}
						if strings.EqualFold(a.Name.Local, "nicename") {
							curCatSlug = strings.TrimSpace(a.Value)
						}
					}
				}
			}
		case xml.CharData:
			textBuf.Write(t)
		case xml.EndElement:
			local := strings.ToLower(t.Name.Local)
			val := strings.TrimSpace(textBuf.String())
			if inChannel && !inItem {
				switch local {
				case "title":
					if snap.Installation == "" && val != "" {
						snap.Installation = val
					}
				case "language":
					if val != "" && !slices.Contains(snap.Languages, val) {
						snap.Languages = append(snap.Languages, val)
					}
				}
			}
			if inItem {
				if inMeta {
					switch local {
					case "meta_key":
						curMetaKey = val
					case "meta_value":
						curMetaVal = textBuf.String()
					case "postmeta":
						if curMetaKey != "" {
							decoded := decodeMaybePHPSerialized(curMetaVal)
							curPost.Meta[curMetaKey] = decoded
							if strings.HasPrefix(curMetaKey, "_") {
								if s, ok := decoded.(string); ok && strings.HasPrefix(s, "field_") {
									acfKeySet[s] = true
								}
							}
						}
						inMeta = false
					}
				} else {
					switch local {
					case "title":
						curPost.Title = val
					case "post_id":
						curPost.ID = val
					case "post_name":
						curPost.Slug = val
					case "post_type":
						if val != "" {
							curPost.Type = val
						}
					case "status":
						if val != "" {
							curPost.Status = val
						}
					case "creator":
						curPost.Author = val
					case "post_date_gmt":
						if val != "" && val != "0000-00-00 00:00:00" {
							curPost.PublishedAt = val
						}
					case "encoded":
						if strings.Contains(strings.ToLower(t.Name.Space), "excerpt") {
							curPost.Excerpt = textBuf.String()
						} else if curPost.Content == "" {
							curPost.Content = textBuf.String()
						}
					case "attachment_url":
						curPost.AttachmentURL = val
					case "category":
						if curCatDomain != "" {
							slug := curCatSlug
							if slug == "" {
								slug = val
							}
							if slug != "" {
								if !slices.Contains(curPost.Terms[curCatDomain], slug) {
									curPost.Terms[curCatDomain] = append(curPost.Terms[curCatDomain], slug)
								}
								if taxTermSet[curCatDomain] == nil {
									taxTermSet[curCatDomain] = map[string]bool{}
								}
								taxTermSet[curCatDomain][slug] = true
							}
						}
					case "item":
						curPost.Blocks = detectBlockNames(curPost.Content)
						if curPost.ID != "" || curPost.Title != "" {
							snap.Posts = append(snap.Posts, curPost)
						}
						inItem = false
					}
				}
			}
			textBuf.Reset()
		}
	}

	if len(snap.Posts) == 0 {
		return NormalizedSnapshot{}, invalid("WordPress WXR file contains no items.")
	}
	for k := range acfKeySet {
		snap.ACFFieldKeys = append(snap.ACFFieldKeys, k)
	}
	sort.Strings(snap.ACFFieldKeys)
	for domain, terms := range taxTermSet {
		list := make([]string, 0, len(terms))
		for slug := range terms {
			list = append(list, slug)
		}
		sort.Strings(list)
		snap.Taxonomies[domain] = list
	}
	return snap, nil
}

func detectBlockNames(content string) []string {
	seen := map[string]bool{}
	var blocks []string
	for _, m := range wpBlockCommentRe.FindAllStringSubmatch(content, -1) {
		name := m[1]
		if !strings.Contains(name, "/") {
			name = "core/" + name
		}
		if !seen[name] {
			seen[name] = true
			blocks = append(blocks, name)
		}
	}
	sort.Strings(blocks)
	return blocks
}

func decodeMetaMap(raw map[string]any) map[string]any {
	if raw == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		if s, ok := v.(string); ok {
			out[k] = decodeMaybePHPSerialized(s)
		} else {
			out[k] = v
		}
	}
	return out
}

// decodeMaybePHPSerialized safely decodes supported PHP serialized scalars and arrays
// (s:, i:, d:, b:, N;, a:) using byte lengths without supporting PHP object instantiation.
func decodeMaybePHPSerialized(raw string) any {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < 2 {
		return raw
	}
	if trimmed[0] != 'a' && trimmed[0] != 's' && trimmed[0] != 'i' && trimmed[0] != 'b' && trimmed[0] != 'd' {
		return raw
	}
	if len(trimmed) > 2 && trimmed[1] != ':' {
		return raw
	}
	p := &phpSerParser{s: trimmed}
	val, ok := p.parse(0)
	if !ok || p.pos != len(trimmed) {
		return raw
	}
	return val
}

type phpSerParser struct {
	s   string
	pos int
}

func (p *phpSerParser) parse(depth int) (any, bool) {
	if depth > 12 || p.pos >= len(p.s) {
		return nil, false
	}
	kind := p.s[p.pos]
	switch kind {
	case 'N':
		if strings.HasPrefix(p.s[p.pos:], "N;") {
			p.pos += 2
			return nil, true
		}
		return nil, false
	case 'b':
		if strings.HasPrefix(p.s[p.pos:], "b:1;") {
			p.pos += 4
			return true, true
		}
		if strings.HasPrefix(p.s[p.pos:], "b:0;") {
			p.pos += 4
			return false, true
		}
		return nil, false
	case 'i':
		if !strings.HasPrefix(p.s[p.pos:], "i:") {
			return nil, false
		}
		p.pos += 2
		semi := strings.IndexByte(p.s[p.pos:], ';')
		if semi < 1 {
			return nil, false
		}
		n, err := strconv.ParseInt(p.s[p.pos:p.pos+semi], 10, 64)
		if err != nil {
			return nil, false
		}
		p.pos += semi + 1
		return n, true
	case 'd':
		if !strings.HasPrefix(p.s[p.pos:], "d:") {
			return nil, false
		}
		p.pos += 2
		semi := strings.IndexByte(p.s[p.pos:], ';')
		if semi < 1 {
			return nil, false
		}
		f, err := strconv.ParseFloat(p.s[p.pos:p.pos+semi], 64)
		if err != nil {
			return nil, false
		}
		p.pos += semi + 1
		return f, true
	case 's':
		if !strings.HasPrefix(p.s[p.pos:], "s:") {
			return nil, false
		}
		p.pos += 2
		colon := strings.IndexByte(p.s[p.pos:], ':')
		if colon < 1 {
			return nil, false
		}
		byteLen, err := strconv.Atoi(p.s[p.pos : p.pos+colon])
		if err != nil || byteLen < 0 || byteLen > 1<<20 {
			return nil, false
		}
		p.pos += colon + 1
		if p.pos >= len(p.s) || p.s[p.pos] != '"' {
			return nil, false
		}
		p.pos++
		if p.pos+byteLen+2 > len(p.s) {
			return nil, false
		}
		val := p.s[p.pos : p.pos+byteLen]
		p.pos += byteLen
		if !strings.HasPrefix(p.s[p.pos:], `";`) {
			return nil, false
		}
		p.pos += 2
		return val, true
	case 'a':
		if !strings.HasPrefix(p.s[p.pos:], "a:") {
			return nil, false
		}
		p.pos += 2
		colon := strings.IndexByte(p.s[p.pos:], ':')
		if colon < 1 {
			return nil, false
		}
		count, err := strconv.Atoi(p.s[p.pos : p.pos+colon])
		if err != nil || count < 0 || count > 10000 {
			return nil, false
		}
		p.pos += colon + 1
		if p.pos >= len(p.s) || p.s[p.pos] != '{' {
			return nil, false
		}
		p.pos++
		isList := true
		list := make([]any, 0, count)
		dict := make(map[string]any, count)
		for i := 0; i < count; i++ {
			k, ok := p.parse(depth + 1)
			if !ok {
				return nil, false
			}
			v, ok := p.parse(depth + 1)
			if !ok {
				return nil, false
			}
			if idx, okInt := k.(int64); okInt && int(idx) == i && isList {
				list = append(list, v)
			} else {
				isList = false
			}
			dict[fmt.Sprintf("%v", k)] = v
		}
		if p.pos >= len(p.s) || p.s[p.pos] != '}' {
			return nil, false
		}
		p.pos++
		if isList {
			return list, true
		}
		return dict, true
	default:
		// Reject PHP objects (O:), custom serializations (C:), and references (r:/R:).
		return nil, false
	}
}

func BuildInventory(snap NormalizedSnapshot) MigrationInventory {
	inv := MigrationInventory{
		SourceKind:   snap.SourceKind,
		Installation: snap.Installation,
		Prefix:       snap.Prefix,
		Timezone:     snap.Timezone,
		TotalPosts:   len(snap.Posts),
		Languages:    nonNilStrings(snap.Languages),
		Plugins:      nonNilStrings(snap.Plugins),
		ACFFieldKeys: nonNilStrings(snap.ACFFieldKeys),
		PostTypes:    []InventoryPostType{},
		Taxonomies:   map[string]int{},
		CustomTables: []InventoryTable{},
		Warnings:     []string{},
	}

	type acc struct {
		count    int
		statuses map[string]int
		meta     map[string]bool
		blocks   map[string]bool
		samples  []string
	}
	byType := map[string]*acc{}
	supportedBlocks := map[string]bool{
		"core/paragraph": true, "core/heading": true, "core/list": true,
		"core/quote": true, "core/code": true, "core/table": true,
		"core/image": true, "core/separator": true,
	}
	unknownBlocks := map[string]bool{}

	for _, p := range snap.Posts {
		if p.Type == "attachment" {
			inv.AttachmentCount++
			continue
		}
		pt := p.Type
		if pt == "" {
			pt = "post"
		}
		entry := byType[pt]
		if entry == nil {
			entry = &acc{statuses: map[string]int{}, meta: map[string]bool{}, blocks: map[string]bool{}}
			byType[pt] = entry
		}
		entry.count++
		st := p.Status
		if st == "" {
			st = "unknown"
		}
		entry.statuses[st]++
		if len(entry.samples) < 5 && p.ID != "" {
			entry.samples = append(entry.samples, p.ID)
		}
		for k := range p.Meta {
			if !strings.HasPrefix(k, "_") || k == "_yoast_wpseo_title" || k == "_yoast_wpseo_metadesc" {
				entry.meta[k] = true
			}
		}
		for _, b := range p.Blocks {
			entry.blocks[b] = true
			if !supportedBlocks[b] {
				unknownBlocks[b] = true
			}
		}
	}

	typeKeys := make([]string, 0, len(byType))
	for k := range byType {
		typeKeys = append(typeKeys, k)
	}
	sort.Strings(typeKeys)
	for _, k := range typeKeys {
		a := byType[k]
		metaList := make([]string, 0, len(a.meta))
		for mk := range a.meta {
			metaList = append(metaList, mk)
		}
		sort.Strings(metaList)
		blockList := make([]string, 0, len(a.blocks))
		for bk := range a.blocks {
			blockList = append(blockList, bk)
		}
		sort.Strings(blockList)
		inv.PostTypes = append(inv.PostTypes, InventoryPostType{
			PostType:   k,
			Count:      a.count,
			ByStatus:   a.statuses,
			MetaKeys:   metaList,
			BlockTypes: blockList,
			SampleIDs:  nonNilStrings(a.samples),
		})
	}

	for tax, terms := range snap.Taxonomies {
		inv.Taxonomies[tax] = len(terms)
	}
	tableNames := make([]string, 0, len(snap.CustomTables))
	for name := range snap.CustomTables {
		tableNames = append(tableNames, name)
	}
	sort.Strings(tableNames)
	for _, name := range tableNames {
		rows := snap.CustomTables[name]
		colSet := map[string]bool{}
		for _, row := range rows {
			for col := range row {
				colSet[col] = true
			}
		}
		cols := make([]string, 0, len(colSet))
		for col := range colSet {
			cols = append(cols, col)
		}
		sort.Strings(cols)
		inv.CustomTables = append(inv.CustomTables, InventoryTable{
			Name:    name,
			Rows:    len(rows),
			Columns: cols,
		})
	}

	if snap.SourceKind == "wxr" {
		inv.Warnings = append(inv.Warnings, "WXR exports do not include custom plugin tables or media binaries; verify attachments and ACF definitions before executing.")
		if inv.AttachmentCount == 0 {
			inv.Warnings = append(inv.Warnings, "WXR export has no attachment/upload entries; media coverage is missing.")
		}
		if len(inv.ACFFieldKeys) == 0 {
			inv.Warnings = append(inv.Warnings, "WXR export has no ACF field definitions; ACF repeater mappings are blocked until definitions are provided.")
		}
	}
	if len(unknownBlocks) > 0 {
		list := make([]string, 0, len(unknownBlocks))
		for b := range unknownBlocks {
			list = append(list, b)
		}
		sort.Strings(list)
		inv.Warnings = append(inv.Warnings, "Unsupported Gutenberg blocks detected: "+strings.Join(list, ", "))
	}
	return inv
}

func nonNilStrings(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
