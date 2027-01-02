package models

import (
	"errors"
	"regexp"
)

// Leave one byte for the sign within the 64-byte exact number limit.
var bigIntegerPattern = regexp.MustCompile(`^[+-]?[0-9]{1,63}$`)

func ValidBigInteger(value string) bool { return bigIntegerPattern.MatchString(value) }

var (
	ErrNotFound = errors.New("content not found")
	ErrInvalid  = errors.New("invalid content")
	ErrConflict = errors.New("revision conflict")
)

type FieldErrors map[string][]string

func (e FieldErrors) Add(field, message string) {
	e[field] = append(e[field], message)
}

type ValidationError struct {
	Message string
	Fields  FieldErrors
}

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrInvalid }

type PostType struct {
	ACFGroupKey    string   `json:"acfGroupKey,omitempty"`
	ID             string   `json:"id"`
	Label          string   `json:"label"`
	Plural         string   `json:"plural"`
	Key            string   `json:"key"`
	Kind           string   `json:"kind"`
	DraftsDisabled bool     `json:"draftsDisabled,omitempty"`
	Locales        []string `json:"locales,omitempty"`
	DefaultLocale  string   `json:"defaultLocale,omitempty"`
	CandidateID    string   `json:"candidateId"`
	ActiveID       string   `json:"activeId"`
	Fields         []Field  `json:"fields"`
}

type FieldOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type FieldCondition struct {
	FieldKey string `json:"fieldKey"`
	Operator string `json:"operator"`
	Value    string `json:"value,omitempty"`
}

type FieldLayout struct {
	ID     string  `json:"id"`
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Fields []Field `json:"fields"`
}

type Constraints struct {
	MinLength          *int          `json:"minLength,omitempty"`
	MaxLength          *int          `json:"maxLength,omitempty"`
	Pattern            string        `json:"pattern,omitempty"`
	Min                *int64        `json:"min,omitempty"`
	Max                *int64        `json:"max,omitempty"`
	Step               *int64        `json:"step,omitempty"`
	MinDecimal         string        `json:"minDecimal,omitempty"`
	MaxDecimal         string        `json:"maxDecimal,omitempty"`
	Scale              *int          `json:"scale,omitempty"`
	Currencies         []string      `json:"currencies,omitempty"`
	AllowedSchemes     []string      `json:"allowedSchemes,omitempty"`
	SourceKey          string        `json:"sourceKey,omitempty"`
	Options            []FieldOption `json:"options,omitempty"`
	MinItems           *int          `json:"minItems,omitempty"`
	MaxItems           *int          `json:"maxItems,omitempty"`
	MinDate            string        `json:"minDate,omitempty"`
	MaxDate            string        `json:"maxDate,omitempty"`
	NotBeforeField     string        `json:"notBeforeField,omitempty"`
	JSONRoot           string        `json:"jsonRoot,omitempty"`
	MaxDepth           *int          `json:"maxDepth,omitempty"`
	TargetTypeKey      string        `json:"targetTypeKey,omitempty"`
	Cardinality        string        `json:"cardinality,omitempty"`
	InverseKey         string        `json:"inverseKey,omitempty"`
	InverseCardinality string        `json:"inverseCardinality,omitempty"`
	MediaKinds         []string      `json:"mediaKinds,omitempty"`
	EditorPreset       string        `json:"editorPreset,omitempty"`
	AllowAlpha         bool          `json:"allowAlpha,omitempty"`
	Palette            []string      `json:"palette,omitempty"`
	Units              []string      `json:"units,omitempty"`
	Formula            string        `json:"formula,omitempty"`
}

type CustomFieldRef struct {
	PluginID string `json:"pluginId"`
	Key      string `json:"key"`
}

func (ref *CustomFieldRef) Equal(other *CustomFieldRef) bool {
	if ref == nil || other == nil {
		return ref == other
	}
	return *ref == *other
}

type Field struct {
	CustomField    *CustomFieldRef  `json:"customField,omitempty"`
	ACFFieldKey    string           `json:"acfFieldKey,omitempty"`
	ID             string           `json:"id"`
	Key            string           `json:"key"`
	Label          string           `json:"label"`
	Kind           string           `json:"kind"`
	Required       bool             `json:"required"`
	BooleanDefault *bool            `json:"booleanDefault,omitempty"`
	Unique         bool             `json:"unique,omitempty"`
	Localized      bool             `json:"localized,omitempty"`
	Help           string           `json:"help,omitempty"`
	Tab            string           `json:"tab,omitempty"`
	Constraints    *Constraints     `json:"constraints,omitempty"`
	Conditions     []FieldCondition `json:"conditions,omitempty"`
	Fields         []Field          `json:"fields,omitempty"`
	Layouts        []FieldLayout    `json:"layouts,omitempty"`
}

func (f Field) CanSupplyTitle() bool {
	return f.Kind == "text" || f.Kind == "slug" || f.Kind == "email"
}

func (f Field) IsUnique() bool {
	return f.Unique || f.Kind == "slug"
}
