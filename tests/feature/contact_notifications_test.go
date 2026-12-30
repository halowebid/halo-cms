package feature_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/forms"
	"github.com/halowebid/halo-cms/bootstrap"
	"github.com/halowebid/halo-cms/tests"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
)

type contactTransport struct {
	attempts int
	sent     []*mail.Email
}

func (transport *contactTransport) Send(_ context.Context, email *mail.Email) error {
	transport.attempts++
	if transport.attempts == 1 {
		return errors.New("private transport detail")
	}
	transport.sent = append(transport.sent, email)
	return nil
}

func TestContactNotificationRetry(t *testing.T) {
	transport := &contactTransport{}
	options := bootstrap.Options()
	register := options.Register
	options.Register = func(app *laravel.Registrar) error {
		app.Mailer("smtp", transport)
		return register(app)
	}
	client := tests.InstalledWithOptions(t, options, laraveltest.Env(map[string]string{
		"MAIL_MAILER": "smtp", "MAIL_FROM_ADDRESS": "sender@example.com", "CONTACT_NOTIFICATION_TO": "inbox@example.com",
	}))
	createContactFixture(t, client)
	const submit = "/forms/contact/inquiries"
	body := map[string]string{"version": "1", "key": "1234567890abcdef1234567890abcdef", "email": "visitor@example.com", "message": "Private message"}
	client.PostJSON(submit, body).AssertNoContent()
	if transport.attempts != 0 {
		t.Fatal("submission waited for mail")
	}
	client.AssertDatabaseHas("contact_inquiries", db.Values{"notification_status": "pending"})
	client.Command("contact:notify pending").AssertFailed().AssertErrorOutputMissing("private transport detail")
	client.AssertDatabaseHas("contact_inquiries", db.Values{"notification_status": "failed"})
	client.PostJSON(submit, body).AssertNoContent()
	body["message"] = "Changed"
	client.PostJSON(submit, body).AssertStatus(409)
	client.Command("contact:notify pending").AssertSuccessful()
	if transport.attempts != 1 {
		t.Fatal("submission replay or pending scan retried a failure")
	}
	type inquiryID struct {
		ID string `db:"id"`
	}
	row, err := db.Table("contact_inquiries").Select("id").First[inquiryID](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"spam", "in_trash", "new"} {
		if err := forms.SetStatus(client.Context(), forms.Review{ID: row.ID, Status: status}); err != nil {
			t.Fatal(err)
		}
		if status != "new" {
			client.Command("contact:notify failed").AssertSuccessful()
			client.AssertDatabaseHas("contact_inquiries", db.Values{"notification_status": "failed"})
			if transport.attempts != 1 {
				t.Fatal("notification sent for spam or trash")
			}
		}
	}
	client.Command("contact:notify failed").AssertSuccessful()
	client.Command("contact:notify failed").AssertSuccessful()
	client.AssertDatabaseCount("contact_inquiries", 1)
	client.AssertDatabaseHas("contact_inquiries", db.Values{"notification_status": "sent"})
	if transport.attempts != 2 || len(transport.sent) != 1 {
		t.Fatalf("attempts %d sent %d", transport.attempts, len(transport.sent))
	}
	sent := transport.sent[0]
	if !sent.HasTo("inbox@example.com") || sent.HasTo("visitor@example.com") || strings.Contains(sent.Text+sent.Subject+sent.HTML, "visitor@example.com") || strings.Contains(sent.Text+sent.Subject+sent.HTML, "Private message") {
		t.Fatal("notification exposed visitor data or used the wrong recipient")
	}
}

func TestContactNotificationsDisabled(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CONTACT_NOTIFICATION_TO": ""}))
	emails := mailtest.New(client)
	createContactFixture(t, client)
	client.PostJSON("/forms/contact/inquiries", map[string]string{"version": "1", "key": "1234567890abcdef1234567890abcdef", "email": "visitor@example.com", "message": "Private message"}).AssertNoContent()
	client.AssertDatabaseHas("contact_inquiries", db.Values{"notification_status": "disabled"})
	client.Command("contact:notify pending").AssertSuccessful()
	client.Command("contact:notify sent").AssertFailed()
	emails.AssertNothingSent()
}

func createContactFixture(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	if _, err := forms.Publish(client.Context(), forms.Publication{EmailLabel: "Email", MessageLabel: "Message"}); err != nil {
		t.Fatal(err)
	}
}
