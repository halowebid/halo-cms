package feature_test

import (
	"testing"

	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
)

func TestEmailDeliveryRendersAllTemplateParts(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	err := integrations.SendTemplatedEmail(client.Context(), "editor@example.com",
		"Ready: {{title}}", "Review {{title}}", "<p>{{title}}</p>",
		map[string]string{"title": "<Draft>"})
	if err != nil {
		t.Fatal(err)
	}
	emails.AssertSent(func(_ mail.Message, email *mail.Email) bool {
		return email.HasTo("editor@example.com") &&
			email.Subject == "Ready: <Draft>" &&
			email.Text == "Review <Draft>" &&
			email.HTML == "<p>&lt;Draft&gt;</p>"
	})
}

func TestEmailDeliveryHidesTransportFailure(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"MAIL_MAILER":    "resend",
		"RESEND_API_KEY": "test-secret",
	}))
	requests := httpclienttest.New(client).
		PreventStrayRequests().
		Respond("api.resend.com/*", httpclienttest.Text("test-secret").WithStatus(500))

	err := integrations.SendTemplatedEmail(client.Context(), "editor@example.com",
		"Subject", "Body", "", nil)
	if err == nil || err.Error() != "email transport delivery failed" {
		t.Fatalf("expected safe transport error, got %v", err)
	}
	requests.AssertSentCount(1)
}
