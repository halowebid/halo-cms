package forms

import (
	"context"
	"errors"
	netmail "net/mail"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/mail"
)

type Notifications struct{ recipient string }

func ConfigureNotifications(env *config.Env) (*Notifications, error) {
	recipient := env.String("CONTACT_NOTIFICATION_TO")
	if recipient != "" {
		address, err := netmail.ParseAddress(recipient)
		if err != nil || address.Address != recipient || env.String("MAIL_MAILER") != "smtp" {
			return nil, errors.New("contact notifications require one mailbox and the SMTP mailer")
		}
	}
	return &Notifications{recipient: recipient}, nil
}

func notificationStatus(ctx context.Context) string {
	if laravel.ServicesOf[*Notifications](ctx).recipient == "" {
		return "disabled"
	}
	return "pending"
}

func eligibleNotifications(state string) *db.Query {
	return db.Table("contact_inquiries").WhereEq("notification_status", state).
		WhereNe("status", "spam").WhereNe("status", "in_trash")
}

func Notify(ctx context.Context, state string) error {
	if state != "pending" && state != "failed" {
		return errors.New("select pending or failed notifications")
	}
	recipient := laravel.ServicesOf[*Notifications](ctx).recipient
	if recipient == "" {
		return nil
	}
	type candidate struct {
		ID string `db:"id"`
	}
	rows, err := eligibleNotifications(state).Select("id").
		OrderBy("created_at").OrderBy("id").Limit(25).Get[candidate](ctx)
	if err != nil {
		return err
	}
	var failure error
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Never reclaim sending automatically: SMTP may have accepted the message before a crash.
		claimed, err := eligibleNotifications(state).WhereEq("id", row.ID).
			Update(ctx, db.Values{"notification_status": "sending"})
		if err != nil {
			return err
		}
		if claimed == 0 {
			continue
		}
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		sendErr := mail.To(mail.Addr(recipient)).Send(sendCtx, mail.Message{
			Subject: "New contact inquiry",
			Text:    "Open the private contact inbox in the dashboard to review the message.",
		})
		cancel()
		result := "sent"
		if sendErr != nil {
			result = "failed"
			failure = errors.New("contact notification failed; review delivery before retrying")
		}
		_, err = db.Table("contact_inquiries").WhereEq("id", row.ID).
			WhereEq("notification_status", "sending").Update(ctx, db.Values{"notification_status": result})
		if err != nil {
			return err
		}
	}
	return failure
}
