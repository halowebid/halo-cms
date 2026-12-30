package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func TestPrivateContactInquiries(t *testing.T) {
	visitor := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	visitor.Post("/setup", url.Values{
		"setup_token":           {setupToken},
		"mode":                  {"on"},
		"name":                  {"Admin"},
		"email":                 {"admin@example.com"},
		"password":              {"long enough password"},
		"password_confirmation": {"long enough password"},
		"site_name":             {"Contact site"},
		"site_language":         {"en"},
		"site_timezone":         {"UTC"},
	}).AssertRedirect("/setup/complete")
	const publish = "/dashboard/forms/contact/revisions"
	const form = "/forms/contact"
	const submit = form + "/inquiries"
	labels := map[string]string{"emailLabel": "Reply address", "messageLabel": "Question"}
	const inbox = "/dashboard/forms/contact"
	visitor.Get("/contact").AssertNotFound()
	visitor.Get(inbox).AssertRedirect("/auth/login")
	visitor.Get(form).AssertNotFound()
	visitor.PostJSON(publish, labels).AssertRedirect("/auth/login")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(visitor.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := visitor.ActingAs(&admin)
	auth.Get(inbox).AssertInertia("forms/contact").AssertProp("revision.version", 0).AssertPropMissing("inquiries.0")
	auth.PostJSON(publish, map[string]string{"emailLabel": "Email"}).AssertStatus(422)
	auth.PostJSON(publish, labels).AssertCreated()
	visitor.Get(form).AssertOK().AssertJSONPath("version", 1).AssertJSONPath("messageLabel", "Question").AssertJSONMissingPath("inquiries")
	body := map[string]string{
		"version": "1",
		"key":     "1234567890abcdef1234567890abcdef",
		"email":   "reader@example.com",
		"message": "Private question",
	}
	for key, value := range map[string]string{"recipient": "other@example.com", "file": "untrusted", "message": "  ", "email": "invalid", "key": "short"} {
		old, exists := body[key]
		body[key] = value
		visitor.PostJSON(submit, body).AssertStatus(422)
		if exists {
			body[key] = old
		} else {
			delete(body, key)
		}
	}
	visitor.AssertDatabaseCount("contact_inquiries", 0)
	for range 2 {
		visitor.PostJSON(submit, body).AssertNoContent().AssertHeader("Cache-Control", "no-store")
	}
	body["message"] = "Changed question"
	visitor.PostJSON(submit, body).AssertStatus(409)
	labels["messageLabel"] = "Your message"
	auth.PostJSON(publish, labels).AssertCreated()
	visitor.Get(form).AssertJSONPath("version", 2).AssertJSONPath("messageLabel", "Your message").AssertJSONMissingPath("email")
	body["key"] = "abcdef1234567890abcdef1234567890"
	visitor.PostJSON(submit, body).AssertStatus(409)
	visitor.AssertDatabaseCount("contact_inquiries", 1)
	visitor.AssertDatabaseHas("contact_inquiries", db.Values{"form_version": 1, "message": "Private question", "status": "new"})
	visitor.AssertDatabaseHas("contact_form_revisions", db.Values{"version": 1, "message_label": "Question"})
	body["version"] = "2"
	visitor.PostJSON(submit, body).AssertNoContent()
	visitor.AssertDatabaseCount("contact_inquiries", 2)
	visitor.AssertDatabaseCount("documents", 0)
	auth.Get(inbox).AssertOK().AssertHeader("Cache-Control", "no-store").AssertInertia("forms/contact").
		AssertProp("revision.version", 2).AssertProp("inquiries.0.message", "Changed question").
		AssertProp("inquiries.0.messageLabel", "Your message").AssertProp("inquiries.1.messageLabel", "Question").
		AssertProp("inquiries.1.email", "reader@example.com").AssertPropMissing("inquiries.0.key")
	auth.Get(inbox + "?page=2").AssertPropMissing("inquiries.0")
	visitor.Get(inbox).AssertRedirect("/auth/login")
	auth.WithHeader("X-Inertia", "true").PostJSON(publish, map[string]string{"emailLabel": "Email", "messageLabel": "Notes"}).AssertRedirect(inbox)
	visitor.Get("/contact").AssertOK().AssertInertia("public/contact").AssertProp("revision.version", 3).
		AssertProp("revision.messageLabel", "Notes").AssertPropMissing("inquiries").AssertPropMissing("revision.email")
}
