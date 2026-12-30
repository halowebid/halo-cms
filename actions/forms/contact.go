package forms

import (
	"context"
	"errors"
	"strings"
	"time"

	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var ErrConflict = errors.New("contact form version or submission conflict")

type Revision struct {
	Attachments      string `db:"attachments" json:"attachments"`
	EmailOptional    bool   `db:"email_optional" json:"emailOptional"`
	MessageOptional  bool   `db:"message_optional" json:"messageOptional"`
	EmailWhenMessage string `db:"email_when_message" json:"emailWhenMessage"`
	Version          int    `db:"version" json:"version"`
	EmailLabel       string `db:"email_label" json:"emailLabel"`
	MessageLabel     string `db:"message_label" json:"messageLabel"`
}

func Current(ctx context.Context) (Revision, error) {
	row, err := db.Table("contact_form_revisions").
		Select("attachments", "version", "email_label", "message_label", "email_optional", "message_optional", "email_when_message").
		OrderByDesc("version").First[Revision](ctx)
	if db.IsNotFound(err) {
		return Revision{}, nil
	}
	return row, err
}

type Publication struct {
	Attachments      string `json:"attachments"`
	EmailLabel       string `json:"emailLabel"`
	MessageLabel     string `json:"messageLabel"`
	WordPressPreview string `json:"wordpressPreview"`
}

func Publish(ctx context.Context, input Publication) (Revision, error) {
	current, err := Current(ctx)
	if err != nil {
		return Revision{}, err
	}
	id, err := nanoid.New()
	if err != nil {
		return Revision{}, err
	}
	labels := Revision{Attachments: input.Attachments, Version: current.Version + 1, EmailLabel: input.EmailLabel, MessageLabel: input.MessageLabel}
	if input.WordPressPreview != "" {
		if err := labels.applyPreview(input.WordPressPreview); err != nil {
			return Revision{}, err
		}
	} else {
		labels.EmailOptional = current.EmailOptional
		labels.MessageOptional = current.MessageOptional
		labels.EmailWhenMessage = current.EmailWhenMessage
	}
	now := date.Now(ctx).UTC()
	err = db.Table("contact_form_revisions").Insert(ctx, db.Values{
		"id":                 id,
		"version":            labels.Version,
		"attachments":        labels.Attachments,
		"email_optional":     labels.EmailOptional,
		"message_optional":   labels.MessageOptional,
		"email_when_message": labels.EmailWhenMessage,
		"email_label":        labels.EmailLabel,
		"message_label":      labels.MessageLabel,
		"created_at":         now,
		"updated_at":         now,
	})
	if err != nil && db.IsUniqueViolation(err) {
		return Revision{}, ErrConflict
	}
	return labels, err
}

var ErrInvalidAnswers = errors.New("invalid contact answers")

type Inquiry struct {
	Attachment     string `json:"attachment" db:"-"`
	AttachmentHash string `json:"-" db:"attachment_hash"`
	EmailProvided  bool   `json:"-" db:"-"`
	Version        int    `json:"version"`
	Key            string `json:"key"`
	Email          string `json:"email" db:"email"`
	Message        string `json:"message" db:"message"`
}

func Submit(ctx context.Context, input Inquiry) error {
	current, err := Current(ctx)
	if err != nil {
		return err
	}
	if current.Version == 0 || input.Version != current.Version {
		return ErrConflict
	}
	visible := current.EmailWhenMessage == "" || input.Message == current.EmailWhenMessage
	if !current.MessageOptional && strings.TrimSpace(input.Message) == "" {
		return ErrInvalidAnswers
	}
	if !visible && (input.EmailProvided || input.Email != "") {
		return ErrInvalidAnswers
	}
	if visible && !current.EmailOptional && input.Email == "" {
		return ErrInvalidAnswers
	}
	if input.Attachment != "" && current.Attachments != "png" {
		return ErrInvalidAnswers
	}
	clean, digest, err := privateImage(input.Attachment)
	if err != nil {
		return err
	}
	id, err := nanoid.New()
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	count, err := db.Table("contact_inquiries").InsertOrIgnore(ctx, db.Values{
		"id":                  id,
		"form_version":        input.Version,
		"submission_key":      input.Key,
		"notification_status": notificationStatus(ctx),
		"attachment":          clean, "attachment_hash": digest,
		"email":      input.Email,
		"message":    input.Message,
		"created_at": now,
		"updated_at": now,
	})
	if err != nil || count == 1 {
		return err
	}
	prior, err := db.Table("contact_inquiries").
		Select("email", "message", "attachment_hash").
		WhereEq("form_version", input.Version).
		WhereEq("submission_key", input.Key).
		First[Inquiry](ctx)
	if err != nil {
		return err
	}
	if prior.AttachmentHash != digest || prior.Email != input.Email || prior.Message != input.Message {
		return ErrConflict
	}
	return nil
}

type ReceivedInquiry struct {
	HasAttachment bool      `db:"has_attachment" json:"hasAttachment"`
	Status        string    `db:"status" json:"status"`
	UpdatedAt     time.Time `db:"updated_at" json:"-"`
	CanExpire     bool      `db:"-" json:"canExpire"`
	ID            string    `db:"id" json:"id"`
	Email         string    `db:"email" json:"email"`
	Message       string    `db:"message" json:"message"`
	EmailLabel    string    `db:"email_label" json:"emailLabel"`
	MessageLabel  string    `db:"message_label" json:"messageLabel"`
	Version       int       `db:"form_version" json:"version"`
}

func receivedInquiries() *db.Query {
	return db.Table("contact_inquiries").
		Join("contact_form_revisions", "contact_form_revisions.version", "=", "contact_inquiries.form_version").
		Select("contact_inquiries.id", "email", "message", "form_version", "email_label", "message_label", "status", "contact_inquiries.updated_at").SelectRaw("attachment_hash <> '' AS has_attachment")
}

// Only status transitions change updated_at after submission.
func trashCutoff(ctx context.Context) time.Time {
	return date.Now(ctx).UTC().Add(-30 * 24 * time.Hour)
}

func Inbox(ctx context.Context, page int) ([]ReceivedInquiry, bool, error) {
	const size = 20
	rows, err := receivedInquiries().
		OrderByDesc("contact_inquiries.created_at").OrderByDesc("form_version").OrderByDesc("contact_inquiries.id").
		Offset((page - 1) * size).Limit(size + 1).Get[ReceivedInquiry](ctx)
	if err != nil {
		return nil, false, err
	}
	cutoff := trashCutoff(ctx)
	for i := range rows {
		rows[i].CanExpire = rows[i].Status == "in_trash" && !rows[i].UpdatedAt.After(cutoff)
	}
	return rows[:min(size, len(rows))], len(rows) > size, nil
}

type Review struct {
	ID     string
	Status string
}

func SetStatus(ctx context.Context, review Review) error {
	count, err := db.Table("contact_inquiries").WhereEq("id", review.ID).WhereNe("status", review.Status).
		Update(ctx, db.Values{"status": review.Status, "updated_at": date.Now(ctx).UTC()})
	if err == nil && count == 0 {
		return ErrConflict
	}
	return err
}

func Expire(ctx context.Context, id string) error {
	count, err := db.Table("contact_inquiries").WhereEq("id", id).WhereEq("status", "in_trash").
		WhereLe("updated_at", trashCutoff(ctx)).Delete(ctx)
	if err == nil && count == 0 {
		return ErrConflict
	}
	return err
}

type ExportRequest struct {
	ID    string
	Actor string
}

func Export(ctx context.Context, request ExportRequest) (ReceivedInquiry, error) {
	row, err := receivedInquiries().WhereEq("contact_inquiries.id", request.ID).First[ReceivedInquiry](ctx)
	if err != nil {
		return ReceivedInquiry{}, err
	}
	id, err := nanoid.New()
	if err != nil {
		return ReceivedInquiry{}, err
	}
	now := date.Now(ctx).UTC()
	err = db.Table("contact_inquiry_exports").Insert(ctx, db.Values{
		"id": id, "inquiry_id": row.ID, "actor": request.Actor, "created_at": now, "updated_at": now,
	})
	return row, err
}
