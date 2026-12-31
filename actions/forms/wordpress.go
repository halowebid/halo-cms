package forms

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

var cf7TagPattern = regexp.MustCompile(`\[([a-zA-Z0-9_-]+)(\*?)(?:\s+([^\]]+))?\]`)

// ConvertedFormField represents a mapped WordPress form control produced from shortcode analysis (B33).
type ConvertedFormField struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
}

// ConvertedFormSpec summarizes mapped fields, unsupported controls, and an optional
// Halo CMS contact form preview JSON payload for operator review (B33).
type ConvertedFormSpec struct {
	Plugin      string               `json:"plugin"`
	Fields      []ConvertedFormField `json:"fields"`
	Unsupported []string             `json:"unsupported"`
	PreviewJSON string               `json:"previewJson,omitempty"`
}

// ParseContactForm7Shortcode converts Contact Form 7 shortcode markup into mapped Halo CMS
// fields while reporting any unsupported controls (such as quiz, captcha, or file uploads) (B33).
func ParseContactForm7Shortcode(raw string) (ConvertedFormSpec, error) {
	spec := ConvertedFormSpec{
		Plugin:      "contact-form-7",
		Fields:      []ConvertedFormField{},
		Unsupported: []string{},
	}
	matches := cf7TagPattern.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return spec, ErrUnsupportedForm
	}
	seenKeys := map[string]bool{}
	for _, m := range matches {
		tag := strings.ToLower(strings.TrimSpace(m[1]))
		required := m[2] == "*"
		rest := strings.TrimSpace(m[3])
		if tag == "submit" {
			continue
		}
		key := ""
		if rest != "" {
			parts := strings.Fields(rest)
			if len(parts) > 0 && !strings.HasPrefix(parts[0], `"`) {
				key = parts[0]
			}
		}
		switch tag {
		case "email", "textarea", "text":
			if key == "" {
				key = tag
			}
			if seenKeys[key] {
				spec.Unsupported = append(spec.Unsupported, fmt.Sprintf("duplicate field key %q", key))
				continue
			}
			seenKeys[key] = true
			spec.Fields = append(spec.Fields, ConvertedFormField{Key: key, Kind: tag, Required: required})
		default:
			spec.Unsupported = append(spec.Unsupported, fmt.Sprintf("unsupported CF7 tag [%s]", tag))
		}
	}
	// Build a preview payload when an approved email + textarea pair is present.
	var emailField, msgField *ConvertedFormField
	for i := range spec.Fields {
		switch spec.Fields[i].Kind {
		case "email":
			if emailField == nil {
				emailField = &spec.Fields[i]
			}
		case "textarea":
			if msgField == nil {
				msgField = &spec.Fields[i]
			}
		}
	}
	if emailField != nil && emailField.Required && msgField != nil {
		preview := map[string]any{
			"plugin":          "contact-form-7",
			"form_id":         1,
			"mode":            "preview",
			"review_delivery": true,
			"fields": []map[string]any{
				{"key": emailField.Key, "kind": "email", "required": emailField.Required},
				{"key": msgField.Key, "kind": "textarea", "required": msgField.Required},
			},
		}
		if encoded, err := json.Marshal(preview); err == nil {
			spec.PreviewJSON = string(encoded)
		}
	}
	return spec, nil
}

var ErrUnsupportedForm = errors.New("Use one reviewed Contact Form 7 email and message pair or a Gravity Forms text, conditional step and email.")

type previewField struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Required *bool  `json:"required"`
	ShowIf   *struct {
		Key    string `json:"key"`
		Equals string `json:"equals"`
	} `json:"show_if"`
}

func (field previewField) isControl(kind string) bool {
	return field.Kind == kind && field.ShowIf == nil && field.Required != nil
}

func (r *Revision) applyPreview(raw string) error {
	var preview struct {
		Plugin         string         `json:"plugin"`
		ID             int            `json:"form_id"`
		Mode           string         `json:"mode"`
		ReviewDelivery bool           `json:"review_delivery"`
		Fields         []previewField `json:"fields"`
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&preview) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return ErrUnsupportedForm
	}
	if preview.Mode != "preview" || preview.ID < 1 || !preview.ReviewDelivery {
		return ErrUnsupportedForm
	}
	fields := preview.Fields
	keys := map[string]bool{}
	for _, field := range fields {
		if strings.TrimSpace(field.Key) == "" || keys[field.Key] {
			return ErrUnsupportedForm
		}
		keys[field.Key] = true
	}
	switch {
	case preview.Plugin == "contact-form-7" && len(fields) == 2:
		email, message := fields[0], fields[1]
		if !email.isControl("email") || !*email.Required || !message.isControl("textarea") {
			return ErrUnsupportedForm
		}
		r.MessageOptional = !*message.Required
	case preview.Plugin == "gravityform" && len(fields) == 3:
		message, step, email := fields[0], fields[1], fields[2]
		if !message.isControl("text") || !*message.Required || !email.isControl("email") {
			return ErrUnsupportedForm
		}
		if step.Kind != "step" || step.Required != nil || step.ShowIf == nil || step.ShowIf.Key != message.Key {
			return ErrUnsupportedForm
		}
		value := step.ShowIf.Equals
		if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\r\n\x00") || utf8.RuneCountInString(value) > 100 {
			return ErrUnsupportedForm
		}
		r.EmailWhenMessage = value
		r.EmailOptional = !*email.Required
	default:
		return ErrUnsupportedForm
	}
	return nil
}
