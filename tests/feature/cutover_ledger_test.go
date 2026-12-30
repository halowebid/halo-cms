package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"testing"

	"go.laravel.com/laraveltest"
)

func checkRehearsalLedger(t *testing.T, admin, visitor *laraveltest.Client, drill string, pt models.PostType) {
	t.Helper()
	ledger := drill + "/ledger"
	admin.Get(ledger).AssertOK().AssertJSONCount("inquiries", 0).AssertJSONCount("revisions", 0)
	admin.PostJSON("/dashboard/forms/contact/revisions", map[string]string{"emailLabel": "Email", "messageLabel": "Message"}).AssertCreated()
	inquiry := map[string]string{"version": "1", "key": "1234567890abcdef1234567890abcde1", "email": "private@example.com", "message": "Preserve after rollback"}
	for range 2 {
		visitor.PostJSON("/forms/contact/inquiries", inquiry).AssertStatus(204)
	}
	visitor.Get(ledger).AssertRedirect("/auth/login")

	ids := map[string]string{}
	for _, field := range pt.Fields {
		ids[field.Key] = field.ID
	}
	values, err := json.Marshal(map[string]string{ids["title"]: "New editorial draft", ids["slug"]: "new-editorial-draft"})
	if err != nil {
		t.Fatal(err)
	}
	admin.Post("/dashboard/content/"+pt.ID, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"cutover-editorial"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	visitor.Get("/content/post/new-editorial-draft").AssertNotFound()
	var revisionID string
	var digest string
	admin.Get(ledger).AssertOK().AssertJSONCount("inquiries", 1).AssertJSONCount("revisions", 1).AssertJSONPathWhere("revisions.0", func(id string) bool { revisionID = id; return id != "" }).AssertDontSee("New editorial draft").AssertDontSee(inquiry["email"]).AssertDontSee(inquiry["message"]).AssertJSONPathWhere("ledgerId", func(id string) bool { digest = id; return len(id) == 64 })
	stop := drill + "/pause"
	admin.PostJSON(stop, map[string]string{"ledgerId": "wrong"}).AssertStatus(409)
	admin.PostJSON(stop, map[string]string{"ledgerId": digest}).AssertOK().AssertJSONPath("state", "paused")
	path, _, _ := strings.Cut(drill, "/rehearsals/")
	admin.Post(path+"/run", previewApproval(t, admin, path)).AssertInvalid("form")
	// A late submission must be reviewed before the old origin resumes writes.
	inquiry["key"] = "1234567890abcdef1234567890abcde2"
	visitor.PostJSON("/forms/contact/inquiries", inquiry).AssertStatus(204)
	closeDrill := drill + "/close"
	confirmation := map[string]string{"ledgerId": digest, "fallbackCheck": "fixture-old-origin-ok", "reconciliationRef": "fixture-reconciled"}
	admin.PostJSON(closeDrill, confirmation).AssertStatus(409)
	admin.Get(ledger).AssertJSONCount("inquiries", 2).AssertJSONPathWhere("ledgerId", func(id string) bool { confirmation["ledgerId"] = id; return id != digest })
	admin.PostJSON(closeDrill, confirmation).AssertOK().AssertJSONPath("state", "closed")
	admin.PostJSON(closeDrill, confirmation).AssertOK().AssertJSONPath("state", "closed")
	confirmation["fallbackCheck"] = "changed-reference"
	admin.PostJSON(closeDrill, confirmation).AssertStatus(409)
	admin.AssertDatabaseCount("wp_cutover_ledgers", 2)
	admin.AssertDatabaseCount("contact_inquiries", 2)
	admin.AssertDatabaseHas("document_variants", db.Values{"draft_id": revisionID, "published_id": ""})
	visitor.Get("/content/post/new-editorial-draft").AssertNotFound()
	inquiry["key"] = "1234567890abcdef1234567890abcde3"
	visitor.PostJSON("/forms/contact/inquiries", inquiry).AssertStatus(204)
	admin.Get(ledger).AssertJSONCount("inquiries", 2).AssertJSONPath("ledgerId", confirmation["ledgerId"])
}
