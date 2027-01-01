package posttypes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
)

type typeRow struct {
	ID          string `db:"id"`
	Key         string `db:"type_key"`
	Kind        string `db:"kind"`
	Status      string `db:"status"`
	CandidateID string `db:"candidate_id"`
	ActiveID    string `db:"active_id"`
	Generation  int    `db:"generation"`
}

type revisionRow struct {
	BaseID     string `db:"base_id"`
	Definition string `db:"definition"`
}

var (
	acfKeyPattern    = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	keyPattern       = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	optionKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	currencyPattern  = regexp.MustCompile(`^[A-Z]{3}$`)
	hexColorPattern  = regexp.MustCompile(`^#(?:[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	unitPattern      = regexp.MustCompile(`^[a-zA-Z0-9/%°²³_-]{1,16}$`)
	localePattern    = regexp.MustCompile(`^[a-z]{2}(?:-[A-Za-z0-9]{2,8})?$`)
)

func invalid(message string) error { return fmt.Errorf("%w: %s", models.ErrInvalid, message) }

func loadType(ctx context.Context, id string) (typeRow, error) {
	row, err := db.Table("post_types").WhereEq("id", id).First[typeRow](ctx)
	if db.IsNotFound(err) {
		return row, models.ErrNotFound
	}
	return row, err
}

func loadRevision(ctx context.Context, typeID, id string) (models.PostType, string, error) {
	var result models.PostType
	row, err := db.Table("type_revisions").WhereEq("type_id", typeID).WhereEq("id", id).First[revisionRow](ctx)
	if db.IsNotFound(err) {
		return result, "", models.ErrNotFound
	}
	if err != nil {
		return result, "", err
	}
	if err := json.Unmarshal([]byte(row.Definition), &result); err != nil {
		return result, "", err
	}
	return result, row.BaseID, nil
}

type NavigationItem struct {
	ID     string `json:"id"`
	Plural string `json:"plural"`
}

func Navigation(ctx context.Context) ([]NavigationItem, error) {
	return NavigationForScope(ctx, models.FullAccess(""))
}

func NavigationForScope(ctx context.Context, scope models.AccessScope) ([]NavigationItem, error) {
	if !scope.CanManageContent {
		return []NavigationItem{}, nil
	}
	rows, err := db.Table("post_types").Join("type_revisions", "type_revisions.id", "=", "post_types.active_id").
		WhereColumn("type_revisions.type_id", "=", "post_types.id").WhereEq("post_types.status", "active").
		Select("type_revisions.definition").OrderBy("post_types.type_key").Limit(50).Get[revisionRow](ctx)
	if err != nil {
		return nil, err
	}
	links := make([]NavigationItem, 0, len(rows))
	for _, row := range rows {
		var parsed struct {
			ID     string `json:"id"`
			Key    string `json:"key"`
			Plural string `json:"plural"`
		}
		if err := json.Unmarshal([]byte(row.Definition), &parsed); err != nil {
			return nil, err
		}
		if !scope.CanAccessType(parsed.Key) {
			continue
		}
		links = append(links, NavigationItem{ID: parsed.ID, Plural: parsed.Plural})
		if len(links) >= 12 {
			break
		}
	}
	return links, nil
}

func List(ctx context.Context) ([]models.PostType, error) {
	return listRevisions(ctx, false)
}

func ListActive(ctx context.Context) ([]models.PostType, error) {
	return listRevisions(ctx, true)
}

func listRevisions(ctx context.Context, active bool) ([]models.PostType, error) {
	rows, err := db.Table("post_types").OrderBy("type_key").Get[typeRow](ctx)
	if err != nil {
		return nil, err
	}
	result := make([]models.PostType, 0, len(rows))
	for _, row := range rows {
		if active && row.ActiveID == "" {
			continue
		}
		value, err := fromRow(ctx, row, active)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, nil
}

func Get(ctx context.Context, id string, active bool) (models.PostType, error) {
	row, err := loadType(ctx, id)
	if err != nil {
		return models.PostType{}, err
	}
	return fromRow(ctx, row, active)
}

func fromRow(ctx context.Context, row typeRow, active bool) (models.PostType, error) {
	revision := row.CandidateID
	if active {
		revision = row.ActiveID
	}
	if revision == "" {
		return models.PostType{}, models.ErrNotFound
	}
	value, _, err := loadRevision(ctx, row.ID, revision)
	if err != nil {
		return value, err
	}
	value.ID, value.CandidateID, value.ActiveID = row.ID, row.CandidateID, row.ActiveID
	if value.Fields == nil {
		value.Fields = []models.Field{}
	}
	return value, nil
}

func ValidateDefinition(label, plural, key, kind string, fields []models.Field) error {
	return validate(models.PostType{
		Label:  label,
		Plural: plural,
		Key:    key,
		Kind:   kind,
		Fields: fields,
	})
}

func validate(value models.PostType) error {
	if strings.TrimSpace(value.Label) == "" || strings.TrimSpace(value.Plural) == "" || len(value.Label) > 255 || len(value.Plural) > 255 {
		return invalid("Labels are required and must be at most 255 bytes.")
	}
	if !keyPattern.MatchString(value.Key) {
		return invalid("Type key must use lowercase letters, numbers, or underscores.")
	}
	if value.Kind != "collection" && value.Kind != "singleton" {
		return invalid("Unsupported type kind.")
	}
	if len(value.Locales) > 20 {
		return invalid("Too many locales.")
	}
	if len(value.Locales) > 0 {
		seenLocales := map[string]bool{}
		for _, loc := range value.Locales {
			if !localePattern.MatchString(loc) || seenLocales[loc] {
				return invalid("Locales must be unique valid language codes (for example, en, fr).")
			}
			seenLocales[loc] = true
		}
		if !seenLocales[value.DefaultLocale] {
			return invalid("Default locale must be one of the enabled locales.")
		}
	} else if value.DefaultLocale != "" {
		return invalid("Default locale requires enabled locales.")
	}
	if len(value.Fields) > 100 {
		return invalid("Too many fields.")
	}
	var sources map[string]bool
	if value.ACFGroupKey != "" {
		if !acfKeyPattern.MatchString(value.ACFGroupKey) {
			return invalid("Invalid ACF group key.")
		}
		sources = make(map[string]bool)
	}
	return validateFieldList(value.Fields, make(map[string]bool), sources, 0, len(value.Locales) > 0)
}

func validateFieldList(list []models.Field, ids, sources map[string]bool, depth int, hasLocales bool) error {
	if depth > 4 {
		return invalid("Field nesting cannot exceed 4 levels.")
	}
	if len(list) > 100 {
		return invalid("Too many fields.")
	}
	keys := map[string]bool{}
	fieldsByKey := make(map[string]models.Field, len(list))
	for _, field := range list {
		if field.ID == "" || ids[field.ID] || !keyPattern.MatchString(field.Key) || keys[field.Key] {
			return invalid("Field IDs and keys must be unique and valid.")
		}
		if strings.TrimSpace(field.Label) == "" || len(field.Label) > 255 {
			return invalid("Field label is required and must be at most 255 bytes.")
		}
		if len(field.Help) > 500 {
			return invalid("Field help text must be at most 500 bytes.")
		}
		if len(field.Tab) > 64 {
			return invalid("Tab label must be at most 64 bytes.")
		}
		if depth > 0 && field.Tab != "" {
			return invalid("Tabs are only supported on top-level fields.")
		}
		if field.Localized && (!hasLocales || depth > 0) {
			return invalid("Field localization requires enabled post-type locales on top-level fields.")
		}
		switch field.Kind {
		case "text", "textarea", "markdown", "password", "slug", "email", "url", "boolean", "integer", "bigint", "decimal", "float", "money",
			"date", "time", "datetime", "select", "multiselect", "radio", "checkbox_group", "json",
			"color", "map", "measurement", "computed", "relation", "media", "richtext", "group", "repeater", "flexible":
		default:
			return invalid("Unsupported field kind.")
		}
		if field.CustomField != nil && depth != 0 {
			return invalid("Use custom fields only at the top level.")
		}
		if field.Kind == "password" && (depth != 0 || field.Localized) {
			return invalid("Use password fields only at the top level. Do not translate them.")
		}
		if field.BooleanDefault != nil && (field.Kind != "boolean" || depth != 0) {
			return invalid("Only top-level boolean fields can have a boolean default.")
		}
		if field.Kind == "computed" && field.Required {
			return invalid("Computed fields cannot be required.")
		}
		if field.Unique {
			if depth > 0 {
				return invalid("Unique values are only supported on top-level fields.")
			}
			switch field.Kind {
			case "text", "slug", "email", "url", "integer", "decimal":
			default:
				return invalid("Unique values are not supported for this field type.")
			}
		}
		if field.Kind == "slug" && depth > 0 {
			return invalid("Slug fields are only supported on top-level fields.")
		}
		if err := validateConstraints(field); err != nil {
			return err
		}
		if field.Constraints != nil && field.Constraints.InverseKey != "" && (depth > 0 || field.Localized) {
			return invalid("Bidirectional relations cannot be nested or localized.")
		}
		if field.Kind == "group" || field.Kind == "repeater" {
			if len(field.Fields) == 0 {
				return invalid("Group and repeater fields must define at least one child field.")
			}
			if len(field.Layouts) > 0 {
				return invalid("Layouts are only supported on flexible content fields.")
			}
		} else if field.Kind == "flexible" {
			if len(field.Layouts) == 0 || len(field.Layouts) > 30 {
				return invalid("Flexible content fields must define between 1 and 30 layouts.")
			}
			if len(field.Fields) > 0 {
				return invalid("Flexible content fields define fields inside layouts.")
			}
		} else if len(field.Fields) > 0 || len(field.Layouts) > 0 {
			return invalid("Nested fields are only supported on group, repeater, and flexible content fields.")
		}
		if field.ACFFieldKey != "" {
			if sources == nil {
				return invalid("An ACF field must belong to an ACF group.")
			}
			if !acfKeyPattern.MatchString(field.ACFFieldKey) || sources[field.ACFFieldKey] {
				return invalid("Each ACF field key must be valid and unique.")
			}
			sources[field.ACFFieldKey] = true
		}
		ids[field.ID], keys[field.Key] = true, true
		fieldsByKey[field.Key] = field
	}
	for _, field := range list {
		if field.Constraints != nil {
			if field.Constraints.SourceKey != "" {
				if field.Kind != "slug" {
					return invalid("Source field is only supported for slug fields.")
				}
				source, ok := fieldsByKey[field.Constraints.SourceKey]
				if !ok || source.Kind != "text" || source.Key == field.Key {
					return invalid("Slug source field must reference another short text field.")
				}
			}
			if field.Constraints.NotBeforeField != "" {
				if field.Kind != "date" && field.Kind != "datetime" {
					return invalid("Not-before constraint is only supported on date and datetime fields.")
				}
				target, ok := fieldsByKey[field.Constraints.NotBeforeField]
				if !ok || target.Kind != field.Kind || target.Key == field.Key {
					return invalid("Not-before field must reference another field of the same date type.")
				}
			}
		}
		if err := validateConditions(field, fieldsByKey); err != nil {
			return err
		}
		if field.Kind == "computed" {
			if err := validateComputedFormula(field, fieldsByKey); err != nil {
				return err
			}
		}
		if field.Kind == "group" || field.Kind == "repeater" {
			if err := validateFieldList(field.Fields, ids, sources, depth+1, hasLocales); err != nil {
				return err
			}
		}
		if field.Kind == "flexible" {
			layoutKeys := map[string]bool{}
			for _, layout := range field.Layouts {
				if layout.ID == "" || ids[layout.ID] || !keyPattern.MatchString(layout.Key) || layoutKeys[layout.Key] {
					return invalid("Layout IDs and keys must be unique and valid.")
				}
				if strings.TrimSpace(layout.Label) == "" || len(layout.Label) > 255 {
					return invalid("Layout label is required and must be at most 255 bytes.")
				}
				if len(layout.Fields) == 0 {
					return invalid("Each flexible layout must define at least one field.")
				}
				ids[layout.ID], layoutKeys[layout.Key] = true, true
				if err := validateFieldList(layout.Fields, ids, sources, depth+1, hasLocales); err != nil {
					return err
				}
			}
		}
	}
	if err := detectConditionCycles(list); err != nil {
		return err
	}
	return detectComputedCycles(list)
}

func parseFormula(raw string) (string, []string, error) {
	trimmed := strings.TrimSpace(raw)
	open := strings.IndexByte(trimmed, '(')
	if open <= 0 || !strings.HasSuffix(trimmed, ")") {
		return "", nil, invalid("Formula must use format operator(field1, field2).")
	}
	op := strings.TrimSpace(trimmed[:open])
	switch op {
	case "concat", "add", "sub", "mul", "lower", "upper", "slug":
	default:
		return "", nil, invalid("Unsupported formula operator.")
	}
	inner := strings.TrimSpace(trimmed[open+1 : len(trimmed)-1])
	if inner == "" {
		return "", nil, invalid("Formula must reference at least one field.")
	}
	parts := strings.Split(inner, ",")
	args := make([]string, 0, len(parts))
	for _, p := range parts {
		arg := strings.TrimSpace(p)
		if !keyPattern.MatchString(arg) {
			return "", nil, invalid("Formula arguments must be valid sibling field keys.")
		}
		args = append(args, arg)
	}
	if (op == "lower" || op == "upper" || op == "slug") && len(args) != 1 {
		return "", nil, invalid("This formula operator requires exactly one field.")
	}
	if op == "sub" && len(args) != 2 {
		return "", nil, invalid("Subtraction formula requires exactly two fields.")
	}
	if (op == "add" || op == "mul" || op == "concat") && len(args) < 2 {
		return "", nil, invalid("This formula operator requires at least two fields.")
	}
	return op, args, nil
}

func validateComputedFormula(field models.Field, siblings map[string]models.Field) error {
	if field.Constraints == nil || strings.TrimSpace(field.Constraints.Formula) == "" {
		return invalid("Computed fields must define a formula.")
	}
	if len(field.Constraints.Formula) > 256 {
		return invalid("Formula is too long.")
	}
	_, args, err := parseFormula(field.Constraints.Formula)
	if err != nil {
		return err
	}
	for _, arg := range args {
		target, ok := siblings[arg]
		if !ok || target.Key == field.Key {
			return invalid("Formula must reference another sibling field.")
		}
		if target.Kind == "group" || target.Kind == "repeater" || target.Kind == "flexible" || target.Kind == "json" {
			return invalid("Formula cannot reference container or JSON fields.")
		}
	}
	return nil
}

func detectComputedCycles(list []models.Field) error {
	deps := make(map[string][]string)
	for _, field := range list {
		if field.Kind != "computed" || field.Constraints == nil {
			continue
		}
		_, args, err := parseFormula(field.Constraints.Formula)
		if err != nil {
			return err
		}
		deps[field.Key] = args
	}
	state := make(map[string]int, len(list))
	var visit func(string) bool
	visit = func(key string) bool {
		if state[key] == 1 {
			return true
		}
		if state[key] == 2 {
			return false
		}
		state[key] = 1
		for _, dep := range deps[key] {
			if visit(dep) {
				return true
			}
		}
		state[key] = 2
		return false
	}
	for _, field := range list {
		if visit(field.Key) {
			return invalid("Computed field formulas cannot form a cycle.")
		}
	}
	return nil
}

func validateConditions(field models.Field, siblings map[string]models.Field) error {
	if len(field.Conditions) > 10 {
		return invalid("Too many visibility conditions.")
	}
	for _, cond := range field.Conditions {
		target, ok := siblings[cond.FieldKey]
		if !ok || target.Key == field.Key {
			return invalid("Condition must reference another sibling field.")
		}
		if target.Kind == "group" || target.Kind == "repeater" || target.Kind == "flexible" || target.Kind == "json" {
			return invalid("Conditions cannot reference container or JSON fields.")
		}
		switch cond.Operator {
		case "equals", "not_equals", "empty", "present", "selected":
		default:
			return invalid("Unsupported condition operator.")
		}
		if len(cond.Value) > 255 {
			return invalid("Condition value is too long.")
		}
	}
	return nil
}

func detectConditionCycles(list []models.Field) error {
	deps := make(map[string][]string, len(list))
	for _, field := range list {
		for _, cond := range field.Conditions {
			deps[field.Key] = append(deps[field.Key], cond.FieldKey)
		}
	}
	state := make(map[string]int, len(list))
	var visit func(string) bool
	visit = func(key string) bool {
		if state[key] == 1 {
			return true
		}
		if state[key] == 2 {
			return false
		}
		state[key] = 1
		for _, dep := range deps[key] {
			if visit(dep) {
				return true
			}
		}
		state[key] = 2
		return false
	}
	for _, field := range list {
		if visit(field.Key) {
			return invalid("Conditional visibility rules cannot form a cycle.")
		}
	}
	return nil
}

func isChoiceKind(kind string) bool {
	return kind == "select" || kind == "multiselect" || kind == "radio" || kind == "checkbox_group"
}

func isMultiChoiceKind(kind string) bool {
	return kind == "multiselect" || kind == "checkbox_group"
}

func validateConstraints(field models.Field) error {
	c := field.Constraints
	if isChoiceKind(field.Kind) {
		if c == nil || len(c.Options) == 0 {
			return invalid("Choice fields must define at least one option.")
		}
	}
	if field.Kind == "relation" {
		if c == nil || !keyPattern.MatchString(c.TargetTypeKey) {
			return invalid("Relation fields must specify a valid target post type key.")
		}
	}
	if c == nil {
		return nil
	}
	if field.Kind == "password" && ((c.MinLength != nil && *c.MinLength > 72) || (c.MaxLength != nil && *c.MaxLength > 72)) {
		return invalid("Password limits cannot exceed 72 bytes.")
	}
	if c.MinLength != nil || c.MaxLength != nil || c.Pattern != "" {
		if field.Kind != "text" && field.Kind != "textarea" && field.Kind != "markdown" && field.Kind != "password" && field.Kind != "email" && field.Kind != "slug" {
			return invalid("Use text constraints only on text, textarea, Markdown, password, email or slug fields.")
		}
		if c.MinLength != nil && (*c.MinLength < 0 || *c.MinLength > 65536) {
			return invalid("Minimum length must be between 0 and 65,536.")
		}
		if c.MaxLength != nil && (*c.MaxLength < 1 || *c.MaxLength > 65536) {
			return invalid("Maximum length must be between 1 and 65,536.")
		}
		if c.MinLength != nil && c.MaxLength != nil && *c.MinLength > *c.MaxLength {
			return invalid("Minimum length cannot exceed maximum length.")
		}
		if c.Pattern != "" {
			if len(c.Pattern) > 256 {
				return invalid("Pattern must be at most 256 bytes.")
			}
			if _, err := regexp.Compile(c.Pattern); err != nil {
				return invalid("Field pattern is not a valid regular expression.")
			}
		}
	}
	if c.Min != nil || c.Max != nil || c.Step != nil {
		if field.Kind != "integer" {
			return invalid("Integer bounds are only valid on whole number fields.")
		}
		if c.Min != nil && c.Max != nil && *c.Min > *c.Max {
			return invalid("Minimum value cannot exceed maximum value.")
		}
		if c.Step != nil && *c.Step <= 0 {
			return invalid("Step must be greater than zero.")
		}
	}
	if c.MinDecimal != "" || c.MaxDecimal != "" || c.Scale != nil {
		if field.Kind == "bigint" {
			if c.Scale != nil || (c.MinDecimal != "" && !models.ValidBigInteger(c.MinDecimal)) || (c.MaxDecimal != "" && !models.ValidBigInteger(c.MaxDecimal)) {
				return invalid("Use whole number bounds with up to 63 digits and no decimal places.")
			}
		} else if field.Kind == "float" {
			if c.Scale != nil {
				return invalid("Use decimal fields to set a scale.")
			}
			for _, bound := range []string{c.MinDecimal, c.MaxDecimal} {
				if bound == "" {
					continue
				}
				var value float64
				if err := json.Unmarshal([]byte(bound), &value); err != nil {
					return invalid("Enter a finite number for each float bound.")
				}
			}
		} else if field.Kind != "decimal" && field.Kind != "money" && field.Kind != "measurement" {
			return invalid("Decimal bounds are only valid on decimal, money, or measurement fields.")
		}
		var minVal, maxVal numeric.Decimal
		var hasMin, hasMax bool
		if c.MinDecimal != "" {
			parsed, err := numeric.Parse(c.MinDecimal)
			if err != nil {
				return invalid("Minimum decimal value is invalid.")
			}
			minVal, hasMin = parsed, true
		}
		if c.MaxDecimal != "" {
			parsed, err := numeric.Parse(c.MaxDecimal)
			if err != nil {
				return invalid("Maximum decimal value is invalid.")
			}
			maxVal, hasMax = parsed, true
		}
		if hasMin && hasMax && minVal.Cmp(maxVal) > 0 {
			return invalid("Minimum decimal value cannot exceed maximum decimal value.")
		}
		if c.Scale != nil {
			maxScale := 18
			if field.Kind == "money" {
				maxScale = 6
			}
			if *c.Scale < 0 || *c.Scale > maxScale {
				return invalid(fmt.Sprintf("Decimal scale must be between 0 and %d.", maxScale))
			}
		}
	}
	if len(c.Currencies) > 0 {
		if field.Kind != "money" {
			return invalid("Currencies are only valid on money fields.")
		}
		if len(c.Currencies) > 50 {
			return invalid("Too many allowed currencies.")
		}
		seen := map[string]bool{}
		for _, code := range c.Currencies {
			if !currencyPattern.MatchString(code) || seen[code] {
				return invalid("Currencies must be unique 3-letter uppercase ISO codes.")
			}
			seen[code] = true
		}
	}
	if len(c.AllowedSchemes) > 0 {
		if field.Kind != "url" {
			return invalid("Allowed schemes are only valid on URL fields.")
		}
		seen := map[string]bool{}
		for _, scheme := range c.AllowedSchemes {
			switch scheme {
			case "http", "https", "mailto", "tel":
			default:
				return invalid("Unsupported URL scheme.")
			}
			if seen[scheme] {
				return invalid("Duplicate allowed URL scheme.")
			}
			seen[scheme] = true
		}
	}
	if len(c.Options) > 0 {
		if !isChoiceKind(field.Kind) {
			return invalid("Options are only valid on choice fields.")
		}
		if len(c.Options) > 100 {
			return invalid("Too many options.")
		}
		seen := map[string]bool{}
		for _, opt := range c.Options {
			if !optionKeyPattern.MatchString(opt.Key) || seen[opt.Key] {
				return invalid("Option keys must be unique lowercase identifiers.")
			}
			if strings.TrimSpace(opt.Label) == "" || len(opt.Label) > 255 {
				return invalid("Option labels are required and must be at most 255 bytes.")
			}
			seen[opt.Key] = true
		}
	}
	if c.MinItems != nil || c.MaxItems != nil {
		if !isMultiChoiceKind(field.Kind) && field.Kind != "repeater" && field.Kind != "flexible" && !((field.Kind == "relation" || field.Kind == "media") && c.Cardinality == "many") {
			return invalid("Item count bounds are only valid on multi-choice, many-relation, media gallery, repeater, or flexible fields.")
		}
		if c.MinItems != nil && *c.MinItems < 0 {
			return invalid("Minimum selections cannot be negative.")
		}
		if c.MaxItems != nil && *c.MaxItems < 1 {
			return invalid("Maximum selections must be at least 1.")
		}
		if c.MinItems != nil && c.MaxItems != nil && *c.MinItems > *c.MaxItems {
			return invalid("Minimum selections cannot exceed maximum selections.")
		}
	}
	if c.MinDate != "" || c.MaxDate != "" {
		if field.Kind != "date" && field.Kind != "datetime" {
			return invalid("Date bounds are only valid on date or datetime fields.")
		}
		var minD, maxD time.Time
		if c.MinDate != "" {
			parsed, err := time.Parse("2006-01-02", c.MinDate)
			if err != nil {
				return invalid("Minimum date must use YYYY-MM-DD format.")
			}
			minD = parsed
		}
		if c.MaxDate != "" {
			parsed, err := time.Parse("2006-01-02", c.MaxDate)
			if err != nil {
				return invalid("Maximum date must use YYYY-MM-DD format.")
			}
			maxD = parsed
		}
		if !minD.IsZero() && !maxD.IsZero() && minD.After(maxD) {
			return invalid("Minimum date cannot be after maximum date.")
		}
	}
	if c.JSONRoot != "" || c.MaxDepth != nil {
		if field.Kind != "json" {
			return invalid("JSON constraints are only valid on JSON fields.")
		}
		switch c.JSONRoot {
		case "", "any", "object", "array":
		default:
			return invalid("Unsupported JSON root type.")
		}
		if c.MaxDepth != nil && (*c.MaxDepth < 1 || *c.MaxDepth > 32) {
			return invalid("JSON max depth must be between 1 and 32.")
		}
	}
	if c.InverseKey != "" || c.InverseCardinality != "" {
		if field.Kind != "relation" || !keyPattern.MatchString(c.InverseKey) || (c.InverseCardinality != "one" && c.InverseCardinality != "many") {
			return invalid("Bidirectional relations require a valid inverse key and cardinality.")
		}
	}
	if c.TargetTypeKey != "" || c.Cardinality != "" || len(c.MediaKinds) > 0 {
		if field.Kind != "relation" && field.Kind != "media" {
			return invalid("Relation or media settings are only valid on relation or media fields.")
		}
		if field.Kind == "relation" {
			if len(c.MediaKinds) > 0 {
				return invalid("Media kinds are only valid on media fields.")
			}
			if !keyPattern.MatchString(c.TargetTypeKey) {
				return invalid("Relation target type key is invalid.")
			}
		}
		if field.Kind == "media" {
			if c.TargetTypeKey != "" {
				return invalid("Target post type is only valid on relation fields.")
			}
			seenKinds := map[string]bool{}
			for _, mk := range c.MediaKinds {
				if (mk != "image" && mk != "file") || seenKinds[mk] {
					return invalid("Media kinds must be unique values of image or file.")
				}
				seenKinds[mk] = true
			}
		}
		switch c.Cardinality {
		case "", "one", "many":
		default:
			return invalid("Cardinality must be one or many.")
		}
	}
	if c.EditorPreset != "" {
		if field.Kind != "richtext" {
			return invalid("Editor preset is only valid on rich text fields.")
		}
		switch c.EditorPreset {
		case "compact", "article", "page":
		default:
			return invalid("Editor preset must be compact, article, or page.")
		}
	}
	if c.AllowAlpha || len(c.Palette) > 0 {
		if field.Kind != "color" {
			return invalid("Color settings are only valid on color fields.")
		}
		if len(c.Palette) > 50 {
			return invalid("Too many palette colors.")
		}
		seen := map[string]bool{}
		for _, color := range c.Palette {
			if !hexColorPattern.MatchString(color) {
				return invalid("Palette colors must use #RRGGBB or #RRGGBBAA hex format.")
			}
			if len(color) == 9 && !c.AllowAlpha {
				return invalid("Enable alpha channel before adding 8-digit hex palette colors.")
			}
			norm := strings.ToLower(color)
			if seen[norm] {
				return invalid("Duplicate palette color.")
			}
			seen[norm] = true
		}
	}
	if len(c.Units) > 0 {
		if field.Kind != "measurement" {
			return invalid("Allowed units are only valid on measurement fields.")
		}
		if len(c.Units) > 30 {
			return invalid("Too many allowed units.")
		}
		seen := map[string]bool{}
		for _, unit := range c.Units {
			if !unitPattern.MatchString(unit) || seen[unit] {
				return invalid("Units must be unique short unit labels.")
			}
			seen[unit] = true
		}
	}
	if c.Formula != "" && field.Kind != "computed" {
		return invalid("Formulas are only valid on computed fields.")
	}
	return nil
}

func compatible(base, next models.PostType) error {
	if base.Key != next.Key || base.Kind != next.Kind {
		return invalid("Type key and kind cannot change.")
	}
	if len(base.Locales) > 0 {
		if base.DefaultLocale != next.DefaultLocale {
			return invalid("Default locale cannot change after activation.")
		}
		for _, loc := range base.Locales {
			if !slices.Contains(next.Locales, loc) {
				return invalid("Enabled locales cannot be removed after activation.")
			}
		}
	} else if len(next.Locales) > 0 {
		return invalid("Localization cannot be enabled on an already-active non-localized post type.")
	}
	return compatibleFields(base.Fields, next.Fields)
}

func compatibleFields(baseFields, nextFields []models.Field) error {
	fields := make(map[string]models.Field, len(nextFields))
	for _, field := range nextFields {
		fields[field.ID] = field
	}
	old := make(map[string]bool, len(baseFields))
	for _, field := range baseFields {
		old[field.ID] = true
		updated, ok := fields[field.ID]
		if !field.CustomField.Equal(updated.CustomField) {
			return invalid("An active custom field binding cannot change.")
		}
		if !ok || updated.Key != field.Key || updated.Kind != field.Kind || (!field.Required && updated.Required) || (!field.IsUnique() && updated.IsUnique()) || field.Localized != updated.Localized {
			return invalid("Existing fields cannot be removed, renamed, changed, or made required, unique, or change localization.")
		}
		if isChoiceKind(field.Kind) && field.Constraints != nil {
			nextOpts := map[string]bool{}
			if updated.Constraints != nil {
				for _, opt := range updated.Constraints.Options {
					nextOpts[opt.Key] = true
				}
			}
			for _, opt := range field.Constraints.Options {
				if !nextOpts[opt.Key] {
					return invalid("Existing choice option keys cannot be removed after activation.")
				}
			}
		}
		if field.Kind == "relation" && field.Constraints != nil {
			nextTarget, nextCard := "", "one"
			if updated.Constraints != nil {
				nextTarget = updated.Constraints.TargetTypeKey
				if updated.Constraints.Cardinality != "" {
					nextCard = updated.Constraints.Cardinality
				}
			}
			baseCard := field.Constraints.Cardinality
			if baseCard == "" {
				baseCard = "one"
			}
			if nextTarget != field.Constraints.TargetTypeKey || nextCard != baseCard || updated.Constraints == nil || updated.Constraints.InverseKey != field.Constraints.InverseKey || updated.Constraints.InverseCardinality != field.Constraints.InverseCardinality {
				return invalid("Relation target, cardinality, and inverse settings cannot change after activation.")
			}
		}
		if field.Kind == "group" || field.Kind == "repeater" {
			if err := compatibleFields(field.Fields, updated.Fields); err != nil {
				return err
			}
		}
		if field.Kind == "flexible" {
			nextLayouts := make(map[string]models.FieldLayout, len(updated.Layouts))
			for _, layout := range updated.Layouts {
				nextLayouts[layout.ID] = layout
			}
			for _, layout := range field.Layouts {
				updatedLayout, ok := nextLayouts[layout.ID]
				if !ok || updatedLayout.Key != layout.Key {
					return invalid("Existing flexible layouts cannot be removed or renamed after activation.")
				}
				if err := compatibleFields(layout.Fields, updatedLayout.Fields); err != nil {
					return err
				}
			}
		}
	}
	for _, field := range nextFields {
		if !old[field.ID] && field.Required {
			return invalid("New fields must be optional.")
		}
	}
	return nil
}

func collectKnownIDs(fields []models.Field, known map[string]string) {
	for _, field := range fields {
		known[field.ID] = field.ACFFieldKey
		collectKnownIDs(field.Fields, known)
		for _, layout := range field.Layouts {
			known[layout.ID] = ""
			collectKnownIDs(layout.Fields, known)
		}
	}
}

func assignFieldIDs(fields []models.Field, known map[string]string) error {
	for i := range fields {
		if fields[i].ID == "" {
			fieldID, err := gonanoid.New()
			if err != nil {
				return err
			}
			fields[i].ID = fieldID
		} else if source, ok := known[fields[i].ID]; !ok {
			return invalid("Unknown field ID.")
		} else {
			fields[i].ACFFieldKey = source
		}
		if err := assignFieldIDs(fields[i].Fields, known); err != nil {
			return err
		}
		for j := range fields[i].Layouts {
			if fields[i].Layouts[j].ID == "" {
				layoutID, err := gonanoid.New()
				if err != nil {
					return err
				}
				fields[i].Layouts[j].ID = layoutID
			} else if _, ok := known[fields[i].Layouts[j].ID]; !ok {
				return invalid("Unknown layout ID.")
			}
			if err := assignFieldIDs(fields[i].Layouts[j].Fields, known); err != nil {
				return err
			}
		}
	}
	return nil
}

func CustomFields(ctx context.Context) ([]plugins.ResolvedCustomField, error) {
	extensions, err := plugins.ActiveAdminExtensions(ctx, models.AccessScope{}, "en")
	if err != nil {
		return nil, err
	}
	return extensions.CustomFields, nil
}

func ValidateCustomFields(ctx context.Context, fields []models.Field) error {
	var registrations map[models.CustomFieldRef]string
	for _, field := range fields {
		if field.CustomField == nil {
			continue
		}
		if registrations == nil {
			list, err := CustomFields(ctx)
			if err != nil {
				return err
			}
			registrations = make(map[models.CustomFieldRef]string, len(list))
			for _, item := range list {
				registrations[models.CustomFieldRef{PluginID: item.PluginID, Key: item.Key}] = plugins.CustomFieldKind(item.ValueType)
			}
		}
		if kind := registrations[*field.CustomField]; kind == "" || kind != field.Kind {
			return invalid("Select an enabled custom field with a matching value type.")
		}
	}
	return nil
}

func checkActiveDefinition(ctx context.Context, activeID string, candidate models.PostType) error {
	if err := ValidateCustomFields(ctx, candidate.Fields); err != nil {
		return err
	}
	if activeID == "" {
		return nil
	}
	active, _, err := loadRevision(ctx, candidate.ID, activeID)
	if err != nil {
		return err
	}
	return compatible(active, candidate)
}

func Save(ctx context.Context, actor, id string, input models.PostType, starterKey string) (string, error) {
	creating := id == ""
	if creating && (input.CandidateID != "" || input.ActiveID != "") {
		return "", invalid("Unexpected revision.")
	}
	if creating {
		var err error
		id, err = gonanoid.New()
		if err != nil {
			return "", err
		}
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		rows, err := db.Table("post_types").OrderBy("id").LockForUpdate().Get[typeRow](ctx)
		if err != nil {
			return err
		}
		if creating && starterKey != "" {
			if err := createStarterCompanions(ctx, actor, starterKey, input, rows); err != nil {
				return err
			}
			rows, err = db.Table("post_types").OrderBy("id").LockForUpdate().Get[typeRow](ctx)
			if err != nil {
				return err
			}
		}
		var row typeRow
		known := map[string]string{}
		if !creating {
			var err error
			row, err = loadType(ctx, id)
			if err != nil {
				return err
			}
			if row.CandidateID != input.CandidateID || row.ActiveID != input.ActiveID {
				return invalid("The definition changed. Reload and try again.")
			}
			if row.Key != input.Key || row.Kind != input.Kind {
				return invalid("Type key and kind cannot change.")
			}
			previous, _, err := loadRevision(ctx, id, row.CandidateID)
			if err != nil {
				return err
			}
			input.ACFGroupKey = previous.ACFGroupKey
			collectKnownIDs(previous.Fields, known)
		}
		if err := assignFieldIDs(input.Fields, known); err != nil {
			return err
		}
		input.ID, input.CandidateID, input.ActiveID = id, "", ""
		if input.Fields == nil {
			input.Fields = []models.Field{}
		}
		if err := validate(input); err != nil {
			return err
		}
		if err := checkActiveDefinition(ctx, row.ActiveID, input); err != nil {
			return err
		}
		if err := checkDraftRelationGraph(ctx, input, rows); err != nil {
			return err
		}
		revisionID, err := gonanoid.New()
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(input)
		if err != nil {
			return err
		}
		digest := sha256.Sum256(encoded)
		now := date.Now(ctx).UTC()
		if creating {
			err = db.Table("post_types").Insert(ctx, db.Values{"id": id, "type_key": input.Key, "kind": input.Kind, "status": "draft", "candidate_id": "", "active_id": "", "generation": 0, "created_at": now, "updated_at": now})
			if db.IsUniqueViolation(err) {
				return invalid("Type key is already in use.")
			}
			if err != nil {
				return err
			}
			if input.ACFGroupKey != "" {
				err = db.Table("acf_group_bindings").Insert(ctx, db.Values{"group_key": input.ACFGroupKey, "type_id": id})
				if db.IsUniqueViolation(err) {
					return invalid("This ACF group already has a post type. Preview the group again.")
				}
				if err != nil {
					return err
				}
			}
		}
		if err := db.Table("type_revisions").Insert(ctx, db.Values{"id": revisionID, "type_id": id, "base_id": row.ActiveID, "definition": string(encoded), "fingerprint": hex.EncodeToString(digest[:]), "actor": actor, "created_at": now}); err != nil {
			return err
		}
		if row.CandidateID != "" && row.CandidateID != row.ActiveID {
			if _, err := db.Table("revision_projections").WhereEq("schema_id", row.CandidateID).Delete(ctx); err != nil {
				return err
			}
		}
		count, err := db.Table("post_types").WhereEq("id", id).WhereEq("candidate_id", row.CandidateID).WhereEq("active_id", row.ActiveID).WhereEq("generation", row.Generation).Update(ctx, db.Values{"candidate_id": revisionID, "generation": row.Generation + 1, "updated_at": now})
		if err != nil {
			return err
		}
		if count != 1 {
			return invalid("The definition changed. Reload and try again.")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func DraftRevisions(ctx context.Context) (map[string]string, error) {
	rows, err := db.Table("post_types").WhereEq("status", "draft").WhereEq("kind", "collection").WhereEq("active_id", "").Get[typeRow](ctx)
	if err != nil {
		return nil, err
	}
	revisions := make(map[string]string, len(rows))
	for _, row := range rows {
		if row.CandidateID != "" {
			revisions[row.Key] = row.CandidateID
		}
	}
	return revisions, nil
}

// DeliveryTypeName is shared by GraphQL and OpenAPI.
func DeliveryTypeName(key string) string {
	parts := strings.FieldsFunc(key, func(r rune) bool { return r == '_' || r == '-' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		r := []rune(p)
		r[0] = unicode.ToUpper(r[0])
		b.WriteString(string(r))
	}
	return b.String()
}

func checkDeliveryNames(key string, rows []typeRow) error {
	name := DeliveryTypeName(key)
	for _, other := range rows {
		if other.ActiveID == "" || other.Key == key {
			continue
		}
		existing := DeliveryTypeName(other.Key)
		// Mutation lookup ignores case. Connection types use an exact suffix.
		if strings.EqualFold(name, existing) || name == existing+"Connection" || existing == name+"Connection" {
			return invalid("The generated API name conflicts with post type " + other.Key + ". Use a different key.")
		}
	}
	return nil
}

func Activate(ctx context.Context, actor, id, candidateID, activeID string, linked map[string]string) error {
	if activeID != "" && candidateID != activeID {
		if err := prepareProjections(ctx, ProjectionBatch{TypeID: id, SchemaID: candidateID, Limit: projectionBatchSize}); err != nil {
			return err
		}
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		rows, err := db.Table("post_types").OrderBy("id").LockForUpdate().Get[typeRow](ctx)
		if err != nil {
			return err
		}
		row, err := loadType(ctx, id)
		if err != nil {
			return err
		}
		if candidateID == "" || row.CandidateID != candidateID || row.ActiveID != activeID {
			return invalid("The definition changed. Reload and try again.")
		}
		candidate, baseID, err := loadRevision(ctx, id, candidateID)
		if err != nil {
			return err
		}
		if baseID != activeID {
			return invalid("The active definition changed. Reload and try again.")
		}
		if err := validate(candidate); err != nil {
			return err
		}
		if candidate.ID != id || candidate.Key != row.Key || candidate.Kind != row.Kind {
			return invalid("Definition does not match its type.")
		}
		if err := checkActiveDefinition(ctx, activeID, candidate); err != nil {
			return err
		}
		if activeID != "" {
			activeDef, _, err := loadRevision(ctx, id, activeID)
			if err != nil {
				return err
			}
			if err := checkRichTextPresetNarrowing(ctx, id, activeDef, candidate); err != nil {
				return err
			}
		}
		targets := map[string]bool{}
		var collect func([]models.Field)
		collect = func(fields []models.Field) {
			for _, field := range fields {
				if field.Kind == "relation" && field.Constraints != nil {
					targets[field.Constraints.TargetTypeKey] = true
				}
				collect(field.Fields)
				for _, layout := range field.Layouts {
					collect(layout.Fields)
				}
			}
		}
		collect(candidate.Fields)
		selected := make([]typeRow, 0, len(linked))
		for key, revision := range linked {
			if key == candidate.Key || !targets[key] || revision == "" {
				return invalid("The linked revisions are invalid.")
			}
			found := false
			for i, target := range rows {
				if target.Key != key {
					continue
				}
				if target.Status != "draft" || target.Kind != "collection" || target.ActiveID != "" || target.CandidateID != revision {
					return invalid("A linked definition changed. Reload and try again.")
				}
				definition, base, err := loadRevision(ctx, target.ID, revision)
				if err != nil {
					return err
				}
				if base != "" || definition.ID != target.ID || definition.Key != target.Key || definition.Kind != target.Kind {
					return invalid("A linked definition does not match its type.")
				}
				if err := validate(definition); err != nil {
					return err
				}
				if err := ValidateCustomFields(ctx, definition.Fields); err != nil {
					return err
				}
				selected = append(selected, target)
				rows[i].ActiveID, rows[i].Status = revision, "active"
				found = true
				break
			}
			if !found {
				return invalid("A linked definition was not found.")
			}
		}
		if err := checkDeliveryNames(candidate.Key, rows); err != nil {
			return err
		}
		for _, target := range selected {
			if err := checkDeliveryNames(target.Key, rows); err != nil {
				return err
			}
			definition, _, err := loadRevision(ctx, target.ID, target.CandidateID)
			if err != nil {
				return err
			}
			if err := checkRelationGraph(ctx, definition, rows); err != nil {
				return err
			}
		}
		if err := checkRelationGraph(ctx, candidate, rows); err != nil {
			return err
		}
		for _, target := range selected {
			count, err := db.Table("post_types").WhereEq("id", target.ID).WhereEq("candidate_id", target.CandidateID).WhereEq("active_id", "").WhereEq("status", "draft").WhereEq("generation", target.Generation).Update(ctx, db.Values{"active_id": target.CandidateID, "status": "active", "generation": target.Generation + 1, "updated_at": date.Now(ctx).UTC()})
			if err != nil {
				return err
			}
			if count != 1 {
				return invalid("A linked definition changed. Reload and try again.")
			}
		}
		// The type lock keeps writers out between this final batch and the pointer change.
		if activeID != "" {
			candidate.ActiveID = candidateID
			n, err := projectMissing(ctx, candidate, projectionBatchSize+1)
			if err != nil {
				return err
			}
			if n > projectionBatchSize {
				return invalid("Entries changed during preparation. Retry activation.")
			}
			if _, err := db.Table("revision_projections").WhereEq("schema_id", activeID).Delete(ctx); err != nil {
				return err
			}
		}
		count, err := db.Table("post_types").WhereEq("id", id).WhereEq("candidate_id", candidateID).WhereEq("active_id", activeID).WhereEq("generation", row.Generation).Update(ctx, db.Values{"active_id": candidateID, "status": "active", "generation": row.Generation + 1, "updated_at": date.Now(ctx).UTC()})
		if err != nil {
			return err
		}
		if count != 1 {
			return invalid("The definition changed. Reload and try again.")
		}
		return nil
	})
}
