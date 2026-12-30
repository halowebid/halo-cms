package feature_test

import (
	"encoding/base64"
	"image/color"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
)

func TestPrivateContactAttachment(t *testing.T) {
	visitor, admin := contactClients(t)
	const inbox = "/dashboard/forms/contact"
	const publish = inbox + "/revisions"
	const submit = "/forms/contact/inquiries"
	labels := map[string]string{"emailLabel": "Email", "messageLabel": "Question"}
	admin.PostJSON(publish, labels).AssertCreated()
	png := tinyPNG(t, 4, 3, color.RGBA{R: 10, A: 255})
	image := base64.StdEncoding.EncodeToString(png)
	body := map[string]string{"version": "1", "key": "1234567890abcdef1234567890abcdef", "email": "reader@example.com", "message": "Question", "attachment": image}
	visitor.PostJSON(submit, body).AssertStatus(422)
	labels["attachments"] = "png"
	admin.PostJSON(publish, labels).AssertCreated()
	visitor.Get("/contact").AssertProp("revision.attachments", "png")
	body["version"] = "2"
	for _, bad := range []string{"not base64", base64.StdEncoding.EncodeToString([]byte("<svg/>")), base64.StdEncoding.EncodeToString(png[:32]), strings.Repeat("A", 180000)} {
		body["attachment"] = bad
		visitor.PostJSON(submit, body).AssertStatus(422)
	}
	admin.AssertDatabaseCount("contact_inquiries", 0)
	body["attachment"] = image
	for range 2 {
		visitor.PostJSON(submit, body).AssertNoContent()
	}
	delete(body, "attachment")
	visitor.PostJSON(submit, body).AssertStatus(409)
	admin.AssertDatabaseCount("contact_inquiries", 1)
	admin.AssertDatabaseCount("media_assets", 0)
	type record struct {
		ID string `db:"id"`
	}
	row, err := db.Table("contact_inquiries").Select("id").First[record](admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := inbox + "/inquiries/" + row.ID
	download := path + "/attachment"
	visitor.Get(download).AssertRedirect("/auth/login")
	admin.Get(inbox).AssertProp("inquiries.0.hasAttachment", true).AssertPropMissing("inquiries.0.attachment")
	admin.Post(path+"/export.json", nil).AssertJSONMissingPath("attachment")
	admin.Get(download).AssertOK().AssertDownload("inquiry.png").AssertHeader("Cache-Control", "no-store").AssertHeader("Content-Type", "image/png").AssertSee("PNG")
	admin.Post(path+"/status", url.Values{"status": {"in_trash"}}).AssertRedirect(inbox)
	admin.Travel(31 * 24 * time.Hour)
	admin.Post(path+"/expiry", url.Values{"confirm": {"delete"}}).AssertRedirect(inbox)
	admin.Get(download).AssertNotFound()
}
