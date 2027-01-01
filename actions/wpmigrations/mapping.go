package wpmigrations

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/numeric"
)

// FieldValuePolicies configures independent behavior for null, absent, empty string, and empty list
// values while ensuring numeric 0 and boolean false never trigger unintended fallbacks (W21).
type FieldValuePolicies struct {
	OnNull        string `json:"onNull,omitempty"`        // preserve | clear | default
	OnAbsent      string `json:"onAbsent,omitempty"`      // preserve | clear | default
	OnEmptyString string `json:"onEmptyString,omitempty"` // write | preserve | clear | default
	OnEmptyList   string `json:"onEmptyList,omitempty"`   // write | preserve | clear
	DefaultValue  any    `json:"defaultValue,omitempty"`
}

type FieldMappingRule struct {
	SourcePath         string              `json:"sourcePath"`
	DestinationFieldID string              `json:"destinationFieldId"`
	Transform          string              `json:"transform"`
	TableName          string              `json:"tableName,omitempty"`
	JoinColumn         string              `json:"joinColumn,omitempty"`
	ValuePolicies      *FieldValuePolicies `json:"valuePolicies,omitempty"`
}

type TypeMappingRule struct {
	SourcePostType  string             `json:"sourcePostType"`
	TargetTypeID    string             `json:"targetTypeId"`
	IncludeStatuses []string           `json:"includeStatuses"`
	Fields          []FieldMappingRule `json:"fields"`
}

type MigrationMapping struct {
	Types   []TypeMappingRule `json:"types"`
	Locales map[string]string `json:"locales,omitempty"`
}

type PreviewRecord struct {
	SourceID         string   `json:"sourceId"`
	SourceType       string   `json:"sourceType"`
	Locale           string   `json:"locale"`
	Title            string   `json:"title"`
	TargetTypeKey    string   `json:"targetTypeKey"`
	Action           string   `json:"action"` // create | update | skip | error | conflict
	Excluded         bool     `json:"excluded,omitempty"`
	PendingRelations bool     `json:"pendingRelations,omitempty"`
	MappedFieldCount int      `json:"mappedFieldCount"`
	Diagnostics      []string `json:"diagnostics"`
}

type JoinEvidence struct {
	SourceType  string `json:"sourceType"`
	Table       string `json:"table"`
	Column      string `json:"column"`
	RootsBefore int    `json:"rootsBefore"`
	RootsAfter  int    `json:"rootsAfter"`
	Unmatched   int    `json:"unmatched"`
	MaxChildren int    `json:"maxChildren"`
	Orphans     int    `json:"orphans"`
	Duplicates  int    `json:"duplicates"`
}

type MigrationReport struct {
	Joins         []JoinEvidence  `json:"joins,omitempty"`
	PlanID        string          `json:"planId,omitempty"`
	Fingerprint   string          `json:"fingerprint,omitempty"`
	Mode          string          `json:"mode"`
	TotalRecords  int             `json:"totalRecords"`
	CreatedCount  int             `json:"createdCount"`
	UpdatedCount  int             `json:"updatedCount"`
	SkippedCount  int             `json:"skippedCount"`
	ExcludedCount int             `json:"excludedCount"`
	WarningCount  int             `json:"warningCount"`
	ErrorCount    int             `json:"errorCount"`
	Records       []PreviewRecord `json:"records"`
}

const noMatchingRecords = "No source records match the mapping and status filters."

var nonSlugCharsRe = regexp.MustCompile(`[^a-z0-9]+`)
var seoTemplateRe = regexp.MustCompile(`%%|%[a-zA-Z_][a-zA-Z0-9_-]*%`)

func slugifyText(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = nonSlugCharsRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func normalizeKeyForMatch(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimSuffix(s, "ies")
	s = strings.TrimSuffix(s, "s")
	return s
}

func AutoMatchMapping(inv MigrationInventory, targets []models.PostType) MigrationMapping {
	mapping := MigrationMapping{Types: []TypeMappingRule{}}
	activeTargets := make([]models.PostType, 0, len(targets))
	for _, pt := range targets {
		if pt.ActiveID != "" {
			activeTargets = append(activeTargets, pt)
		}
	}

	for _, src := range inv.PostTypes {
		matched := findMatchingPostType(src.PostType, activeTargets)
		rule := TypeMappingRule{
			SourcePostType:  src.PostType,
			IncludeStatuses: []string{"publish", "draft"},
			Fields:          []FieldMappingRule{},
		}
		if matched != nil {
			rule.TargetTypeID = matched.ID
			rule.Fields = autoMatchFields(src, inv.CustomTables, *matched)
		}
		mapping.Types = append(mapping.Types, rule)
	}
	return mapping
}

func findMatchingPostType(sourceType string, targets []models.PostType) *models.PostType {
	srcNorm := normalizeKeyForMatch(sourceType)
	for i := range targets {
		pt := &targets[i]
		if pt.Key == sourceType || normalizeKeyForMatch(pt.Key) == srcNorm || normalizeKeyForMatch(pt.Label) == srcNorm {
			return pt
		}
		if sourceType == "post" && (pt.Key == "blog_posts" || pt.Key == "articles" || pt.Key == "posts") {
			return pt
		}
	}
	return nil
}

func validateMapping(mapping MigrationMapping, inventoryJSON string, targets map[string]models.PostType) error {
	var inventory MigrationInventory
	if err := json.Unmarshal([]byte(inventoryJSON), &inventory); err != nil {
		return err
	}
	sources := map[string]InventoryPostType{}
	for _, source := range inventory.PostTypes {
		sources[source.PostType] = source
	}
	tables := map[string][]string{}
	for _, table := range inventory.CustomTables {
		tables[table.Name] = table.Columns
	}
	for _, rule := range mapping.Types {
		if rule.TargetTypeID == "" {
			continue
		}
		source, ok := sources[rule.SourcePostType]
		if !ok {
			return invalid("Choose each source type once from the current inventory.")
		}
		delete(sources, rule.SourcePostType)
		target, ok := targets[rule.TargetTypeID]
		if !ok {
			return invalid("Choose an active destination type.")
		}
		fields := map[string]models.Field{}
		for _, field := range target.Fields {
			if field.Kind != "computed" && field.Kind != "password" {
				fields[field.ID] = field
			}
		}
		for _, fr := range rule.Fields {
			field, ok := fields[fr.DestinationFieldID]
			if !ok {
				return invalid("Choose each writable destination field only once.")
			}
			delete(fields, fr.DestinationFieldID)
			if fr.Transform == "custom_table_join" {
				if field.Kind != "repeater" || fr.SourcePath != "table."+fr.TableName {
					return invalid("Choose an inventory table and a repeater field for the join.")
				}
				columns, ok := tables[fr.TableName]
				if !ok {
					return invalid(fmt.Sprintf("Join table %q is missing from the source inventory.", fr.TableName))
				}
				if !slices.Contains(columns, fr.JoinColumn) {
					return invalid(fmt.Sprintf("Join column %q is missing from table %q.", fr.JoinColumn, fr.TableName))
				}
				continue
			}
			if fr.Transform != "copy" && fr.Transform != defaultTransformForField(field.Kind) {
				return invalid("Choose a supported transformation for " + field.Label + ".")
			}
			if fr.Transform == "acf_repeater" && inventory.SourceKind == "wxr" && len(inventory.ACFFieldKeys) == 0 {
				return invalid("ACF definitions are absent from this WXR export; exclude or provide ACF definitions before mapping " + field.Label + ".")
			}
			switch fr.SourcePath {
			case "post.title", "post.slug", "post.content", "post.excerpt", "post.author", "post.published_at":
			default:
				key, meta := strings.CutPrefix(fr.SourcePath, "meta.")
				if !meta || !slices.Contains(source.MetaKeys, key) {
					return invalid("Choose a source field from the current inventory for " + field.Label + ".")
				}
			}
		}
	}
	return nil
}

func defaultTransformForField(kind string) string {
	switch kind {
	case "richtext":
		return "gutenberg_to_lexical"
	case "slug":
		return "slugify"
	case "boolean":
		return "boolean"
	case "integer":
		return "integer"
	case "decimal":
		return "decimal"
	case "datetime":
		return "datetime"
	case "date":
		return "date"
	case "repeater":
		return "acf_repeater"
	case "relation":
		return "relation_lookup"
	default:
		return "copy"
	}
}

func seoSourceKeys(fieldKey string) (string, string) {
	switch fieldKey {
	case "seo_title":
		return "_yoast_wpseo_title", "rank_math_title"
	case "seo_description":
		return "_yoast_wpseo_metadesc", "rank_math_description"
	default:
		return "", ""
	}
}

func autoMatchFields(src InventoryPostType, tables []InventoryTable, target models.PostType) []FieldMappingRule {
	metaSet := map[string]bool{}
	for _, k := range src.MetaKeys {
		metaSet[k] = true
	}
	rules := []FieldMappingRule{}
	for _, field := range target.Fields {
		if field.Kind == "computed" || field.Kind == "password" {
			continue
		}
		if metaSet[field.Key] {
			rules = append(rules, FieldMappingRule{
				SourcePath:         "meta." + field.Key,
				DestinationFieldID: field.ID,
				Transform:          defaultTransformForField(field.Kind),
			})
			continue
		}
		yoast, rank := seoSourceKeys(field.Key)
		if yoast != "" {
			if metaSet[yoast] != metaSet[rank] {
				key := yoast
				if metaSet[rank] {
					key = rank
				}
				rules = append(rules, FieldMappingRule{SourcePath: "meta." + key, DestinationFieldID: field.ID, Transform: defaultTransformForField(field.Kind)})
			}
			continue
		}
		switch field.Key {
		case "title", "name", "question":
			rules = append(rules, FieldMappingRule{
				SourcePath:         "post.title",
				DestinationFieldID: field.ID,
				Transform:          "copy",
			})
		case "slug":
			rules = append(rules, FieldMappingRule{
				SourcePath:         "post.slug",
				DestinationFieldID: field.ID,
				Transform:          "slugify",
			})
		case "body", "content", "description", "answer":
			rules = append(rules, FieldMappingRule{
				SourcePath:         "post.content",
				DestinationFieldID: field.ID,
				Transform:          defaultTransformForField(field.Kind),
			})
		case "excerpt", "summary":
			rules = append(rules, FieldMappingRule{
				SourcePath:         "post.excerpt",
				DestinationFieldID: field.ID,
				Transform:          "copy",
			})
		default:
			if field.Kind == "repeater" {
				if tbl, joinCol := findCustomTableForField(src.PostType, field.Key, tables); tbl != "" {
					rules = append(rules, FieldMappingRule{
						SourcePath:         "table." + tbl,
						DestinationFieldID: field.ID,
						Transform:          "custom_table_join",
						TableName:          tbl,
						JoinColumn:         joinCol,
					})
				}
			}
		}
	}
	return rules
}

func findCustomTableForField(sourceType, fieldKey string, tables []InventoryTable) (string, string) {
	fk := sourceType + "_id"
	for _, tbl := range tables {
		if !slices.Contains(tbl.Columns, fk) {
			continue
		}
		if strings.HasSuffix(tbl.Name, "_"+fieldKey) || tbl.Name == fieldKey {
			return tbl.Name, fk
		}
	}
	return "", ""
}

type transformedPost struct {
	Values       map[string]json.RawMessage
	ClearFields  []string
	RelationRefs map[string][]string // fieldID -> []sourcePostID
	Diagnostics  []string
	FatalError   bool
	Hash         string
}

var (
	phpObjectPayloadRe  = regexp.MustCompile(`^[OC]:\d+:"`)
	phpMalformedSerRe   = regexp.MustCompile(`^(?:s:\d+:"|a:\d+:\{|i:[^;]*|d:[^;]*|b:[^;]*)`)
	pageBuilderMetaKeys = []string{"_elementor_data", "_fl_builder_data", "_et_pb_use_builder", "_wpb_vc_js_status"}
)

// unsafeSerializedPayloadReason detects PHP object payloads or malformed PHP serialized strings
// that failed safe decoding in parse.go without echoing raw payloads (W25).
func unsafeSerializedPayloadReason(raw any) string {
	s, ok := raw.(string)
	if !ok {
		return ""
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	if phpObjectPayloadRe.MatchString(trimmed) {
		return "rejected unsafe PHP serialized object payload"
	}
	if phpMalformedSerRe.MatchString(trimmed) && (strings.HasPrefix(trimmed, "s:") || strings.HasPrefix(trimmed, "a:")) {
		return "rejected malformed PHP serialized value"
	}
	return ""
}

func transformPost(
	snap NormalizedSnapshot,
	post NormalizedPost,
	rule TypeMappingRule,
	target models.PostType,
	mediaByURL map[string]string,
) transformedPost {
	fieldByID := make(map[string]models.Field, len(target.Fields))
	for _, f := range target.Fields {
		fieldByID[f.ID] = f
	}
	out := transformedPost{
		Values:       map[string]json.RawMessage{},
		RelationRefs: map[string][]string{},
		Diagnostics:  []string{},
	}

	mediaIssues := mediaDiagnostics(snap, post)
	out.Diagnostics = append(out.Diagnostics, mediaIssues...)
	out.FatalError = len(mediaIssues) > 0

	// Flag page-builder metadata so operators review layout parity before publication (W33).
	for _, builderKey := range pageBuilderMetaKeys {
		if val, exists := post.Meta[builderKey]; exists && val != nil && strings.TrimSpace(fmt.Sprint(val)) != "" {
			out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("Page builder metadata (%s) detected; review rendered layout before publication.", builderKey))
		}
	}

	mapped := make(map[string]bool, len(rule.Fields))
	for _, fr := range rule.Fields {
		mapped[fr.DestinationFieldID] = true
	}
	for _, field := range target.Fields {
		yoast, rank := seoSourceKeys(field.Key)
		if yoast == "" || field.Kind == "computed" || field.Kind == "password" || mapped[field.ID] {
			continue
		}
		y, yok := post.Meta[yoast]
		r, rok := post.Meta[rank]
		if (yok && y != nil && strings.TrimSpace(fmt.Sprint(y)) != "") || (rok && r != nil && strings.TrimSpace(fmt.Sprint(r)) != "") {
			out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("%s: choose a source mapping (Yoast %v; Rank Math %v).", field.Key, y, r))
			out.FatalError = true
		}
	}
	acf := acfRepeaterSource{postID: post.ID, meta: post.Meta, timezone: snap.Timezone, remaining: 2000}
	for _, fr := range rule.Fields {
		field, ok := fieldByID[fr.DestinationFieldID]
		if !ok || fr.SourcePath == "" {
			continue
		}
		if key, meta := strings.CutPrefix(fr.SourcePath, "meta."); meta {
			if issue := acf.keyIssue(key, field); issue != "" {
				out.Diagnostics = append(out.Diagnostics, issue)
				out.FatalError = true
				continue
			}
		}
		switch fr.Transform {
		case "acf_repeater":
			prefix := strings.TrimPrefix(fr.SourcePath, "meta.")
			rows, diags := acf.rows(prefix, field.Fields)
			if len(diags) > 0 {
				out.Diagnostics = append(out.Diagnostics, diags...)
				out.FatalError = true
			}
			encoded, _ := json.Marshal(rows)
			out.Values[field.ID] = encoded
		case "custom_table_join":
			rows, issues := joinCustomTableRows(fr.TableName, snap.CustomTables[fr.TableName], fr.JoinColumn, post.ID, field.Fields, snap.Timezone)
			if len(issues) > 0 {
				out.Diagnostics = append(out.Diagnostics, issues...)
				out.FatalError = true
			}
			encoded, _ := json.Marshal(rows)
			out.Values[field.ID] = encoded
		case "relation_lookup":
			raw, present := readSourcePath(post, fr.SourcePath)
			if !present {
				continue
			}
			ids := extractSourceIDList(raw)
			if len(ids) > 0 {
				out.RelationRefs[field.ID] = ids
			}
		default:
			raw, present := readSourcePath(post, fr.SourcePath)
			if !present {
				if fr.ValuePolicies != nil {
					applyMissingPolicy(fr.ValuePolicies.OnAbsent, fr.ValuePolicies.DefaultValue, fr.Transform, field, mediaByURL, snap.Timezone, &out)
				}
				continue
			}
			if raw == nil {
				if fr.ValuePolicies != nil {
					applyMissingPolicy(fr.ValuePolicies.OnNull, fr.ValuePolicies.DefaultValue, fr.Transform, field, mediaByURL, snap.Timezone, &out)
				}
				continue
			}
			if s, isStr := raw.(string); isStr && s == "" && fr.ValuePolicies != nil && fr.ValuePolicies.OnEmptyString != "" && fr.ValuePolicies.OnEmptyString != "write" {
				applyMissingPolicy(fr.ValuePolicies.OnEmptyString, fr.ValuePolicies.DefaultValue, fr.Transform, field, mediaByURL, snap.Timezone, &out)
				continue
			}
			if list, isSlice := raw.([]any); isSlice && len(list) == 0 && fr.ValuePolicies != nil {
				switch fr.ValuePolicies.OnEmptyList {
				case "preserve":
					continue
				case "clear":
					if !slices.Contains(out.ClearFields, field.ID) {
						out.ClearFields = append(out.ClearFields, field.ID)
					}
					continue
				case "write", "":
					out.Values[field.ID] = json.RawMessage("[]")
					continue
				}
			}
			if reason := unsafeSerializedPayloadReason(raw); reason != "" {
				out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("%s: %s.", fr.SourcePath, reason))
				out.FatalError = true
				continue
			}
			yoast, _ := seoSourceKeys(field.Key)
			if yoast != "" {
				value, ok := raw.(string)
				if !ok || seoTemplateRe.MatchString(value) {
					out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("%s: unsupported SEO value or template; review the source mapping.", field.Key))
					out.FatalError = true
					continue
				}
			}
			encoded, diags, fatal := applyScalarTransform(fr.Transform, field, raw, mediaByURL, snap.Timezone)
			out.Diagnostics = append(out.Diagnostics, diags...)
			if fatal {
				out.FatalError = true
				continue
			}
			if len(encoded) > 0 {
				out.Values[field.ID] = encoded
			}
		}
	}

	hashInput, _ := json.Marshal(struct {
		Values       map[string]json.RawMessage
		ClearFields  []string
		RelationRefs map[string][]string
	}{out.Values, out.ClearFields, out.RelationRefs})
	sum := sha256.Sum256(hashInput)
	out.Hash = hex.EncodeToString(sum[:])
	return out
}

func applyMissingPolicy(policy string, defaultVal any, transform string, field models.Field, mediaByURL map[string]string, timezone string, out *transformedPost) {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case "clear":
		if !slices.Contains(out.ClearFields, field.ID) {
			out.ClearFields = append(out.ClearFields, field.ID)
		}
	case "default":
		if defaultVal != nil {
			encoded, diags, fatal := applyScalarTransform(transform, field, defaultVal, mediaByURL, timezone)
			out.Diagnostics = append(out.Diagnostics, diags...)
			if fatal {
				out.FatalError = true
				return
			}
			if len(encoded) > 0 {
				out.Values[field.ID] = encoded
			}
		}
	case "preserve", "":
		// Leave existing destination value untouched.
	}
}

func readSourcePath(post NormalizedPost, path string) (any, bool) {
	switch path {
	case "post.title":
		return post.Title, post.Title != ""
	case "post.slug":
		if post.Slug != "" {
			return post.Slug, true
		}
		return post.Title, post.Title != ""
	case "post.content":
		return post.Content, strings.TrimSpace(post.Content) != ""
	case "post.excerpt":
		return post.Excerpt, strings.TrimSpace(post.Excerpt) != ""
	case "post.author":
		return post.Author, post.Author != ""
	case "post.published_at":
		return post.PublishedAt, post.PublishedAt != ""
	default:
		if strings.HasPrefix(path, "meta.") {
			key := strings.TrimPrefix(path, "meta.")
			v, ok := post.Meta[key]
			return v, ok
		}
		return nil, false
	}
}

func applyScalarTransform(transform string, field models.Field, raw any, mediaByURL map[string]string, timezone string) (json.RawMessage, []string, bool) {
	strVal := strings.TrimSpace(stringifyID(raw))
	if s, ok := raw.(string); ok {
		strVal = s
	}
	switch transform {
	case "gutenberg_to_lexical":
		converted := entries.ConvertGutenbergToLexical(strVal, mediaByURL)
		diags := make([]string, 0, len(converted.Diagnostics))
		missingImage := false
		for _, d := range converted.Diagnostics {
			if d.BlockName == "core/image" {
				missingImage = true
			}
			diags = append(diags, fmt.Sprintf("%s (%s): %s", field.Key, d.BlockName, d.Reason))
		}
		encoded, _ := json.Marshal(converted.Document)
		return encoded, diags, missingImage
	case "slugify":
		slug := slugifyText(strVal)
		if slug == "" {
			return nil, []string{fmt.Sprintf("%s: could not generate slug from empty value", field.Key)}, true
		}
		encoded, _ := json.Marshal(slug)
		return encoded, nil, false
	case "boolean":
		b, ok := parseStrictBool(raw)
		if !ok {
			return nil, []string{fmt.Sprintf("%s: unsupported boolean token %q", field.Key, strVal)}, true
		}
		encoded, _ := json.Marshal(b)
		return encoded, nil, false
	case "integer":
		n, err := strconv.ParseInt(strings.TrimSpace(strVal), 10, 64)
		if err != nil {
			return nil, []string{fmt.Sprintf("%s: %q is not a valid integer", field.Key, strVal)}, true
		}
		encoded, _ := json.Marshal(n)
		return encoded, nil, false
	case "decimal":
		d, err := numeric.Parse(strings.TrimSpace(strVal))
		if err != nil {
			return nil, []string{fmt.Sprintf("%s: %q is not a valid decimal", field.Key, strVal)}, true
		}
		encoded, _ := json.Marshal(d.String())
		return encoded, nil, false
	case "date":
		canonical, diag := parseMigrationDate(field.Key, strVal)
		if diag != "" {
			return nil, []string{diag}, true
		}
		encoded, _ := json.Marshal(canonical)
		return encoded, nil, false
	case "datetime":
		canonical, diag := parseMigrationDateTime(field.Key, strVal, timezone)
		if diag != "" {
			return nil, []string{diag}, true
		}
		encoded, _ := json.Marshal(canonical)
		return encoded, nil, false
	default:
		encoded, _ := json.Marshal(strVal)
		return encoded, nil, false
	}
}

func isZeroDateToken(trimmed string) bool {
	return strings.HasPrefix(trimmed, "0000-00-00")
}

func parseMigrationDate(fieldKey, raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isZeroDateToken(trimmed) {
		return "", fmt.Sprintf("%s: zero or empty date %q is invalid; resolve before import.", fieldKey, trimmed)
	}
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return "", fmt.Sprintf("%s: %q is not a valid YYYY-MM-DD date.", fieldKey, trimmed)
	}
	return parsed.Format("2006-01-02"), ""
}

// parseMigrationDateTime validates zero dates and detects ambiguous DST overlaps or
// nonexistent spring-forward gaps in the source site's timezone (W22).
func parseMigrationDateTime(fieldKey, raw, timezone string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isZeroDateToken(trimmed) {
		return "", fmt.Sprintf("%s: zero or empty date %q is invalid; resolve before import.", fieldKey, trimmed)
	}
	if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return parsed.Format(time.RFC3339), ""
	}
	if parsed, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		return parsed.Format(time.RFC3339), ""
	}
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", fmt.Sprintf("%s: unknown source timezone %q.", fieldKey, tz)
	}
	var layout string
	switch {
	case len(trimmed) == len("2006-01-02 15:04:05") && trimmed[10] == ' ':
		layout = "2006-01-02 15:04:05"
	case len(trimmed) == len("2006-01-02T15:04:05") && trimmed[10] == 'T':
		layout = "2006-01-02T15:04:05"
	default:
		return "", fmt.Sprintf("%s: %q is not a valid datetime.", fieldKey, trimmed)
	}
	parsed, err := time.ParseInLocation(layout, trimmed, loc)
	if err != nil {
		return "", fmt.Sprintf("%s: %q is not a valid datetime.", fieldKey, trimmed)
	}
	// Detect nonexistent spring-forward DST gap (Go shifts wall-clock time forward).
	if parsed.In(loc).Format(layout) != trimmed {
		return "", fmt.Sprintf("%s: nonexistent daylight-saving time gap %q in %s; provide an explicit UTC offset.", fieldKey, trimmed, tz)
	}
	// Detect fall-back DST overlap where two distinct instants share the exact same wall clock in loc.
	if parsed.Add(time.Hour).In(loc).Format(layout) == trimmed || parsed.Add(-time.Hour).In(loc).Format(layout) == trimmed {
		return "", fmt.Sprintf("%s: ambiguous daylight-saving time overlap %q in %s; provide an explicit UTC offset.", fieldKey, trimmed, tz)
	}
	return parsed.Format(time.RFC3339), ""
}

func parseStrictBool(raw any) (bool, bool) {
	switch v := raw.(type) {
	case bool:
		return v, true
	case int:
		return v == 1, v == 0 || v == 1
	case int64:
		return v == 1, v == 0 || v == 1
	case float64:
		return v == 1, v == 0 || v == 1
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "yes":
			return true, true
		case "0", "false", "no":
			return false, true
		default:
			return false, false
		}
	default:
		return false, false
	}
}

func extractSourceIDList(raw any) []string {
	switch v := raw.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if id := stringifyID(item); id != "" {
				out = append(out, id)
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if id := strings.TrimSpace(item); id != "" {
				out = append(out, id)
			}
		}
		return out
	default:
		if id := stringifyID(raw); id != "" {
			return []string{id}
		}
		return nil
	}
}

type mappedRepeaterRow struct {
	ID     string                     `json:"id"`
	Values map[string]json.RawMessage `json:"values"`
}

func stableRowID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:21]
}

type acfRowKey struct {
	index, child string
}

type acfRepeaterSource struct {
	rowKeys   map[string][]acfRowKey
	postID    string
	meta      map[string]any
	timezone  string
	remaining int
}

func parseACFRowKey(key string) (acfRowKey, bool) {
	raw, child, found := strings.Cut(key, "_")
	digits := strings.TrimLeft(raw, "+-")
	if !found || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return acfRowKey{}, false
	}
	return acfRowKey{index: raw, child: child}, true
}

// A nested value can be the only evidence of a row if its count is missing.
func matchesACFChild(key string, field models.Field) bool {
	if key == field.Key {
		return true
	}
	suffix, found := strings.CutPrefix(key, field.Key+"_")
	if !found || field.Kind != "repeater" {
		return false
	}
	row, ok := parseACFRowKey(suffix)
	if !ok {
		return false
	}
	for _, child := range field.Fields {
		if matchesACFChild(row.child, child) {
			return true
		}
	}
	return false
}

func (acf *acfRepeaterSource) indexRows() {
	acf.rowKeys = make(map[string][]acfRowKey)
	for key := range acf.meta {
		for i, char := range key {
			if char == '_' {
				if row, ok := parseACFRowKey(key[i+1:]); ok {
					acf.rowKeys[key[:i]] = append(acf.rowKeys[key[:i]], row)
				}
			}
		}
	}
}

func (acf *acfRepeaterSource) keyIssue(path string, field models.Field) string {
	if _, present := acf.meta[path]; !present || field.ACFFieldKey == "" {
		return ""
	}
	if acf.meta["_"+path] != field.ACFFieldKey {
		return path + ": missing or incorrect ACF field key."
	}
	return ""
}

func repeaterValues(source map[string]any, fields []models.Field, prefix, path string, acf *acfRepeaterSource, timezone string) (map[string]json.RawMessage, []string) {
	values := map[string]json.RawMessage{}
	var issues []string
	hasMappedChild := false
	for _, field := range fields {
		raw, exists := source[prefix+field.Key]
		hasMappedChild = hasMappedChild || exists
		if acf != nil {
			if issue := acf.keyIssue(prefix+field.Key, field); issue != "" {
				issues = append(issues, issue)
				continue
			}
		}
		if field.Kind == "repeater" && acf != nil {
			rows, failures := acf.rows(prefix+field.Key, field.Fields)
			issues = append(issues, failures...)
			if exists {
				values[field.ID], _ = json.Marshal(rows)
			}
			continue
		}
		if !exists {
			continue
		}
		// Preserve ordered nested gallery/relation ID lists inside repeaters (W24).
		if field.Kind == "media" || field.Kind == "relation" {
			switch raw.(type) {
			case []any, []string:
				ids := extractSourceIDList(raw)
				values[field.ID], _ = json.Marshal(ids)
				continue
			}
		}
		encoded, _, fatal := applyScalarTransform(defaultTransformForField(field.Kind), field, raw, nil, timezone)
		if fatal {
			issues = append(issues, fmt.Sprintf("%s%s: invalid %s value.", path, field.Key, field.Kind))
			continue
		}
		if len(encoded) > 0 {
			values[field.ID] = encoded
		}
	}
	if acf != nil && !hasMappedChild && len(issues) == 0 {
		issues = append(issues, strings.TrimSuffix(prefix, "_")+": missing ACF repeater row.")
	}
	return values, issues
}

func (acf *acfRepeaterSource) rows(prefix string, subfields []models.Field) ([]mappedRepeaterRow, []string) {
	countRaw, declared := acf.meta[prefix]
	var count int
	if declared {
		var err error
		count, err = strconv.Atoi(strings.TrimSpace(fmt.Sprint(countRaw)))
		if err != nil || count < 0 || count > 200 {
			return []mappedRepeaterRow{}, []string{prefix + ": invalid ACF repeater row count."}
		}
	}
	if acf.rowKeys == nil {
		acf.indexRows()
	}
	for _, field := range subfields {
		last := -1
		for _, row := range acf.rowKeys[prefix] {
			if !matchesACFChild(row.child, field) {
				continue
			}
			index, err := strconv.Atoi(row.index)
			if err != nil || index < 0 || strconv.Itoa(index) != row.index {
				return nil, []string{fmt.Sprintf("%s: invalid ACF row index for %s.", prefix, field.Key)}
			}
			last = max(last, index)
		}
		if last >= count {
			if !declared {
				return nil, []string{prefix + ": missing ACF repeater row count."}
			}
			return nil, []string{fmt.Sprintf("%s_%d: ACF row exceeds declared count.", prefix, last)}
		}
	}
	if count > acf.remaining {
		return nil, []string{prefix + ": too many ACF repeater rows in this post."}
	}
	acf.remaining -= count
	var issues []string
	rows := make([]mappedRepeaterRow, 0, count)
	for i := 0; i < count; i++ {
		rowID := stableRowID("acf", acf.postID, prefix, strconv.Itoa(i))
		rowPrefix := fmt.Sprintf("%s_%d_", prefix, i)
		vals, failures := repeaterValues(acf.meta, subfields, rowPrefix, rowPrefix, acf, acf.timezone)
		issues = append(issues, failures...)
		rows = append(rows, mappedRepeaterRow{ID: rowID, Values: vals})
	}
	return rows, issues
}

func customTableRowKey(row map[string]any) string {
	if key := stringifyID(row["key"]); key != "" {
		return key
	}
	return stringifyID(row["id"])
}

func joinCustomTableRows(tableName string, tableRows []map[string]any, joinCol, postID string, subfields []models.Field, timezone string) ([]mappedRepeaterRow, []string) {
	rows := []mappedRepeaterRow{}
	var issues []string
	viewings := tableName == "viewings" || strings.HasSuffix(tableName, "_viewings")
	starts := make(map[string]time.Time)
	keys := make(map[string]string)
	for idx, tr := range tableRows {
		if stringifyID(tr[joinCol]) != postID {
			continue
		}
		rowKey := customTableRowKey(tr)
		if rowKey == "" {
			issues = append(issues, fmt.Sprintf("%s row %d has no key or ID.", tableName, idx+1))
			continue
		}
		rowID := stableRowID("table", tableName, postID, rowKey)
		if _, duplicate := keys[rowID]; duplicate {
			issues = append(issues, fmt.Sprintf("%s has duplicate child key %s.", tableName, rowKey))
			continue
		}
		keys[rowID] = rowKey
		if viewings {
			start, err := time.Parse(time.RFC3339, stringifyID(tr["starts_at"]))
			if err != nil {
				issues = append(issues, fmt.Sprintf("%s row %s needs an RFC 3339 starts_at value.", tableName, rowKey))
				continue
			}
			starts[rowID] = start
		}
		vals, failures := repeaterValues(tr, subfields, "", fmt.Sprintf("%s[%s].", tableName, rowKey), nil, timezone)
		issues = append(issues, failures...)
		rows = append(rows, mappedRepeaterRow{ID: rowID, Values: vals})
	}
	if viewings {
		slices.SortFunc(rows, func(a, b mappedRepeaterRow) int {
			if order := starts[a.ID].Compare(starts[b.ID]); order != 0 {
				return order
			}
			return strings.Compare(keys[a.ID], keys[b.ID])
		})
	}
	return rows, issues
}

const draftConflict = "The source changed and the current draft does not match the last import. Review both versions before importing."

func (r migratedRecordRow) conflictsWith(hash string) bool {
	return r.LastHash != hash && (r.LastDraftID == "" || r.CurrentDraftID != r.LastDraftID)
}

func migrationLocale(target models.PostType, post NormalizedPost) string {
	if len(target.Locales) == 0 {
		return ""
	}
	if post.Locale != "" && slices.Contains(target.Locales, post.Locale) {
		return post.Locale
	}
	return target.DefaultLocale
}

func inspectJoin(snap NormalizedSnapshot, sourceType string, rule FieldMappingRule) JoinEvidence {
	result := JoinEvidence{SourceType: sourceType, Table: rule.TableName, Column: rule.JoinColumn}
	children := map[string]int{}
	for _, post := range snap.Posts {
		if post.Type == sourceType {
			result.RootsBefore++
			children[post.ID] = 0
		}
	}
	seen := map[[2]string]bool{}
	for _, row := range snap.CustomTables[rule.TableName] {
		parent := stringifyID(row[rule.JoinColumn])
		if _, ok := children[parent]; !ok {
			result.Orphans++
			continue
		}
		children[parent]++
		if key := customTableRowKey(row); key != "" {
			child := [2]string{parent, key}
			if seen[child] {
				result.Duplicates++
			}
			seen[child] = true
		}
	}
	result.RootsAfter = len(children)
	for _, count := range children {
		if count == 0 {
			result.Unmatched++
		}
		result.MaxChildren = max(result.MaxChildren, count)
	}
	return result
}

func relationTargetTypes(snap NormalizedSnapshot, mapping MigrationMapping, targets map[string]models.PostType) map[string]string {
	rules := make(map[string]TypeMappingRule, len(mapping.Types))
	for _, rule := range mapping.Types {
		rules[rule.SourcePostType] = rule
	}
	index := make(map[string]string, len(snap.Posts))
	for _, post := range snap.Posts {
		rule := rules[post.Type]
		target := targets[rule.TargetTypeID]
		if target.ActiveID != "" && (len(rule.IncludeStatuses) == 0 || slices.Contains(rule.IncludeStatuses, post.Status)) {
			index[post.ID] = target.Key
		} else {
			index[post.ID] = ""
		}
	}
	return index
}

func (post *transformedPost) validateRelations(target models.PostType, index map[string]string) {
	for _, field := range target.Fields {
		for _, id := range post.RelationRefs[field.ID] {
			key, present := index[id]
			if !present {
				post.Diagnostics = append(post.Diagnostics, "Referenced WordPress post ID "+id+" is not present in snapshot.")
			} else if field.Constraints != nil && key != field.Constraints.TargetTypeKey {
				post.Diagnostics = append(post.Diagnostics, "Referenced WordPress post ID "+id+" is not mapped to "+field.Constraints.TargetTypeKey+".")
			} else {
				continue
			}
			post.FatalError = true
		}
	}
}

func PreviewMapping(
	snap NormalizedSnapshot,
	mapping MigrationMapping,
	targetsByID map[string]models.PostType,
	existing map[string]migratedRecordRow,
	mediaByURL map[string]string,
) MigrationReport {
	report := MigrationReport{
		Mode:    "dry_run",
		Records: []PreviewRecord{},
	}
	relationTypes := relationTargetTypes(snap, mapping, targetsByID)

	for _, rule := range mapping.Types {
		if rule.TargetTypeID == "" {
			continue
		}
		target, ok := targetsByID[rule.TargetTypeID]
		if !ok || target.ActiveID == "" {
			continue
		}
		for _, field := range rule.Fields {
			if field.Transform == "custom_table_join" {
				report.Joins = append(report.Joins, inspectJoin(snap, rule.SourcePostType, field))
			}
		}
		posts, translationIssues := translationPosts(snap, mapping, target, rule.SourcePostType)
		for _, post := range posts {
			if len(rule.IncludeStatuses) > 0 && !slices.Contains(rule.IncludeStatuses, post.Status) {
				report.TotalRecords++
				report.SkippedCount++
				report.ExcludedCount++
				report.Records = append(report.Records, PreviewRecord{
					SourceID:      post.ID,
					SourceType:    post.Type,
					Locale:        migrationLocale(target, post),
					Title:         post.Title,
					TargetTypeKey: target.Key,
					Action:        "skip",
					Excluded:      true,
					Diagnostics:   append([]string{"Excluded by status filter (" + post.Status + ")."}, mediaDiagnostics(snap, post)...),
				})
				continue
			}
			report.TotalRecords++
			transformed := transformPost(snap, post, rule, target, mediaByURL)
			transformed.validateRelations(target, relationTypes)
			issues := append(translationIssues[post.ID], translationSafety(post, posts, rule, target, existing)...)
			if len(issues) > 0 {
				transformed.Diagnostics = append(transformed.Diagnostics, issues...)
				transformed.FatalError = true
			}
			locale := migrationLocale(target, post)
			recKey := recordKey(post.Type, post.ID, locale)
			action := "create"
			if prev, exists := existing[recKey]; exists {
				if prev.LastHash == transformed.Hash {
					action = "skip"
				} else if prev.conflictsWith(transformed.Hash) {
					action = "conflict"
					transformed.Diagnostics = append(transformed.Diagnostics, draftConflict)
				} else {
					action = "update"
				}
			}
			if transformed.FatalError {
				action = "error"
				report.ErrorCount++
			} else if action == "conflict" {
				report.ErrorCount++
			} else {
				if len(transformed.Diagnostics) > 0 {
					report.WarningCount++
				}
				switch action {
				case "create":
					report.CreatedCount++
				case "update":
					report.UpdatedCount++
				default:
					report.SkippedCount++
				}
			}
			report.Records = append(report.Records, PreviewRecord{
				SourceID:         post.ID,
				SourceType:       post.Type,
				Locale:           locale,
				Title:            post.Title,
				TargetTypeKey:    target.Key,
				Action:           action,
				MappedFieldCount: len(transformed.Values) + len(transformed.RelationRefs),
				Diagnostics:      transformed.Diagnostics,
			})
		}
	}
	return report
}
