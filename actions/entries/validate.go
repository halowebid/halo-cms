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
	"go.laravel.com/numeric"
)

var (
	slugPattern     = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	reservedSlugs   = map[string]bool{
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

func validateFieldValue(field models.Field, raw json.RawMessage) (json.RawMessage, string) {
	switch field.Kind {
	case "text", "textarea":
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
		if len(s) > 200 || !slugPattern.MatchString(s) {
			return nil, "Use lowercase letters, numbers, and single hyphens."
		}
		if reservedSlugs[s] {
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
		if len(s) > 320 || strings.ContainsAny(s, " \t\r\n") {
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
		defaultScale := 2
		if field.Constraints != nil && field.Constraints.Scale != nil {
			defaultScale = *field.Constraints.Scale
		}
		parsed, msg := validateDecimalString(m.Amount, field.Constraints, defaultScale)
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

func validateCrossFieldRules(fields []models.Field, values map[string]json.RawMessage, fieldErrs models.FieldErrors) {
	byKey := make(map[string]models.Field, len(fields))
	for _, field := range fields {
		byKey[field.Key] = field
	}
	for _, field := range fields {
		if field.Constraints == nil || field.Constraints.NotBeforeField == "" || len(fieldErrs[field.Key]) > 0 {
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
				fieldErrs.Add(field.Key, fmt.Sprintf("%s cannot be before %s.", field.Label, startField.Label))
			}
		case "datetime":
			var startDT, endDT dateTimeValue
			if json.Unmarshal(startRaw, &startDT) == nil && json.Unmarshal(endRaw, &endDT) == nil {
				startTime, startMsg := parseDateTimeValue(startDT)
				endTime, endMsg := parseDateTimeValue(endDT)
				if startMsg == "" && endMsg == "" && endTime.Before(startTime) {
					fieldErrs.Add(field.Key, fmt.Sprintf("%s cannot be before %s.", field.Label, startField.Label))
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
	case "text", "textarea", "slug", "email", "url", "decimal", "date", "time", "select", "radio":
		var s string
		return json.Unmarshal(raw, &s) != nil || strings.TrimSpace(s) == ""
	case "money":
		var m moneyValue
		return json.Unmarshal(raw, &m) != nil || strings.TrimSpace(m.Amount) == "" || strings.TrimSpace(m.Currency) == ""
	case "datetime":
		var dt dateTimeValue
		return json.Unmarshal(raw, &dt) != nil || strings.TrimSpace(dt.Value) == "" || strings.TrimSpace(dt.Timezone) == ""
	case "multiselect", "checkbox_group":
		var items []string
		return json.Unmarshal(raw, &items) != nil || len(items) == 0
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
