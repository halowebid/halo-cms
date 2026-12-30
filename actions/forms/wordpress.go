package forms

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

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
