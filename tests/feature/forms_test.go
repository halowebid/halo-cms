package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func contactClients(t *testing.T) (*laraveltest.Client, *laraveltest.Client) {
	t.Helper()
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
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(visitor.Context())
	if err != nil {
		t.Fatal(err)
	}
	return visitor, visitor.ActingAs(&admin)
}

func TestPrivateContactInquiries(t *testing.T) {
	visitor, auth := contactClients(t)
	const publish = "/dashboard/forms/contact/revisions"
	const form = "/forms/contact"
	const submit = form + "/inquiries"
	labels := map[string]string{"emailLabel": "Reply address", "messageLabel": "Question"}
	const inbox = "/dashboard/forms/contact"
	visitor.Get("/contact").AssertNotFound()
	visitor.Get(inbox).AssertRedirect("/auth/login")
	visitor.Get(form).AssertNotFound()
	visitor.PostJSON(publish, labels).AssertRedirect("/auth/login")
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

func TestContactReviewExportAndRetention(t *testing.T) {
	visitor, admin := contactClients(t)
	const inbox = "/dashboard/forms/contact"
	admin.PostJSON(inbox+"/revisions", map[string]string{"emailLabel": "Email", "messageLabel": "Original question"}).AssertCreated()
	visitor.PostJSON("/forms/contact/inquiries", map[string]string{"version": "1", "key": "1234567890abcdef1234567890abcdef", "email": "reader@example.com", "message": "=private"}).AssertNoContent()
	admin.PostJSON(inbox+"/revisions", map[string]string{"emailLabel": "Reply to", "messageLabel": "Message"}).AssertCreated()
	type inquiryID struct {
		ID string `db:"id"`
	}
	row, err := db.Table("contact_inquiries").Select("id").First[inquiryID](admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := inbox + "/inquiries/" + row.ID
	export := path + "/export.json"
	confirm := url.Values{"confirm": {"delete"}}
	const password = "fixture staff password"
	admin.Post("/dashboard/users", url.Values{
		"name": {"Writer"}, "email": {"writer@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	signInStaff := func() *laraveltest.Client {
		t.Helper()
		staff := visitor.NewBrowser()
		staff.Post("/auth/login", url.Values{
			"email": {"writer@example.com"}, "password": {password},
		}).AssertRedirect("/dashboard")
		return staff
	}
	staff := signInStaff()
	staff.Get(inbox).AssertForbidden()
	staff.PostJSON(inbox+"/revisions", map[string]string{"emailLabel": "Email", "messageLabel": "Other"}).AssertForbidden()
	staff.Post(path+"/status", url.Values{"status": {"spam"}}).AssertForbidden()
	staff.Post(export, nil).AssertForbidden()
	admin.AssertDatabaseCount("contact_form_revisions", 2)
	admin.AssertDatabaseHas("contact_inquiries", db.Values{"id": row.ID, "status": "new"})
	visitor.Post(export, nil).AssertRedirect("/auth/login")
	visitor.Post(path+"/status", url.Values{"status": {"spam"}}).AssertRedirect("/auth/login")
	admin.Post(inbox+"/inquiries/unknown/export.json", nil).AssertNotFound()
	admin.AssertDatabaseCount("contact_inquiry_exports", 0)
	admin.Get(export).AssertStatus(405)
	admin.Post(export, nil).AssertOK().AssertHeader("Cache-Control", "no-store").AssertHeader("Content-Disposition", `attachment; filename="contact-inquiry.json"`).AssertJSONPath("messageLabel", "Original question").AssertJSONPath("message", "=private").AssertJSONMissingPath("submission_key")
	admin.AssertDatabaseCount("contact_inquiry_exports", 1)
	admin.AssertDatabaseHas("contact_inquiry_exports", db.Values{"inquiry_id": row.ID})
	admin.Post(path+"/status", url.Values{"status": {"deleted"}}).AssertInvalid("status")
	admin.AssertDatabaseCount("contact_inquiry_exports", 1)
	change := func(status string) {
		t.Helper()
		admin.Post(path+"/status", url.Values{"status": {status}}).AssertRedirect(inbox)
		admin.Get(inbox).AssertProp("inquiries.0.status", status)
	}
	change("resolved")
	admin.Travel(31 * 24 * time.Hour)
	admin.Post(path+"/expiry", confirm).AssertStatus(409)
	change("spam")
	change("in_trash")
	admin.Travel(29 * 24 * time.Hour)
	admin.Get(inbox).AssertProp("inquiries.0.canExpire", false)
	admin.Post(path+"/expiry", confirm).AssertStatus(409)
	change("new")
	change("in_trash")
	admin.Travel(24 * time.Hour)
	admin.Post(path+"/expiry", confirm).AssertStatus(409)
	admin.Travel(29 * 24 * time.Hour)
	admin.Get(inbox).AssertProp("inquiries.0.canExpire", true)
	admin.Post(path+"/expiry", nil).AssertInvalid("confirm")
	signInStaff().Post(path+"/expiry", confirm).AssertForbidden()
	visitor.Post(path+"/expiry", confirm).AssertRedirect("/auth/login")
	admin.AssertDatabaseCount("contact_inquiries", 1)
	admin.Post(path+"/expiry", confirm).AssertRedirect(inbox)
	admin.AssertDatabaseCount("contact_inquiries", 0)
	admin.AssertDatabaseCount("contact_inquiry_exports", 1)
	admin.Post(export, nil).AssertNotFound()
	admin.AssertDatabaseCount("contact_inquiry_exports", 1)
}

func TestWordPressContactFormRevisions(t *testing.T) {
	visitor, admin := contactClients(t)
	const publish = "/dashboard/forms/contact/revisions"
	const submit = "/forms/contact/inquiries"
	const cf7 = `{"plugin":"contact-form-7","form_id":7,"mode":"preview","review_delivery":true,"fields":[{"key":"your-email","kind":"email","required":true},{"key":"message","kind":"textarea","required":false}]}`
	const gravity = `{"plugin":"gravityform","form_id":8,"mode":"preview","review_delivery":true,"fields":[{"key":"1","kind":"text","required":true},{"key":"2","kind":"step","show_if":{"key":"1","equals":"yes"}},{"key":"3","kind":"email","required":true}]}`
	labels := map[string]string{"emailLabel": "Reply address", "messageLabel": "Request a reply?", "wordpressPreview": cf7}
	visitor.PostJSON(publish, labels).AssertRedirect("/auth/login")
	for _, bad := range []string{`{`, cf7 + cf7, strings.Replace(cf7, `"textarea"`, `"file"`, 1), strings.Replace(cf7, `"mode"`, `"recipient"`, 1), strings.Replace(gravity, `"key":"1","equals"`, `"key":"3","equals"`, 1), strings.Replace(gravity, `"key":"3"`, `"key":"1"`, 1), strings.Replace(gravity, `"required":true`, `"required":false`, 1)} {
		labels["wordpressPreview"] = bad
		admin.PostJSON(publish, labels).AssertStatus(422)
	}
	admin.AssertDatabaseCount("contact_form_revisions", 0)
	labels["wordpressPreview"] = cf7
	admin.PostJSON(publish, labels).AssertCreated().AssertJSONPath("messageOptional", true)
	body := map[string]string{"version": "1", "key": "1234567890abcdef1234567890abcdef", "email": "reader@example.com"}
	visitor.PostJSON(submit, body).AssertNoContent()
	labels["wordpressPreview"] = gravity
	admin.PostJSON(publish, labels).AssertCreated()
	visitor.Get("/contact").AssertProp("revision.emailWhenMessage", "yes")
	visitor.PostJSON(submit, body).AssertStatus(409)
	body["version"] = "2"
	body["message"] = "no"
	visitor.PostJSON(submit, body).AssertStatus(422)
	delete(body, "email")
	visitor.PostJSON(submit, body).AssertNoContent()
	body["key"] = "abcdef1234567890abcdef1234567890"
	body["message"] = "yes"
	visitor.PostJSON(submit, body).AssertStatus(422)
	body["email"] = "invalid"
	visitor.PostJSON(submit, body).AssertStatus(422)
	body["email"] = "reader@example.com"
	visitor.PostJSON(submit, body).AssertNoContent()
	visitor.AssertDatabaseCount("contact_inquiries", 3)
	delete(labels, "wordpressPreview")
	admin.PostJSON(publish, labels).AssertCreated().AssertJSONPath("emailWhenMessage", "yes")
	labels["wordpressPreview"] = strings.Replace(gravity, `"email","required":true`, `"email","required":false`, 1)
	admin.PostJSON(publish, labels).AssertCreated().AssertJSONPath("emailOptional", true)
	body["version"] = "4"
	delete(body, "email")
	visitor.PostJSON(submit, body).AssertNoContent()
}
