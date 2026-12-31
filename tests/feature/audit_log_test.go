package feature_test

import (
	"encoding/csv"
	"net/url"
	"strings"
	"testing"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func TestAuditLogSearchMultiPartCSVExportAndIndependentRetention(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Audit Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	// Non-admin / anonymous denied on audit export.
	client.Get("/dashboard/audit/export.csv").AssertRedirect("/auth/login")

	// Record 5 audit entries across distinct timestamps including delimiters, quotes, and CSV formula payloads.
	base := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	client.TravelTo(base)
	_, _ = auditactions.Record(client.Context(), "entry.publish", "alice@example.com", "document", "doc-1", map[string]any{"note": "alpha, \"quoted\""})
	client.TravelTo(base.Add(1 * time.Minute))
	_, _ = auditactions.Record(client.Context(), "entry.publish", "alice@example.com", "document", "doc-2", map[string]any{"formula": "=SUM(A1:A5)"})
	client.TravelTo(base.Add(2 * time.Minute))
	_, _ = auditactions.Record(client.Context(), "entry.publish", "alice@example.com", "document", "doc-3", map[string]any{"note": "third"})
	client.TravelTo(base.Add(3 * time.Minute))
	_, _ = auditactions.Record(client.Context(), "token.rotate", "bob@example.com", "token", "tok-1", map[string]any{"reason": "scheduled"})
	client.TravelTo(base.Add(4 * time.Minute))
	_, _ = auditactions.Record(client.Context(), "entry.publish", "alice@example.com", "document", "=CMD|'/C calc'!A0", map[string]any{"note": "fourth"})

	// Export multi-part CSV for actor=alice@example.com&event=entry.publish with limit=2.
	part1 := client.ActingAs(&admin).Get("/dashboard/audit/export.csv?actor=alice@example.com&event=entry.publish&limit=2").AssertOK()
	cutoff := part1.Header.Get("X-Audit-Cutoff")
	nextCursor := part1.Header.Get("X-Audit-Next-Cursor")
	if cutoff == "" || nextCursor == "" || part1.Header.Get("X-Audit-Done") != "false" {
		t.Fatalf("expected continuation cursor on part 1, headers=%v", part1.Header)
	}

	// Insert a new audit event AFTER the cutoff; stable cutoff prevents it from appearing in part 2!
	client.TravelTo(base.Add(10 * time.Minute))
	_, _ = auditactions.Record(client.Context(), "entry.publish", "alice@example.com", "document", "doc-after-cutoff", nil)

	part2 := client.ActingAs(&admin).Get("/dashboard/audit/export.csv?actor=alice@example.com&event=entry.publish&limit=2&cursor=" + url.QueryEscape(nextCursor)).AssertOK()
	if part2.Header.Get("X-Audit-Done") != "true" || part2.Header.Get("X-Audit-Next-Cursor") != "" {
		t.Fatalf("expected terminal part 2, headers=%v", part2.Header)
	}

	// Parse both CSV parts: 4 unique alice rows, zero duplicates, formula neutralized, post-cutoff excluded.
	seenIDs := map[string]bool{}
	formulaNeutralized := false
	for _, body := range []string{part1.Body, part2.Body} {
		rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
		if err != nil {
			t.Fatalf("parse csv: %v", err)
		}
		for _, row := range rows[1:] {
			if seenIDs[row[0]] {
				t.Fatalf("duplicate audit row %s across CSV parts", row[0])
			}
			seenIDs[row[0]] = true
			if row[5] == "doc-after-cutoff" {
				t.Fatal("post-cutoff event leaked into continuation part")
			}
			if strings.HasPrefix(row[5], "'=CMD") {
				formulaNeutralized = true
			}
		}
	}
	if len(seenIDs) != 4 {
		t.Fatalf("expected 4 unique alice publish audit rows across 2 parts, got %d", len(seenIDs))
	}
	if !formulaNeutralized {
		t.Fatal("expected leading formula character to be neutralized with leading single quote")
	}

	// Invalid continuation cursor rejected cleanly with 422.
	client.ActingAs(&admin).Get("/dashboard/audit/export.csv?cursor=not-valid-base64!!!").AssertInvalid("cursor")

	// Independent retention pruning removes old audit entries without touching recent entries or content_revisions.
	client.TravelTo(base.Add(44 * 24 * time.Hour))
	_, _ = auditactions.Record(client.Context(), "entry.publish", "alice@example.com", "document", "recent-doc", nil)
	client.TravelTo(base.Add(45 * 24 * time.Hour))
	pruneResp := client.ActingAs(&admin).PostJSON("/dashboard/audit/prune", map[string]any{"retentionDays": 30}).AssertOK()
	if !strings.Contains(pruneResp.Body, `"deleted":6`) {
		t.Fatalf("expected 6 old audit rows pruned, got %s", pruneResp.Body)
	}
	client.AssertDatabaseCount("cms_audit_logs", 1)
}
