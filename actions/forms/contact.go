package forms

import (
	"context"
	"errors"

	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var ErrConflict = errors.New("contact form version or submission conflict")

type Revision struct {
	Version      int    `db:"version" json:"version"`
	EmailLabel   string `db:"email_label" json:"emailLabel"`
	MessageLabel string `db:"message_label" json:"messageLabel"`
}

func Current(ctx context.Context) (Revision, error) {
	row, err := db.Table("contact_form_revisions").
		Select("version", "email_label", "message_label").
		OrderByDesc("version").First[Revision](ctx)
	if db.IsNotFound(err) {
		return Revision{}, nil
	}
	return row, err
}

func Publish(ctx context.Context, labels Revision) (Revision, error) {
	current, err := Current(ctx)
	if err != nil {
		return Revision{}, err
	}
	id, err := nanoid.New()
	if err != nil {
		return Revision{}, err
	}
	labels.Version = current.Version + 1
	now := date.Now(ctx).UTC()
	err = db.Table("contact_form_revisions").Insert(ctx, db.Values{
		"id":            id,
		"version":       labels.Version,
		"email_label":   labels.EmailLabel,
		"message_label": labels.MessageLabel,
		"created_at":    now,
		"updated_at":    now,
	})
	if err != nil && db.IsUniqueViolation(err) {
		return Revision{}, ErrConflict
	}
	return labels, err
}

type Inquiry struct {
	Version int    `json:"version"`
	Key     string `json:"key"`
	Email   string `json:"email" db:"email"`
	Message string `json:"message" db:"message"`
}

func Submit(ctx context.Context, input Inquiry) error {
	current, err := Current(ctx)
	if err != nil {
		return err
	}
	if current.Version == 0 || input.Version != current.Version {
		return ErrConflict
	}
	id, err := nanoid.New()
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	count, err := db.Table("contact_inquiries").InsertOrIgnore(ctx, db.Values{
		"id":             id,
		"form_version":   input.Version,
		"submission_key": input.Key,
		"email":          input.Email,
		"message":        input.Message,
		"created_at":     now,
		"updated_at":     now,
	})
	if err != nil || count == 1 {
		return err
	}
	prior, err := db.Table("contact_inquiries").
		Select("email", "message").
		WhereEq("form_version", input.Version).
		WhereEq("submission_key", input.Key).
		First[Inquiry](ctx)
	if err != nil {
		return err
	}
	if prior.Email != input.Email || prior.Message != input.Message {
		return ErrConflict
	}
	return nil
}

type ReceivedInquiry struct {
	ID           string `db:"id" json:"id"`
	Email        string `db:"email" json:"email"`
	Message      string `db:"message" json:"message"`
	EmailLabel   string `db:"email_label" json:"emailLabel"`
	MessageLabel string `db:"message_label" json:"messageLabel"`
	Version      int    `db:"form_version" json:"version"`
}

func Inbox(ctx context.Context, page int) ([]ReceivedInquiry, bool, error) {
	const size = 20
	rows, err := db.Table("contact_inquiries").Join("contact_form_revisions", "contact_form_revisions.version", "=", "contact_inquiries.form_version").
		Select("contact_inquiries.id", "email", "message", "form_version", "email_label", "message_label").
		OrderByDesc("contact_inquiries.created_at").OrderByDesc("form_version").OrderByDesc("contact_inquiries.id").
		Offset((page - 1) * size).Limit(size + 1).Get[ReceivedInquiry](ctx)
	if err != nil {
		return nil, false, err
	}
	return rows[:min(size, len(rows))], len(rows) > size, nil
}
