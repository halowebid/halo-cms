package entries

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/numeric"
)

var (
	slugPattern       = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)
	currencyPattern   = regexp.MustCompile(`^[A-Z]{3}$`)
	hex6Pattern       = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	hex8Pattern       = regexp.MustCompile(`^#[0-9a-fA-F]{8}$`)
	unitPattern       = regexp.MustCompile(`^[a-zA-Z0-9/%°²³_-]{1,16}$`)
	customSlugSegment = regexp.MustCompile(`^[\p{L}\p{M}\p{N}._~-]+$`)
	reservedSlugs     = map[string]bool{
		"account": true, "analytics": true, "api": true, "auth": true,
		"dashboard": true, "offline.html": true, "ready": true, "robots.txt": true,
		"setup": true, "signed-out": true, "sitemap.xml": true, "sw.js": true, "up": true,
	}
)

type moneyValue struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type dateTimeValue struct {
	Value    string `json:"value"`
	Timezone string `json:"timezone"`
}

type mapValue struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Zoom      *int     `json:"zoom,omitempty"`
}

type measurementValue struct {
	Value string `json:"value"`
	Unit  string `json:"unit"`
}

type repeaterRow struct {
	ID     string                     `json:"id"`
	Values map[string]json.RawMessage `json:"values"`
}

type flexibleBlock struct {
	ID     string                     `json:"id"`
	Layout string                     `json:"layout"`
	Values map[string]json.RawMessage `json:"values"`
}

func joinPath(parts ...string) string {
	filtered := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			filtered = append(filtered, p)
		}
	}
	return strings.Join(filtered, ".")
}

type fieldValidator struct{ draft bool }

func (validator fieldValidator) validateScope(fields []models.Field, values map[string]json.RawMessage, prefix string, fieldErrs models.FieldErrors, enforceRequired bool) error {
	return validator.validateScopeWithAccess("", models.FullAccess(""), fields, values, prefix, fieldErrs, enforceRequired)
}

func (validator fieldValidator) validateScopeWithAccess(typeKey string, scope models.AccessScope, fields []models.Field, values map[string]json.RawMessage, prefix string, fieldErrs models.FieldErrors, enforceRequired bool) error {
	return validator.validateScopeWithLocaleAccess(typeKey, "", scope, fields, values, prefix, fieldErrs, enforceRequired)
}

func (validator fieldValidator) validateScopeWithLocaleAccess(typeKey, locale string, scope models.AccessScope, fields []models.Field, values map[string]json.RawMessage, prefix string, fieldErrs models.FieldErrors, enforceRequired bool) error {
	byID := make(map[string]models.Field, len(fields))
	byKey := make(map[string]models.Field, len(fields))
	for _, field := range fields {
		byID[field.ID] = field
		byKey[field.Key] = field
	}
	for id, raw := range values {
		field, ok := byID[id]
		if !ok {
			return invalid("Invalid field value.")
		}
		if string(raw) == "null" {
			return invalid("Invalid field value.")
		}
		if prefix == "" && typeKey != "" && !scope.CanEditFieldInLocale(typeKey, field.Key, locale) {
			continue
		}
		path := joinPath(prefix, field.Key)
		childRequired := enforceRequired && isFieldVisible(field, byKey, values)
		switch field.Kind {
		case "computed":
			continue
		case "group":
			normalized, err := validator.validateGroupValue(field, raw, path, fieldErrs, childRequired)
			if err != nil {
				return err
			}
			if normalized != nil {
				values[id] = normalized
			}
		case "repeater":
			normalized, err := validator.validateRepeaterValue(field, raw, path, fieldErrs, childRequired)
			if err != nil {
				return err
			}
			if normalized != nil {
				values[id] = normalized
			}
		case "flexible":
			normalized, err := validator.validateFlexibleValue(field, raw, path, fieldErrs, childRequired)
			if err != nil {
				return err
			}
			if normalized != nil {
				values[id] = normalized
			}
		default:
			validated, msg := validator.validateFieldValue(field, raw)
			if msg != "" {
				fieldErrs.Add(path, msg)
				continue
			}
			if isEmptyFieldValue(field, validated) && !field.Required && field.Kind != "text" && field.Kind != "textarea" && field.Kind != "markdown" {
				delete(values, id)
				continue
			}
			values[id] = validated
		}
	}
	if enforceRequired {
		for _, field := range fields {
			if prefix == "" && typeKey != "" && !scope.CanEditFieldInLocale(typeKey, field.Key, locale) {
				continue
			}
			path := joinPath(prefix, field.Key)
			if !isFieldVisible(field, byKey, values) {
				continue
			}
			if field.Kind == "password" || !field.Required || len(fieldErrs[path]) > 0 {
				continue
			}
			raw, ok := values[field.ID]
			if !ok || isEmptyFieldValue(field, raw) {
				fieldErrs.Add(path, fmt.Sprintf("%s is required.", field.Label))
			}
		}
	}
	validateCrossFieldRulesWithPrefix(fields, values, prefix, fieldErrs)
	evaluateComputedFields(fields, values)
	return nil
}

func evaluateComputedFields(fields []models.Field, values map[string]json.RawMessage) {
	byKey := make(map[string]models.Field, len(fields))
	for _, f := range fields {
		byKey[f.Key] = f
	}
	for range len(fields) {
		changed := false
		for _, field := range fields {
			if field.Kind != "computed" || field.Constraints == nil || field.Constraints.Formula == "" {
				continue
			}
			computed, ok := computeFieldFormula(field.Constraints.Formula, byKey, values)
			if !ok {
				if _, exists := values[field.ID]; exists {
					delete(values, field.ID)
					changed = true
				}
				continue
			}
			encoded, err := json.Marshal(computed)
			if err == nil && string(values[field.ID]) != string(encoded) {
				values[field.ID] = encoded
				changed = true
			}
		}
		if !changed {
			break
		}
	}
}

func computeFieldFormula(formula string, byKey map[string]models.Field, values map[string]json.RawMessage) (string, bool) {
	trimmed := strings.TrimSpace(formula)
	open := strings.IndexByte(trimmed, '(')
	if open <= 0 || !strings.HasSuffix(trimmed, ")") {
		return "", false
	}
	op := strings.TrimSpace(trimmed[:open])
	parts := strings.Split(trimmed[open+1:len(trimmed)-1], ",")
	args := make([]string, 0, len(parts))
	for _, p := range parts {
		args = append(args, strings.TrimSpace(p))
	}
	readStr := func(key string) string {
		target, ok := byKey[key]
		if !ok {
			return ""
		}
		return scalarConditionString(target, values[target.ID])
	}
	readDec := func(key string) (numeric.Decimal, bool) {
		raw := readStr(key)
		if raw == "" {
			return numeric.Decimal{}, false
		}
		d, err := numeric.Parse(raw)
		return d, err == nil
	}
	switch op {
	case "concat":
		nonEmpty := make([]string, 0, len(args))
		for _, key := range args {
			if s := strings.TrimSpace(readStr(key)); s != "" {
				nonEmpty = append(nonEmpty, s)
			}
		}
		if len(nonEmpty) == 0 {
			return "", false
		}
		return strings.Join(nonEmpty, " "), true
	case "lower":
		if len(args) != 1 {
			return "", false
		}
		s := readStr(args[0])
		if s == "" {
			return "", false
		}
		return strings.ToLower(s), true
	case "upper":
		if len(args) != 1 {
			return "", false
		}
		s := readStr(args[0])
		if s == "" {
			return "", false
		}
		return strings.ToUpper(s), true
	case "slug":
		if len(args) != 1 {
			return "", false
		}
		s := strings.ToLower(strings.TrimSpace(readStr(args[0])))
		if s == "" {
			return "", false
		}
		var b strings.Builder
		prevDash := false
		for _, r := range s {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
				prevDash = false
			} else if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
		res := strings.Trim(b.String(), "-")
		return res, res != ""
	case "add", "sub", "mul":
		if len(args) < 2 {
			return "", false
		}
		acc, ok := readDec(args[0])
		if !ok {
			return "", false
		}
		for _, key := range args[1:] {
			next, ok := readDec(key)
			if !ok {
				return "", false
			}
			switch op {
			case "add":
				acc = acc.Add(next)
			case "sub":
				acc = acc.Sub(next)
			case "mul":
				acc = acc.Mul(next)
			}
		}
		return acc.String(), true
	default:
		return "", false
	}
}

func (validator fieldValidator) validateGroupValue(field models.Field, raw json.RawMessage, path string, fieldErrs models.FieldErrors, enforceRequired bool) (json.RawMessage, error) {
	var nested map[string]json.RawMessage
	if json.Unmarshal(raw, &nested) != nil || nested == nil {
		fieldErrs.Add(path, "Enter valid group fields.")
		return nil, nil
	}
	if err := validator.validateScope(field.Fields, nested, path, fieldErrs, enforceRequired); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(nested)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func (validator fieldValidator) validateRepeaterValue(field models.Field, raw json.RawMessage, path string, fieldErrs models.FieldErrors, enforceRequired bool) (json.RawMessage, error) {
	var rows []repeaterRow
	if jsonv2.Unmarshal(raw, &rows, jsonv2.RejectUnknownMembers(true)) != nil || rows == nil {
		fieldErrs.Add(path, "Enter valid repeater rows.")
		return nil, nil
	}
	if len(rows) > 200 {
		fieldErrs.Add(path, "Too many repeater rows.")
		return nil, nil
	}
	if c := field.Constraints; c != nil && (len(rows) > 0 || (enforceRequired && field.Required)) {
		if c.MinItems != nil && len(rows) < *c.MinItems {
			fieldErrs.Add(path, fmt.Sprintf("Add at least %d rows.", *c.MinItems))
		}
		if c.MaxItems != nil && len(rows) > *c.MaxItems {
			fieldErrs.Add(path, fmt.Sprintf("Add at most %d rows.", *c.MaxItems))
		}
	}
	seenIDs := map[string]bool{}
	for i := range rows {
		row := &rows[i]
		if row.ID == "" || strings.TrimSpace(row.ID) != row.ID || len(row.ID) > 64 || seenIDs[row.ID] {
			fieldErrs.Add(path, "Each repeater row must have a unique ID.")
			return nil, nil
		}
		seenIDs[row.ID] = true
		if row.Values == nil {
			row.Values = map[string]json.RawMessage{}
		}
		if err := validator.validateScope(field.Fields, row.Values, joinPath(path, row.ID), fieldErrs, enforceRequired); err != nil {
			return nil, err
		}
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func (validator fieldValidator) validateFlexibleValue(field models.Field, raw json.RawMessage, path string, fieldErrs models.FieldErrors, enforceRequired bool) (json.RawMessage, error) {
	var blocks []flexibleBlock
	if jsonv2.Unmarshal(raw, &blocks, jsonv2.RejectUnknownMembers(true)) != nil || blocks == nil {
		fieldErrs.Add(path, "Enter valid layout blocks.")
		return nil, nil
	}
	if len(blocks) > 200 {
		fieldErrs.Add(path, "Too many layout blocks.")
		return nil, nil
	}
	if c := field.Constraints; c != nil && (len(blocks) > 0 || (enforceRequired && field.Required)) {
		if c.MinItems != nil && len(blocks) < *c.MinItems {
			fieldErrs.Add(path, fmt.Sprintf("Add at least %d blocks.", *c.MinItems))
		}
		if c.MaxItems != nil && len(blocks) > *c.MaxItems {
			fieldErrs.Add(path, fmt.Sprintf("Add at most %d blocks.", *c.MaxItems))
		}
	}
	layoutByKey := make(map[string]models.FieldLayout, len(field.Layouts))
	for _, layout := range field.Layouts {
		layoutByKey[layout.Key] = layout
	}
	seenIDs := map[string]bool{}
	for i := range blocks {
		block := &blocks[i]
		if block.ID == "" || strings.TrimSpace(block.ID) != block.ID || len(block.ID) > 64 || seenIDs[block.ID] {
			fieldErrs.Add(path, "Each layout block must have a unique ID.")
			return nil, nil
		}
		seenIDs[block.ID] = true
		layout, ok := layoutByKey[block.Layout]
		if !ok {
			fieldErrs.Add(joinPath(path, block.ID), "Unsupported layout type.")
			continue
		}
		if block.Values == nil {
			block.Values = map[string]json.RawMessage{}
		}
		if err := validator.validateScope(layout.Fields, block.Values, joinPath(path, block.ID), fieldErrs, enforceRequired); err != nil {
			return nil, err
		}
	}
	encoded, err := json.Marshal(blocks)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func isFieldVisible(field models.Field, siblings map[string]models.Field, values map[string]json.RawMessage) bool {
	if len(field.Conditions) == 0 {
		return true
	}
	for _, cond := range field.Conditions {
		target, ok := siblings[cond.FieldKey]
		if !ok {
			return false
		}
		raw := values[target.ID]
		if !matchesCondition(target, raw, cond) {
			return false
		}
	}
	return true
}

func matchesCondition(target models.Field, raw json.RawMessage, cond models.FieldCondition) bool {
	switch cond.Operator {
	case "empty":
		if target.Kind == "boolean" {
			var b bool
			return len(raw) == 0 || json.Unmarshal(raw, &b) != nil || !b
		}
		return isEmptyFieldValue(target, raw)
	case "present":
		if target.Kind == "boolean" {
			var b bool
			return len(raw) > 0 && json.Unmarshal(raw, &b) == nil && b
		}
		return !isEmptyFieldValue(target, raw)
	case "equals":
		return scalarConditionString(target, raw) == cond.Value
	case "not_equals":
		return scalarConditionString(target, raw) != cond.Value
	case "selected":
		switch target.Kind {
		case "multiselect", "checkbox_group":
			var items []string
			return json.Unmarshal(raw, &items) == nil && slices.Contains(items, cond.Value)
		default:
			return scalarConditionString(target, raw) == cond.Value
		}
	default:
		return false
	}
}

func scalarConditionString(target models.Field, raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	switch target.Kind {
	case "boolean":
		var b bool
		if json.Unmarshal(raw, &b) == nil {
			return strconv.FormatBool(b)
		}
	case "integer":
		if v, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
			return strconv.FormatInt(v, 10)
		}
	case "money":
		var m moneyValue
		if json.Unmarshal(raw, &m) == nil {
			return m.Amount
		}
	case "datetime":
		var dt dateTimeValue
		if json.Unmarshal(raw, &dt) == nil {
			return dt.Value
		}
	default:
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
	}
	return ""
}

func regenerateNestedIDs(fields []models.Field, values map[string]json.RawMessage) error {
	for _, field := range fields {
		raw, ok := values[field.ID]
		if !ok || len(raw) == 0 {
			continue
		}
		switch field.Kind {
		case "group":
			var nested map[string]json.RawMessage
			if json.Unmarshal(raw, &nested) == nil && nested != nil {
				if err := regenerateNestedIDs(field.Fields, nested); err != nil {
					return err
				}
				encoded, err := json.Marshal(nested)
				if err != nil {
					return err
				}
				values[field.ID] = encoded
			}
		case "repeater":
			var rows []repeaterRow
			if json.Unmarshal(raw, &rows) == nil {
				for i := range rows {
					fresh, err := nanoid.New()
					if err != nil {
						return err
					}
					rows[i].ID = fresh
					if rows[i].Values != nil {
						if err := regenerateNestedIDs(field.Fields, rows[i].Values); err != nil {
							return err
						}
					}
				}
				encoded, err := json.Marshal(rows)
				if err != nil {
					return err
				}
				values[field.ID] = encoded
			}
		case "flexible":
			var blocks []flexibleBlock
			if json.Unmarshal(raw, &blocks) == nil {
				layoutByKey := make(map[string]models.FieldLayout, len(field.Layouts))
				for _, layout := range field.Layouts {
					layoutByKey[layout.Key] = layout
				}
				for i := range blocks {
					fresh, err := nanoid.New()
					if err != nil {
						return err
					}
					blocks[i].ID = fresh
					if layout, ok := layoutByKey[blocks[i].Layout]; ok && blocks[i].Values != nil {
						if err := regenerateNestedIDs(layout.Fields, blocks[i].Values); err != nil {
							return err
						}
					}
				}
				encoded, err := json.Marshal(blocks)
				if err != nil {
					return err
				}
				values[field.ID] = encoded
			}
		}
	}
	return nil
}

func (validator fieldValidator) validateFieldValue(field models.Field, raw json.RawMessage) (json.RawMessage, string) {
	switch field.Kind {
	case "text", "textarea", "markdown":
		var s string
		if json.Unmarshal(raw, &s) != nil || len(s) > 65536 {
			return nil, "Enter valid text up to 65,536 bytes."
		}
		if msg := checkTextConstraints(field.Constraints, s); msg != "" {
			return nil, msg
		}
		return raw, ""
	case "slug":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, "Enter a valid slug."
		}
		if s == "" {
			return raw, ""
		}
		if len(s) > 200 || s == "." || s == ".." {
			return nil, "Use a valid URL segment of at most 200 bytes."
		}
		if field.Constraints != nil && field.Constraints.Pattern != "" {
			if !customSlugSegment.MatchString(s) {
				return nil, "Use letters, numbers, periods, underscores, tildes or hyphens."
			}
		} else if !slugPattern.MatchString(s) {
			return nil, "Use A–Z, a–z, digits, periods, underscores, tildes or hyphens."
		}
		if reservedSlugs[strings.ToLower(s)] {
			return nil, "This slug is reserved by Halo CMS."
		}
		if msg := checkTextConstraints(field.Constraints, s); msg != "" {
			return nil, msg
		}
		return raw, ""
	case "email":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, "Enter a valid email address."
		}
		if s == "" {
			return raw, ""
		}
		if len(s) > 320 || strings.ContainsAny(s, "\r\n") {
			return nil, "Enter a valid email address."
		}
		if msg := checkTextConstraints(field.Constraints, s); msg != "" {
			return nil, msg
		}
		if validator.draft {
			return raw, ""
		}
		if strings.ContainsAny(s, " \t") {
			return nil, "Enter a valid email address."
		}
		parsed, err := mail.ParseAddress(s)
		if err != nil || parsed.Address != s || parsed.Name != "" {
			return nil, "Enter a valid email address."
		}
		_, domain, ok := strings.Cut(parsed.Address, "@")
		if !ok || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
			return nil, "Enter a valid email address."
		}
		return raw, ""
	case "url":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, "Enter a valid URL."
		}
		if s == "" {
			return raw, ""
		}
		if len(s) > 2048 || strings.ContainsAny(s, "\r\n") {
			return nil, "Enter a valid URL."
		}
		parsed, err := url.Parse(s)
		if err != nil || parsed.Scheme == "" {
			return nil, "Enter a valid URL including http:// or https://."
		}
		scheme := strings.ToLower(parsed.Scheme)
		allowed := []string{"http", "https"}
		if field.Constraints != nil && len(field.Constraints.AllowedSchemes) > 0 {
			allowed = field.Constraints.AllowedSchemes
		}
		if !slices.Contains(allowed, scheme) {
			return nil, fmt.Sprintf("URL must use one of: %s.", strings.Join(allowed, ", "))
		}
		if (scheme == "http" || scheme == "https") && parsed.Host == "" {
			return nil, "Enter a valid URL with a host."
		}
		if (scheme == "mailto" || scheme == "tel") && parsed.Opaque == "" {
			return nil, "Enter a valid destination."
		}
		return raw, ""
	case "boolean":
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return nil, "Choose yes or no."
		}
		return raw, ""
	case "integer":
		v, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil {
			return nil, "Enter a whole number."
		}
		if c := field.Constraints; c != nil {
			if c.Min != nil && v < *c.Min {
				return nil, fmt.Sprintf("Enter a number of at least %d.", *c.Min)
			}
			if c.Max != nil && v > *c.Max {
				return nil, fmt.Sprintf("Enter a number of at most %d.", *c.Max)
			}
			if c.Step != nil && *c.Step > 0 {
				base := int64(0)
				if c.Min != nil {
					base = *c.Min
				}
				if (v-base)%*c.Step != 0 {
					return nil, fmt.Sprintf("Enter a number in steps of %d.", *c.Step)
				}
			}
		}
		return raw, ""
	case "float":
		var value *float64
		if json.Unmarshal(raw, &value) != nil || value == nil {
			return nil, "Enter a finite number."
		}
		encoded, err := json.Marshal(*value)
		if err != nil {
			return nil, "Enter a finite number."
		}
		// Compare the stored JSON number, including subnormal values, with the configured bounds.
		if _, msg := validateDecimalString(string(encoded), field.Constraints, 324); msg != "" {
			return nil, msg
		}
		return encoded, ""
	case "bigint":
		var s string
		if json.Unmarshal(raw, &s) != nil || (s != "" && !models.ValidBigInteger(s)) {
			return nil, "Enter a whole number with up to 63 digits."
		}
		if s != "" {
			if _, msg := validateDecimalString(s, field.Constraints, 0); msg != "" {
				return nil, msg
			}
		}
		return raw, ""
	case "decimal":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, "Enter an exact decimal number."
		}
		if s == "" {
			return raw, ""
		}
		parsed, msg := validateDecimalString(s, field.Constraints, 18)
		if msg != "" {
			return nil, msg
		}
		encoded, _ := json.Marshal(parsed.String())
		return encoded, ""
	case "money":
		var m moneyValue
		if jsonv2.Unmarshal(raw, &m, jsonv2.RejectUnknownMembers(true)) != nil {
			return nil, "Enter a valid amount and 3-letter currency code."
		}
		if m.Amount == "" && m.Currency == "" {
			return raw, ""
		}
		if !currencyPattern.MatchString(m.Currency) {
			return nil, "Enter a 3-letter uppercase currency code (for example, USD)."
		}
		if field.Constraints != nil && len(field.Constraints.Currencies) > 0 && !slices.Contains(field.Constraints.Currencies, m.Currency) {
			return nil, fmt.Sprintf("Currency must be one of: %s.", strings.Join(field.Constraints.Currencies, ", "))
		}
		if strings.ContainsAny(m.Amount, "eE") {
			return nil, "Enter the amount without an exponent."
		}
		parsed, msg := validateDecimalString(m.Amount, field.Constraints, 2)
		if msg != "" {
			return nil, msg
		}
		encoded, _ := json.Marshal(moneyValue{Amount: parsed.String(), Currency: m.Currency})
		return encoded, ""
	case "date":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, "Enter a date in YYYY-MM-DD format."
		}
		if s == "" {
			return raw, ""
		}
		parsed, err := time.Parse("2006-01-02", s)
		if err != nil || parsed.Format("2006-01-02") != s {
			return nil, "Enter a valid calendar date (YYYY-MM-DD)."
		}
		if msg := checkDateBounds(field.Constraints, parsed); msg != "" {
			return nil, msg
		}
		return raw, ""
	case "time":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, "Enter a time in HH:MM format."
		}
		if s == "" {
			return raw, ""
		}
		if _, ok := parseWallTime(s); !ok {
			return nil, "Enter a valid time (HH:MM or HH:MM:SS)."
		}
		return raw, ""
	case "datetime":
		var dt dateTimeValue
		if jsonv2.Unmarshal(raw, &dt, jsonv2.RejectUnknownMembers(true)) != nil {
			return nil, "Enter a date, time, and timezone."
		}
		if dt.Value == "" && dt.Timezone == "" {
			return raw, ""
		}
		parsed, msg := parseDateTimeValue(dt)
		if msg != "" {
			return nil, msg
		}
		if msg := checkDateTimeBounds(field.Constraints, parsed); msg != "" {
			return nil, msg
		}
		encoded, _ := json.Marshal(dt)
		return encoded, ""
	case "select", "radio":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, "Choose a valid option."
		}
		if s == "" {
			return raw, ""
		}
		if !hasOptionKey(field.Constraints, s) {
			return nil, "Choose one of the allowed options."
		}
		return raw, ""
	case "multiselect", "checkbox_group":
		var items []string
		if json.Unmarshal(raw, &items) != nil || items == nil {
			return nil, "Choose one or more valid options."
		}
		seen := map[string]bool{}
		for _, item := range items {
			if !hasOptionKey(field.Constraints, item) || seen[item] {
				return nil, "Choose unique allowed options."
			}
			seen[item] = true
		}
		if c := field.Constraints; c != nil && len(items) > 0 {
			if c.MinItems != nil && len(items) < *c.MinItems {
				return nil, fmt.Sprintf("Choose at least %d options.", *c.MinItems)
			}
			if c.MaxItems != nil && len(items) > *c.MaxItems {
				return nil, fmt.Sprintf("Choose at most %d options.", *c.MaxItems)
			}
		}
		return raw, ""
	case "json":
		if len(raw) > 65536 {
			return nil, "JSON value must be at most 65,536 bytes."
		}
		var parsed any
		if json.Unmarshal(raw, &parsed) != nil {
			return nil, "Enter valid JSON."
		}
		if c := field.Constraints; c != nil {
			switch c.JSONRoot {
			case "object":
				if _, ok := parsed.(map[string]any); !ok {
					return nil, "JSON value must be an object."
				}
			case "array":
				if _, ok := parsed.([]any); !ok {
					return nil, "JSON value must be an array."
				}
			}
		}
		maxDepth := 16
		if field.Constraints != nil && field.Constraints.MaxDepth != nil {
			maxDepth = *field.Constraints.MaxDepth
		}
		if jsonDepth(parsed) > maxDepth {
			return nil, fmt.Sprintf("JSON nesting exceeds maximum depth of %d.", maxDepth)
		}
		return raw, ""
	case "color":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, "Enter a hex color (for example, #1d4ed8)."
		}
		if s == "" {
			return raw, ""
		}
		allowAlpha := field.Constraints != nil && field.Constraints.AllowAlpha
		validHex := hex6Pattern.MatchString(s) || (allowAlpha && hex8Pattern.MatchString(s))
		if !validHex {
			if allowAlpha {
				return nil, "Enter a valid #RRGGBB or #RRGGBBAA hex color."
			}
			return nil, "Enter a valid #RRGGBB hex color."
		}
		normalized := strings.ToLower(s)
		if field.Constraints != nil && len(field.Constraints.Palette) > 0 {
			allowed := false
			for _, candidate := range field.Constraints.Palette {
				if strings.ToLower(candidate) == normalized {
					allowed = true
					break
				}
			}
			if !allowed {
				return nil, "Choose one of the approved palette colors."
			}
		}
		encoded, _ := json.Marshal(normalized)
		return encoded, ""
	case "map":
		var m mapValue
		if jsonv2.Unmarshal(raw, &m, jsonv2.RejectUnknownMembers(true)) != nil {
			return nil, "Enter valid map coordinates."
		}
		if m.Latitude == nil && m.Longitude == nil && m.Zoom == nil {
			return raw, ""
		}
		if m.Latitude == nil || m.Longitude == nil {
			return nil, "Enter both latitude and longitude."
		}
		if *m.Latitude < -90 || *m.Latitude > 90 {
			return nil, "Latitude must be between -90 and 90."
		}
		if *m.Longitude < -180 || *m.Longitude > 180 {
			return nil, "Longitude must be between -180 and 180."
		}
		if m.Zoom != nil && (*m.Zoom < 0 || *m.Zoom > 22) {
			return nil, "Zoom must be between 0 and 22."
		}
		encoded, _ := json.Marshal(m)
		return encoded, ""
	case "measurement":
		var m measurementValue
		if jsonv2.Unmarshal(raw, &m, jsonv2.RejectUnknownMembers(true)) != nil {
			return nil, "Enter a valid measurement value and unit."
		}
		if m.Value == "" && m.Unit == "" {
			return raw, ""
		}
		if !unitPattern.MatchString(m.Unit) {
			return nil, "Enter a valid unit (for example, m2, kg, cm)."
		}
		if field.Constraints != nil && len(field.Constraints.Units) > 0 && !slices.Contains(field.Constraints.Units, m.Unit) {
			return nil, fmt.Sprintf("Unit must be one of: %s.", strings.Join(field.Constraints.Units, ", "))
		}
		parsed, msg := validateDecimalString(m.Value, field.Constraints, 6)
		if msg != "" {
			return nil, msg
		}
		encoded, _ := json.Marshal(measurementValue{Value: parsed.String(), Unit: m.Unit})
		return encoded, ""
	case "relation", "media":
		itemLabel := "related entries"
		singleLabel := "related entry"
		if field.Kind == "media" {
			itemLabel = "media assets"
			singleLabel = "media asset"
		}
		if field.Constraints != nil && field.Constraints.Cardinality == "many" {
			var ids []string
			if json.Unmarshal(raw, &ids) != nil || ids == nil {
				return nil, fmt.Sprintf("Select valid %s.", itemLabel)
			}
			seen := map[string]bool{}
			for _, id := range ids {
				if id == "" || len(id) > 64 || seen[id] {
					return nil, fmt.Sprintf("Select unique %s.", itemLabel)
				}
				seen[id] = true
			}
			if len(ids) > 100 {
				return nil, fmt.Sprintf("Select at most 100 %s.", itemLabel)
			}
			if c := field.Constraints; c != nil && len(ids) > 0 {
				if c.MinItems != nil && len(ids) < *c.MinItems {
					return nil, fmt.Sprintf("Select at least %d %s.", *c.MinItems, itemLabel)
				}
				if c.MaxItems != nil && len(ids) > *c.MaxItems {
					return nil, fmt.Sprintf("Select at most %d %s.", *c.MaxItems, itemLabel)
				}
			}
			return raw, ""
		}
		var id string
		if json.Unmarshal(raw, &id) != nil {
			return nil, fmt.Sprintf("Select a valid %s.", singleLabel)
		}
		if len(id) > 64 {
			return nil, fmt.Sprintf("Select a valid %s.", singleLabel)
		}
		return raw, ""
	case "richtext":
		return validateRichTextValue(field, raw)
	default:
		return nil, "Unsupported field kind."
	}
}

func parseWallTime(s string) (time.Time, bool) {
	for _, layout := range []string{"15:04", "15:04:05"} {
		if parsed, err := time.Parse(layout, s); err == nil && parsed.Format(layout) == s {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func parseDateTimeValue(dt dateTimeValue) (time.Time, string) {
	if dt.Value == "" {
		return time.Time{}, "Enter a valid date and time."
	}
	if dt.Timezone == "" || dt.Timezone == "Local" {
		return time.Time{}, "Choose an explicit IANA timezone (for example, UTC)."
	}
	loc, err := time.LoadLocation(dt.Timezone)
	if err != nil {
		return time.Time{}, "Choose a valid IANA timezone (for example, UTC)."
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, dt.Value, loc); err == nil {
			if parsed.Format(layout) != dt.Value {
				return time.Time{}, "This local time does not exist in the selected timezone due to a clock change."
			}
			return parsed, ""
		}
	}
	return time.Time{}, "Enter a valid date and time (YYYY-MM-DDTHH:MM)."
}

func checkDateBounds(c *models.Constraints, d time.Time) string {
	if c == nil {
		return ""
	}
	if c.MinDate != "" {
		if minD, err := time.Parse("2006-01-02", c.MinDate); err == nil && d.Before(minD) {
			return fmt.Sprintf("Choose a date on or after %s.", c.MinDate)
		}
	}
	if c.MaxDate != "" {
		if maxD, err := time.Parse("2006-01-02", c.MaxDate); err == nil && d.After(maxD) {
			return fmt.Sprintf("Choose a date on or before %s.", c.MaxDate)
		}
	}
	return ""
}

func checkDateTimeBounds(c *models.Constraints, dt time.Time) string {
	if c == nil {
		return ""
	}
	dateStr := dt.Format("2006-01-02")
	if c.MinDate != "" && dateStr < c.MinDate {
		return fmt.Sprintf("Choose a date and time on or after %s.", c.MinDate)
	}
	if c.MaxDate != "" && dateStr > c.MaxDate {
		return fmt.Sprintf("Choose a date and time on or before %s.", c.MaxDate)
	}
	return ""
}

func hasOptionKey(c *models.Constraints, key string) bool {
	if c == nil {
		return false
	}
	for _, opt := range c.Options {
		if opt.Key == key {
			return true
		}
	}
	return false
}

func jsonDepth(v any) int {
	switch node := v.(type) {
	case map[string]any:
		best := 1
		for _, child := range node {
			if d := 1 + jsonDepth(child); d > best {
				best = d
			}
		}
		return best
	case []any:
		best := 1
		for _, child := range node {
			if d := 1 + jsonDepth(child); d > best {
				best = d
			}
		}
		return best
	default:
		return 1
	}
}

func validateCrossFieldRulesWithPrefix(fields []models.Field, values map[string]json.RawMessage, prefix string, fieldErrs models.FieldErrors) {
	byKey := make(map[string]models.Field, len(fields))
	for _, field := range fields {
		byKey[field.Key] = field
	}
	for _, field := range fields {
		path := joinPath(prefix, field.Key)
		if field.Constraints == nil || field.Constraints.NotBeforeField == "" || len(fieldErrs[path]) > 0 {
			continue
		}
		if !isFieldVisible(field, byKey, values) {
			continue
		}
		endRaw, hasEnd := values[field.ID]
		if !hasEnd || isEmptyFieldValue(field, endRaw) {
			continue
		}
		startField, ok := byKey[field.Constraints.NotBeforeField]
		if !ok {
			continue
		}
		startRaw, hasStart := values[startField.ID]
		if !hasStart || isEmptyFieldValue(startField, startRaw) {
			continue
		}
		switch field.Kind {
		case "date":
			var startStr, endStr string
			if json.Unmarshal(startRaw, &startStr) == nil && json.Unmarshal(endRaw, &endStr) == nil && endStr < startStr {
				fieldErrs.Add(path, fmt.Sprintf("%s cannot be before %s.", field.Label, startField.Label))
			}
		case "datetime":
			var startDT, endDT dateTimeValue
			if json.Unmarshal(startRaw, &startDT) == nil && json.Unmarshal(endRaw, &endDT) == nil {
				startTime, startMsg := parseDateTimeValue(startDT)
				endTime, endMsg := parseDateTimeValue(endDT)
				if startMsg == "" && endMsg == "" && endTime.Before(startTime) {
					fieldErrs.Add(path, fmt.Sprintf("%s cannot be before %s.", field.Label, startField.Label))
				}
			}
		}
	}
}

func checkTextConstraints(c *models.Constraints, s string) string {
	if c == nil || s == "" {
		return ""
	}
	length := utf8.RuneCountInString(s)
	if c.MinLength != nil && length < *c.MinLength {
		return fmt.Sprintf("Enter at least %d characters.", *c.MinLength)
	}
	if c.MaxLength != nil && length > *c.MaxLength {
		return fmt.Sprintf("Enter at most %d characters.", *c.MaxLength)
	}
	if c.Pattern != "" {
		re, err := regexp.Compile(c.Pattern)
		if err != nil || !re.MatchString(s) {
			return "Value does not match the required format."
		}
	}
	return ""
}

func validateDecimalString(s string, c *models.Constraints, defaultMaxScale int) (numeric.Decimal, string) {
	if len(s) > 64 || strings.TrimSpace(s) != s {
		return numeric.Decimal{}, "Enter a valid decimal number."
	}
	parsed, err := numeric.Parse(s)
	if err != nil {
		return numeric.Decimal{}, "Enter a valid decimal number."
	}
	maxScale := defaultMaxScale
	if c != nil && c.Scale != nil {
		maxScale = *c.Scale
	}
	if parsed.Scale() > maxScale {
		return numeric.Decimal{}, fmt.Sprintf("Use at most %d decimal places.", maxScale)
	}
	if c != nil && c.MinDecimal != "" {
		minVal, err := numeric.Parse(c.MinDecimal)
		if err == nil && parsed.Cmp(minVal) < 0 {
			return numeric.Decimal{}, fmt.Sprintf("Enter an amount of at least %s.", minVal.String())
		}
	}
	if c != nil && c.MaxDecimal != "" {
		maxVal, err := numeric.Parse(c.MaxDecimal)
		if err == nil && parsed.Cmp(maxVal) > 0 {
			return numeric.Decimal{}, fmt.Sprintf("Enter an amount of at most %s.", maxVal.String())
		}
	}
	return parsed, ""
}

func isEmptyFieldValue(field models.Field, raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return true
	}
	switch field.Kind {
	case "text", "textarea", "markdown", "slug", "email", "url", "bigint", "decimal", "date", "time", "select", "radio", "color":
		var s string
		return json.Unmarshal(raw, &s) != nil || strings.TrimSpace(s) == ""
	case "money":
		var m moneyValue
		return json.Unmarshal(raw, &m) != nil || strings.TrimSpace(m.Amount) == "" || strings.TrimSpace(m.Currency) == ""
	case "map":
		var m mapValue
		return json.Unmarshal(raw, &m) != nil || m.Latitude == nil || m.Longitude == nil
	case "measurement":
		var m measurementValue
		return json.Unmarshal(raw, &m) != nil || strings.TrimSpace(m.Value) == "" || strings.TrimSpace(m.Unit) == ""
	case "datetime":
		var dt dateTimeValue
		return json.Unmarshal(raw, &dt) != nil || strings.TrimSpace(dt.Value) == "" || strings.TrimSpace(dt.Timezone) == ""
	case "multiselect", "checkbox_group":
		var items []string
		return json.Unmarshal(raw, &items) != nil || len(items) == 0
	case "relation", "media":
		if field.Constraints != nil && field.Constraints.Cardinality == "many" {
			var ids []string
			return json.Unmarshal(raw, &ids) != nil || len(ids) == 0
		}
		var id string
		return json.Unmarshal(raw, &id) != nil || strings.TrimSpace(id) == ""
	case "richtext":
		return isRichTextEmpty(raw)
	case "group":
		var obj map[string]json.RawMessage
		return json.Unmarshal(raw, &obj) != nil || len(obj) == 0
	case "repeater":
		var rows []repeaterRow
		return json.Unmarshal(raw, &rows) != nil || len(rows) == 0
	case "flexible":
		var blocks []flexibleBlock
		return json.Unmarshal(raw, &blocks) != nil || len(blocks) == 0
	default:
		return false
	}
}

func normalizedUniqueValue(field models.Field, raw json.RawMessage) (string, bool) {
	if isEmptyFieldValue(field, raw) {
		return "", false
	}
	switch field.Kind {
	case "slug", "email":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return "", false
		}
		return strings.ToLower(strings.TrimSpace(s)), true
	case "text", "url":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return "", false
		}
		return strings.TrimSpace(s), true
	case "integer":
		v, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil {
			return "", false
		}
		return strconv.FormatInt(v, 10), true
	case "decimal":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return "", false
		}
		d, err := numeric.Parse(s)
		if err != nil {
			return "", false
		}
		return canonicalDecimalKey(d), true
	default:
		return "", false
	}
}

// canonicalDecimalKey strips trailing fractional zeros so "10.00" and "10" collide as unique values.
func canonicalDecimalKey(d numeric.Decimal) string {
	s := d.String()
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}
