package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestAuditSearchAndExportAccessAndRedaction(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Audit Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	adminBrowser := client.ActingAs(&admin)
	adminBrowser.Post("/dashboard/users", url.Values{"name": {"Writer"}, "email": {"writer@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	writerBrowser := client.NewBrowser()
	writerBrowser.Post("/auth/login", url.Values{"email": {"writer@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	guest := client.NewBrowser()

	entry, err := auditactions.Record(client.Context(), "security.test", "audit-actor", "document", "audit-resource", map[string]any{
		"note": "safe-audit-marker", "password": "secret-password-marker",
		"nested": map[string]any{"access_token": "secret-token-marker", "note": "safe-nested-marker"},
		"items":  []map[string]string{{"api_key": "secret-array-marker", "note": "safe-array-marker"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var stored struct {
		Details string `db:"details_json"`
	}
	stored, err = db.Table("cms_audit_logs").Select("details_json").WhereEq("id", entry.ID).First[struct {
		Details string `db:"details_json"`
	}](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	returned, err := json.Marshal(entry.Details)
	if err != nil {
		t.Fatal(err)
	}
	for _, details := range []string{stored.Details, string(returned)} {
		for _, safe := range []string{"safe-audit-marker", "safe-nested-marker", "safe-array-marker"} {
			if !strings.Contains(details, safe) {
				t.Errorf("record details missing %q", safe)
			}
		}
		for _, secret := range []string{"secret-password-marker", "secret-token-marker", "secret-array-marker"} {
			if strings.Contains(details, secret) {
				t.Errorf("record details expose %q", secret)
			}
		}
	}
	legacy := `{"note":"safe-legacy-marker","items":[{"note":"safe-legacy-array-marker","Access_Token":"secret-legacy-marker"}]}`
	if err := db.Table("cms_audit_logs").Insert(client.Context(), db.Values{
		"id": "legacy-audit", "event": "security.test", "actor": "audit-actor",
		"resource_type": "document", "resource_id": "audit-resource",
		"details_json": legacy, "created_at": time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	for _, scenario := range []struct {
		name string
		path string
		json bool
	}{
		{"search page", "/dashboard/audit?event=security.test", false},
		{"search JSON", "/dashboard/audit?event=security.test", true},
		{"CSV export", "/dashboard/audit/export.csv?event=security.test", false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			path := scenario.path
			guest.Get(path).AssertRedirect("/auth/login")
			denied := writerBrowser.Get(path)
			if denied.Status != http.StatusForbidden {
				t.Errorf("member status = %d, want 403", denied.Status)
			}
			for _, marker := range []string{"safe-audit-marker", "secret-password-marker", "secret-token-marker"} {
				if strings.Contains(denied.Body, marker) {
					t.Errorf("denied response contains %q", marker)
				}
			}

			var response *webtest.Response
			if scenario.json {
				response = adminBrowser.GetJSON(path)
			} else {
				response = adminBrowser.Get(path)
			}
			if response.Status != http.StatusOK {
				t.Fatalf("admin status = %d, want 200", response.Status)
			}
			for _, safe := range []string{"safe-audit-marker", "safe-nested-marker", "safe-array-marker", "safe-legacy-marker", "safe-legacy-array-marker"} {
				if !strings.Contains(response.Body, safe) {
					t.Errorf("admin response missing %q", safe)
				}
			}
			for _, secret := range []string{"secret-password-marker", "secret-token-marker", "secret-array-marker", "secret-legacy-marker"} {
				if strings.Contains(response.Body, secret) {
					t.Errorf("admin response exposes %q", secret)
				}
			}
		})
	}
}
