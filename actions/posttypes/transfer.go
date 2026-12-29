package posttypes

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

type SchemaPackage struct {
	SchemaVersion int             `json:"schemaVersion"`
	PostType      models.PostType `json:"postType"`
}

func Export(ctx context.Context, id string) (SchemaPackage, error) {
	pt, err := Get(ctx, id, false)
	if err != nil {
		return SchemaPackage{}, err
	}
	pt.ID = ""
	pt.CandidateID = ""
	pt.ActiveID = ""
	return SchemaPackage{SchemaVersion: 1, PostType: pt}, nil
}

func ParseSchemaPackage(raw []byte) (models.PostType, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || len(trimmed) > 262144 {
		return models.PostType{}, invalid("Provide a valid Halo CMS schema JSON package.")
	}
	var pkg SchemaPackage
	if err := jsonv2.Unmarshal([]byte(trimmed), &pkg, jsonv2.RejectUnknownMembers(true)); err != nil {
		return models.PostType{}, invalid("Provide a valid Halo CMS schema JSON package.")
	}
	if pkg.SchemaVersion != 1 {
		return models.PostType{}, invalid("Unsupported schema package version.")
	}
	pt := pkg.PostType
	pt.ID, pt.CandidateID, pt.ActiveID = "", "", ""
	pt.ACFGroupKey = ""
	pt.Fields = clearFieldIDs(pt.Fields)
	check := pt
	check.Fields = assignPreviewIDs(pt.Fields, "preview")
	if err := validate(check); err != nil {
		return models.PostType{}, err
	}
	return pt, nil
}

func assignPreviewIDs(fields []models.Field, prefix string) []models.Field {
	result := make([]models.Field, len(fields))
	for i, f := range fields {
		f.ID = fmt.Sprintf("%s-%d", prefix, i)
		if len(f.Fields) > 0 {
			f.Fields = assignPreviewIDs(f.Fields, f.ID)
		}
		if len(f.Layouts) > 0 {
			layouts := make([]models.FieldLayout, len(f.Layouts))
			for j, l := range f.Layouts {
				l.ID = fmt.Sprintf("%s-l-%d", f.ID, j)
				l.Fields = assignPreviewIDs(l.Fields, l.ID)
				layouts[j] = l
			}
			f.Layouts = layouts
		}
		result[i] = f
	}
	return result
}

type SchemaChange struct {
	FieldKey string `json:"fieldKey"`
	Change   string `json:"change"`
	Detail   string `json:"detail"`
}

type MigrationReport struct {
	HasPendingChanges bool           `json:"hasPendingChanges"`
	Compatible        bool           `json:"compatible"`
	AffectedEntries   int            `json:"affectedEntries"`
	Changes           []SchemaChange `json:"changes"`
}

func MigrationPreview(ctx context.Context, id string) (MigrationReport, error) {
	row, err := loadType(ctx, id)
	if err != nil {
		return MigrationReport{}, err
	}
	affected, err := db.Table("documents").WhereEq("type_id", id).Count(ctx)
	if err != nil {
		return MigrationReport{}, err
	}
	report := MigrationReport{
		HasPendingChanges: row.CandidateID != row.ActiveID,
		Compatible:        true,
		AffectedEntries:   affected,
		Changes:           []SchemaChange{},
	}
	if row.ActiveID == "" {
		report.Changes = append(report.Changes, SchemaChange{
			FieldKey: row.Key,
			Change:   "added",
			Detail:   "First activation makes this post type available for private drafts.",
		})
		return report, nil
	}
	if row.CandidateID == row.ActiveID {
		return report, nil
	}
	active, _, err := loadRevision(ctx, id, row.ActiveID)
	if err != nil {
		return MigrationReport{}, err
	}
	candidate, _, err := loadRevision(ctx, id, row.CandidateID)
	if err != nil {
		return MigrationReport{}, err
	}
	if err := compatible(active, candidate); err != nil {
		report.Compatible = false
		report.Changes = append(report.Changes, SchemaChange{
			FieldKey: row.Key,
			Change:   "incompatible",
			Detail:   err.Error(),
		})
	}
	if active.Label != candidate.Label || active.Plural != candidate.Plural {
		report.Changes = append(report.Changes, SchemaChange{
			FieldKey: row.Key,
			Change:   "label_changed",
			Detail:   fmt.Sprintf("Labels updated to %q / %q.", candidate.Label, candidate.Plural),
		})
	}
	activeByID := make(map[string]models.Field, len(active.Fields))
	activePos := make(map[string]int, len(active.Fields))
	for i, f := range active.Fields {
		activeByID[f.ID] = f
		activePos[f.ID] = i
	}
	for i, f := range candidate.Fields {
		prev, existed := activeByID[f.ID]
		if !existed {
			report.Changes = append(report.Changes, SchemaChange{
				FieldKey: f.Key,
				Change:   "added",
				Detail:   fmt.Sprintf("Added optional %s field %q.", f.Kind, f.Label),
			})
			continue
		}
		if prev.Label != f.Label || prev.Help != f.Help || prev.Tab != f.Tab {
			report.Changes = append(report.Changes, SchemaChange{
				FieldKey: f.Key,
				Change:   "label_changed",
				Detail:   fmt.Sprintf("Updated presentation settings for %q.", f.Label),
			})
		}
		if activePos[f.ID] != i {
			report.Changes = append(report.Changes, SchemaChange{
				FieldKey: f.Key,
				Change:   "reordered",
				Detail:   fmt.Sprintf("Moved %q from position %d to %d.", f.Label, activePos[f.ID]+1, i+1),
			})
		}
	}
	return report, nil
}

func DuplicateTemplate(ctx context.Context, id string) (models.PostType, error) {
	pt, err := Get(ctx, id, false)
	if err != nil {
		return models.PostType{}, err
	}
	pt.ID = ""
	pt.CandidateID = ""
	pt.ActiveID = ""
	pt.Label = pt.Label + " copy"
	pt.Plural = pt.Plural + " copy"
	pt.Key = trimKey(pt.Key+"_copy", 64)
	pt.ACFGroupKey = ""
	pt.Fields = clearFieldIDs(pt.Fields)
	return pt, nil
}

func clearFieldIDs(fields []models.Field) []models.Field {
	result := make([]models.Field, len(fields))
	for i, f := range fields {
		f.ID = ""
		f.ACFFieldKey = ""
		if len(f.Fields) > 0 {
			f.Fields = clearFieldIDs(f.Fields)
		}
		if len(f.Layouts) > 0 {
			layouts := make([]models.FieldLayout, len(f.Layouts))
			for j, l := range f.Layouts {
				l.ID = ""
				l.Fields = clearFieldIDs(l.Fields)
				layouts[j] = l
			}
			f.Layouts = layouts
		}
		result[i] = f
	}
	return result
}

type ACFImportItem struct {
	Comparison string `json:"comparison,omitempty"`
	SourceKey  string `json:"sourceKey"`
	SourceName string `json:"sourceName"`
	SourceType string `json:"sourceType"`
	TargetKey  string `json:"targetKey,omitempty"`
	TargetKind string `json:"targetKind,omitempty"`
	Status     string `json:"status"`
	Note       string `json:"note,omitempty"`
}

type ACFImportResult struct {
	Definition models.PostType `json:"definition"`
	Report     []ACFImportItem `json:"report"`
}

func (result *ACFImportResult) Compare(types []models.PostType) string {
	var matched models.PostType
	keyTaken := false
	for _, pt := range types {
		if pt.Key == result.Definition.Key {
			keyTaken = true
		}
		if pt.ACFGroupKey == result.Definition.ACFGroupKey {
			matched = pt
			break
		}
	}
	previous := make(map[string]models.Field)
	incoming := make(map[string]models.Field)
	indexACFFields(matched.Fields, previous)
	indexACFFields(result.Definition.Fields, incoming)
	for i := range result.Report {
		item := &result.Report[i]
		old, exists := previous[item.SourceKey]
		delete(previous, item.SourceKey)
		field, supported := incoming[item.SourceKey]
		switch {
		case !supported && !exists:
			continue
		case matched.ID == "" && keyTaken:
			item.Comparison = "ambiguous"
			item.Note = strings.TrimSpace(item.Note + " The type key is in use by a different definition. Choose a new type key before saving.")
		case !exists:
			item.Comparison = "added"
		case !supported:
			item.Comparison = "changed"
		case reflect.DeepEqual(clearFieldIDs([]models.Field{old}), clearFieldIDs([]models.Field{field})):
			item.Comparison = "unchanged"
		default:
			item.Comparison = "changed"
		}
	}
	keys := make([]string, 0, len(previous))
	for key := range previous {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		field := previous[key]
		result.Report = append(result.Report, ACFImportItem{
			SourceKey: key, SourceName: field.Key, SourceType: field.Kind, Status: "native",
			Comparison: "missing", Note: "The group no longer contains this field. The saved field has not changed.",
		})
	}
	return matched.ID
}

func indexACFFields(fields []models.Field, index map[string]models.Field) {
	for _, field := range fields {
		if field.ACFFieldKey != "" {
			index[field.ACFFieldKey] = field
		}
		indexACFFields(field.Fields, index)
		for _, layout := range field.Layouts {
			indexACFFields(layout.Fields, index)
		}
	}
}

type acfGroup struct {
	Key    string     `json:"key"`
	Title  string     `json:"title"`
	Fields []acfField `json:"fields"`
}

type acfField struct {
	Key              string               `json:"key"`
	Label            string               `json:"label"`
	Name             string               `json:"name"`
	Type             string               `json:"type"`
	Instructions     string               `json:"instructions"`
	Required         any                  `json:"required"`
	Choices          map[string]string    `json:"choices"`
	Multiple         any                  `json:"multiple"`
	Min              any                  `json:"min"`
	Max              any                  `json:"max"`
	Step             any                  `json:"step"`
	PostType         any                  `json:"post_type"`
	SubFields        []acfField           `json:"sub_fields"`
	Layouts          map[string]acfLayout `json:"layouts"`
	ConditionalLogic json.RawMessage      `json:"conditional_logic"`
}

type acfLayout struct {
	Key       string     `json:"key"`
	Name      string     `json:"name"`
	Label     string     `json:"label"`
	SubFields []acfField `json:"sub_fields"`
}

func ParseACFJSON(raw []byte) (ACFImportResult, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || len(trimmed) > 262144 {
		return ACFImportResult{}, invalid("Provide valid ACF field group JSON.")
	}
	var groups []acfGroup
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &groups); err != nil || len(groups) == 0 {
			return ACFImportResult{}, invalid("ACF JSON must contain at least one field group.")
		}
	} else {
		var single acfGroup
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return ACFImportResult{}, invalid("Provide valid ACF field group JSON.")
		}
		groups = []acfGroup{single}
	}
	if len(groups) != 1 {
		return ACFImportResult{}, invalid("Import one ACF field group at a time.")
	}
	group := groups[0]
	if !acfKeyPattern.MatchString(group.Key) {
		return ACFImportResult{}, invalid("Provide an ACF group key without surrounding spaces.")
	}
	if err := checkACFKeys(group.Fields, make(map[string]bool)); err != nil {
		return ACFImportResult{}, err
	}
	label := strings.TrimSpace(group.Title)
	if label == "" {
		label = "Imported type"
	}
	plural := label
	if !strings.HasSuffix(strings.ToLower(plural), "s") {
		plural += "s"
	}
	typeKey := sanitizeKey(label, "imported_type")
	report := []ACFImportItem{}
	fields := convertACFFields(group.Fields, 0, &report)
	for _, item := range report {
		if item.Status == "blocked" {
			return ACFImportResult{}, invalid(item.Note)
		}
	}
	return ACFImportResult{
		Definition: models.PostType{
			ACFGroupKey: group.Key,
			Label:       label,
			Plural:      plural,
			Key:         typeKey,
			Kind:        "collection",
			Fields:      fields,
		},
		Report: report,
	}, nil
}

func checkACFKeys(fields []acfField, seen map[string]bool) error {
	for _, field := range fields {
		if !acfKeyPattern.MatchString(field.Key) || seen[field.Key] {
			return invalid("Each ACF field must have a unique key without surrounding spaces.")
		}
		seen[field.Key] = true
		if err := checkACFKeys(field.SubFields, seen); err != nil {
			return err
		}
		for _, layout := range field.Layouts {
			if err := checkACFKeys(layout.SubFields, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

func convertACFFields(source []acfField, depth int, report *[]ACFImportItem) []models.Field {
	result := make([]models.Field, 0, len(source))
	bySource := map[string]models.Field{}
	usedKeys := map[string]bool{}
	currentTab := ""
	pendingConds := map[int]json.RawMessage{}

	for _, item := range source {
		if item.Type == "tab" {
			currentTab = strings.TrimSpace(item.Label)
			*report = append(*report, ACFImportItem{
				SourceKey: item.Key, SourceName: item.Name, SourceType: item.Type,
				Status: "presentation", Note: fmt.Sprintf("Applied tab %q to following fields.", currentTab),
			})
			continue
		}
		if item.Type == "message" || item.Type == "accordion" {
			*report = append(*report, ACFImportItem{
				SourceKey: item.Key, SourceName: item.Name, SourceType: item.Type,
				Status: "presentation", Note: "Presentation-only control skipped.",
			})
			continue
		}
		key := uniqueKey(sanitizeKey(item.Name, sanitizeKey(item.Label, "field")), usedKeys)
		label := strings.TrimSpace(item.Label)
		if label == "" {
			label = key
		}
		field := models.Field{
			ACFFieldKey: item.Key,
			Key:         key,
			Label:       label,
			Required:    asTruthy(item.Required),
			Help:        truncateBytes(strings.TrimSpace(item.Instructions), 500),
		}
		if depth == 0 && currentTab != "" {
			field.Tab = truncateBytes(currentTab, 64)
		}
		status, note, ok := mapACFFieldKind(item, &field, depth, report)
		if !ok {
			*report = append(*report, ACFImportItem{
				SourceKey: item.Key, SourceName: item.Name, SourceType: item.Type,
				Status: "unsupported", Note: note,
			})
			continue
		}
		usedKeys[key] = true
		if item.Key != "" {
			bySource[item.Key] = field
		}
		idx := len(result)
		result = append(result, field)
		if item.ConditionalLogic != nil {
			pendingConds[idx] = item.ConditionalLogic
		}
		*report = append(*report, ACFImportItem{
			SourceKey: item.Key, SourceName: item.Name, SourceType: item.Type,
			TargetKey: key, TargetKind: field.Kind, Status: status, Note: note,
		})
	}
	for idx := range result {
		conds, ok := parseACFConditions(pendingConds[idx], bySource)
		if !ok {
			*report = append(*report, ACFImportItem{Status: "blocked", Note: fmt.Sprintf("Cannot import conditions for %s. Use one group of supported rules on sibling fields.", result[idx].Key)})
			return nil
		}
		result[idx].Conditions = conds
	}
	return result
}

func mapACFFieldKind(item acfField, target *models.Field, depth int, report *[]ACFImportItem) (string, string, bool) {
	switch item.Type {
	case "text":
		target.Kind = "text"
		return "native", "", true
	case "textarea":
		target.Kind = "textarea"
		return "native", "", true
	case "wysiwyg":
		target.Kind = "textarea"
		return "converted", "Mapped rich text to long text until Lexical editor is available.", true
	case "email":
		target.Kind = "email"
		return "native", "", true
	case "url":
		target.Kind = "url"
		return "native", "", true
	case "true_false":
		target.Kind = "boolean"
		return "native", "", true
	case "number":
		stepStr := asString(item.Step)
		if strings.Contains(stepStr, ".") || strings.Contains(asString(item.Min), ".") || strings.Contains(asString(item.Max), ".") {
			target.Kind = "decimal"
			c := &models.Constraints{MinDecimal: asString(item.Min), MaxDecimal: asString(item.Max)}
			if c.MinDecimal != "" || c.MaxDecimal != "" {
				target.Constraints = c
			}
			return "native", "", true
		}
		target.Kind = "integer"
		minV, hasMin := asInt64(item.Min)
		maxV, hasMax := asInt64(item.Max)
		stepV, hasStep := asInt64(item.Step)
		c := &models.Constraints{}
		if hasMin {
			c.Min = &minV
		}
		if hasMax {
			c.Max = &maxV
		}
		if hasStep && stepV > 0 {
			c.Step = &stepV
		}
		if c.Min != nil || c.Max != nil || c.Step != nil {
			target.Constraints = c
		}
		return "native", "", true
	case "date_picker":
		target.Kind = "date"
		return "native", "", true
	case "time_picker":
		target.Kind = "time"
		return "native", "", true
	case "date_time_picker":
		target.Kind = "datetime"
		return "native", "", true
	case "select", "radio", "button_group", "checkbox":
		opts := convertACFChoices(item.Choices)
		if len(opts) == 0 {
			return "unsupported", "Choice field has no options.", false
		}
		target.Constraints = &models.Constraints{Options: opts}
		switch item.Type {
		case "select":
			if asTruthy(item.Multiple) {
				target.Kind = "multiselect"
			} else {
				target.Kind = "select"
			}
		case "radio", "button_group":
			target.Kind = "radio"
		case "checkbox":
			target.Kind = "checkbox_group"
		}
		return "native", "", true
	case "group":
		if depth >= 4 {
			return "unsupported", "Exceeds maximum nesting depth.", false
		}
		children := convertACFFields(item.SubFields, depth+1, report)
		if len(children) == 0 {
			return "unsupported", "Group has no supported sub-fields.", false
		}
		target.Kind = "group"
		target.Fields = children
		return "native", "", true
	case "repeater":
		if depth >= 4 {
			return "unsupported", "Exceeds maximum nesting depth.", false
		}
		children := convertACFFields(item.SubFields, depth+1, report)
		if len(children) == 0 {
			return "unsupported", "Repeater has no supported sub-fields.", false
		}
		target.Kind = "repeater"
		target.Fields = children
		minV, hasMin := asInt(item.Min)
		maxV, hasMax := asInt(item.Max)
		c := &models.Constraints{}
		if hasMin && minV >= 0 {
			c.MinItems = &minV
		}
		if hasMax && maxV >= 1 {
			c.MaxItems = &maxV
		}
		if c.MinItems != nil || c.MaxItems != nil {
			target.Constraints = c
		}
		return "native", "", true
	case "flexible_content":
		if depth >= 4 {
			return "unsupported", "Exceeds maximum nesting depth.", false
		}
		keys := make([]string, 0, len(item.Layouts))
		for k := range item.Layouts {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		layouts := make([]models.FieldLayout, 0, len(keys))
		usedLayoutKeys := map[string]bool{}
		for _, k := range keys {
			layout := item.Layouts[k]
			children := convertACFFields(layout.SubFields, depth+1, report)
			if len(children) == 0 {
				continue
			}
			lKey := uniqueKey(sanitizeKey(layout.Name, sanitizeKey(layout.Label, "layout")), usedLayoutKeys)
			usedLayoutKeys[lKey] = true
			lLabel := strings.TrimSpace(layout.Label)
			if lLabel == "" {
				lLabel = lKey
			}
			layouts = append(layouts, models.FieldLayout{Key: lKey, Label: lLabel, Fields: children})
		}
		if len(layouts) == 0 {
			return "unsupported", "Flexible content has no supported layouts.", false
		}
		target.Kind = "flexible"
		target.Layouts = layouts
		return "native", "", true
	case "post_object", "relationship":
		target.Kind = "relation"
		targetKey := firstACFPostType(item.PostType)
		card := "one"
		if item.Type == "relationship" || asTruthy(item.Multiple) {
			card = "many"
		}
		target.Constraints = &models.Constraints{TargetTypeKey: targetKey, Cardinality: card}
		return "converted", fmt.Sprintf("Verify target post type key %q before activation.", targetKey), true
	default:
		return "unsupported", fmt.Sprintf("ACF type %q is not yet supported natively.", item.Type), false
	}
}

func convertACFChoices(choices map[string]string) []models.FieldOption {
	keys := make([]string, 0, len(choices))
	for k := range choices {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	used := map[string]bool{}
	opts := make([]models.FieldOption, 0, len(keys))
	for _, k := range keys {
		clean := uniqueOptionKey(sanitizeOptionKey(k), used)
		used[clean] = true
		label := strings.TrimSpace(choices[k])
		if label == "" {
			label = clean
		}
		opts = append(opts, models.FieldOption{Key: clean, Label: label})
	}
	return opts
}

func parseACFConditions(raw json.RawMessage, siblings map[string]models.Field) ([]models.FieldCondition, bool) {
	switch string(raw) {
	case "", "null", "false", "0", `"0"`:
		return nil, true
	}
	var groups [][]struct {
		Field    string          `json:"field"`
		Operator string          `json:"operator"`
		Value    json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &groups); err != nil || len(groups) > 1 {
		return nil, false
	}
	if len(groups) == 0 {
		return nil, true
	}
	conditions := make([]models.FieldCondition, 0, len(groups[0]))
	for _, rule := range groups[0] {
		sibling, ok := siblings[rule.Field]
		if !ok {
			return nil, false
		}
		condition := models.FieldCondition{FieldKey: sibling.Key}
		switch rule.Operator {
		case "==", "!=":
			condition.Operator = "equals"
			if rule.Operator == "!=" {
				condition.Operator = "not_equals"
			}
			var value string
			if err := json.Unmarshal(rule.Value, &value); err != nil {
				var number json.Number
				if json.Unmarshal(rule.Value, &number) != nil {
					return nil, false
				}
				value = number.String()
			}
			if sibling.Kind == "boolean" {
				switch value {
				case "1", "true":
					value = "true"
				case "0", "false":
					value = "false"
				default:
					return nil, false
				}
			}
			condition.Value = value
		case "==empty":
			condition.Operator = "empty"
		case "!=empty":
			condition.Operator = "present"
		default:
			return nil, false
		}
		conditions = append(conditions, condition)
	}
	return conditions, len(conditions) > 0
}

func firstACFPostType(v any) string {
	switch val := v.(type) {
	case []any:
		for _, item := range val {
			if s := sanitizeKey(asString(item), ""); s != "" {
				return s
			}
		}
	case string:
		if s := sanitizeKey(val, ""); s != "" {
			return s
		}
	}
	return "posts"
}

func sanitizeKey(raw, fallback string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	s := strings.Trim(b.String(), "_")
	for len(s) > 0 && (s[0] < 'a' || s[0] > 'z') {
		s = s[1:]
	}
	if s == "" {
		return fallback
	}
	return trimKey(s, 64)
}

func sanitizeOptionKey(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "_-")
	if s == "" {
		return "option"
	}
	return trimKey(s, 64)
}

func trimKey(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return strings.TrimRight(s[:max], "_-")
}

func uniqueKey(base string, used map[string]bool) string {
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s_%d", trimKey(base, 58), i)
		if !used[candidate] {
			return candidate
		}
	}
}

func uniqueOptionKey(base string, used map[string]bool) string {
	return uniqueKey(base, used)
}

func truncateBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func asString(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(val)
	default:
		return ""
	}
}

func asTruthy(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case float64:
		return val != 0
	case string:
		return val == "1" || strings.EqualFold(val, "true")
	default:
		return false
	}
}

func asInt64(v any) (int64, bool) {
	s := asString(v)
	if s == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

func asInt(v any) (int, bool) {
	n, ok := asInt64(v)
	return int(n), ok
}
