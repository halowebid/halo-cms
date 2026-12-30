package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
)

func checkRehearsalLedger(t *testing.T, admin, visitor *laraveltest.Client, drill string) {
	t.Helper()
	ledger := drill + "/ledger"
	admin.Get(ledger).AssertOK().AssertJSONCount("inquiries", 0).AssertJSONCount("revisions", 0)
	admin.PostJSON("/dashboard/forms/contact/revisions", map[string]string{"emailLabel": "Email", "messageLabel": "Message"}).AssertCreated()
	inquiry := map[string]string{"version": "1", "key": "1234567890abcdef1234567890abcde1", "email": "private@example.com", "message": "Preserve after rollback"}
	for range 2 {
		visitor.PostJSON("/forms/contact/inquiries", inquiry).AssertStatus(204)
	}
	visitor.Get(ledger).AssertRedirect("/auth/login")

	admin.Get(ledger).AssertOK().AssertJSONCount("inquiries", 1).AssertJSONCount("revisions", 0).AssertDontSee(inquiry["email"]).AssertDontSee(inquiry["message"]).AssertJSONPathWhere("ledgerId", func(id string) bool { return len(id) == 64 })
}
