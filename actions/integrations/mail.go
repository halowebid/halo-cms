package integrations

import (
	"context"
	"errors"
	"html"
	netmail "net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
)

var (
	templateKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,63}$`)
	templateVarPattern = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`)
)

type emailTemplateRow struct {
	Key       string    `db:"template_key"`
	Subject   string    `db:"subject"`
	TextBody  string    `db:"text_body"`
	HTMLBody  string    `db:"html_body"`
	UpdatedAt time.Time `db:"updated_at"`
}

func ListEmailTemplates(ctx context.Context) ([]models.EmailTemplate, error) {
	rows, err := db.Table("cms_email_templates").
		Select("template_key", "subject", "text_body", "html_body", "updated_at").
		OrderBy("template_key").
		Get[emailTemplateRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.EmailTemplate, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.EmailTemplate{
			Key:       r.Key,
			Subject:   r.Subject,
			TextBody:  r.TextBody,
			HTMLBody:  r.HTMLBody,
			UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

func SaveEmailTemplate(ctx context.Context, key, subject, textBody, htmlBody string) (models.EmailTemplate, error) {
	key = strings.TrimSpace(key)
	subject = strings.TrimSpace(subject)
	textBody = strings.TrimSpace(textBody)
	fields := models.FieldErrors{}
	if !templateKeyPattern.MatchString(key) {
		fields.Add("key", "Template key must start with a lowercase letter (2-64 chars).")
	}
	if subject == "" || len(subject) > 255 {
		fields.Add("subject", "Email subject is required (max 255 characters).")
	}
	if textBody == "" {
		fields.Add("textBody", "Plain-text email body is required.")
	}
	if len(fields) > 0 {
		return models.EmailTemplate{}, &models.ValidationError{
			Message: "Fix the email template fields and try again.",
			Fields:  fields,
		}
	}
	now := date.Now(ctx).UTC()
	exists, err := db.Table("cms_email_templates").WhereEq("template_key", key).Exists(ctx)
	if err != nil {
		return models.EmailTemplate{}, err
	}
	if exists {
		if _, err := db.Table("cms_email_templates").WhereEq("template_key", key).Update(ctx, db.Values{
			"subject":    subject,
			"text_body":  textBody,
			"html_body":  htmlBody,
			"updated_at": now,
		}); err != nil {
			return models.EmailTemplate{}, err
		}
	} else {
		if err := db.Table("cms_email_templates").Insert(ctx, db.Values{
			"template_key": key,
			"subject":      subject,
			"text_body":    textBody,
			"html_body":    htmlBody,
			"created_at":   now,
			"updated_at":   now,
		}); err != nil {
			return models.EmailTemplate{}, err
		}
	}
	return models.EmailTemplate{
		Key:       key,
		Subject:   subject,
		TextBody:  textBody,
		HTMLBody:  htmlBody,
		UpdatedAt: now.Format(time.RFC3339),
	}, nil
}

func RenderEmailTemplate(subject, textBody, htmlBody string, vars map[string]string) (string, string, string, error) {
	subject = strings.TrimSpace(subject)
	textBody = strings.TrimSpace(textBody)
	fields := models.FieldErrors{}
	if subject == "" {
		fields.Add("subject", "Email subject is required before delivery.")
	}
	if textBody == "" {
		fields.Add("textBody", "Plain-text body is required before delivery.")
	}
	if len(fields) > 0 {
		return "", "", "", &models.ValidationError{
			Message: "Email template is missing required fields.",
			Fields:  fields,
		}
	}
	substitute := func(tpl string, escapeHTML bool) string {
		return templateVarPattern.ReplaceAllStringFunc(tpl, func(match string) string {
			parts := templateVarPattern.FindStringSubmatch(match)
			if len(parts) < 2 {
				return ""
			}
			val := vars[parts[1]]
			if escapeHTML {
				return html.EscapeString(val)
			}
			return val
		})
	}
	renderedSubject := strings.ReplaceAll(strings.ReplaceAll(substitute(subject, false), "\r", ""), "\n", "")
	renderedText := substitute(textBody, false)
	renderedHTML := ""
	if strings.TrimSpace(htmlBody) != "" {
		renderedHTML = substitute(htmlBody, true)
	}
	return renderedSubject, renderedText, renderedHTML, nil
}

func SendTemplatedEmail(ctx context.Context, recipient, subject, textBody, htmlBody string, vars map[string]string) error {
	recipient = strings.TrimSpace(recipient)
	addr, err := netmail.ParseAddress(recipient)
	if err != nil || addr.Address != recipient {
		return &models.ValidationError{
			Message: "Enter a valid recipient email address.",
			Fields:  map[string][]string{"to": {"Provide a valid email address."}},
		}
	}
	renderedSubject, renderedText, renderedHTML, err := RenderEmailTemplate(subject, textBody, htmlBody, vars)
	if err != nil {
		return err
	}
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	msg := mail.Message{
		Subject: renderedSubject,
		Text:    renderedText,
		HTML:    renderedHTML,
	}
	if err := mail.To(mail.Addr(recipient)).Send(sendCtx, msg); err != nil {
		// Never expose SMTP credentials or transport internals to callers (X05).
		return errors.New("email transport delivery failed")
	}
	return nil
}
