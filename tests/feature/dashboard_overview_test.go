package feature_test

import (
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func TestDashboardOverviewCountsAndRecent(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, item := range []struct{ id, status, active string }{{"active", "active", "rev"}, {"inactive", "draft", "other"}, {"unactivated", "active", ""}} {
		if err := db.Table("post_types").Insert(ctx, db.Values{"id": item.id, "type_key": item.id, "kind": "collection", "status": item.status, "candidate_id": item.active, "active_id": item.active, "created_at": now, "updated_at": now}); err != nil {
			t.Fatal(err)
		}
		if item.active != "" {
			if err := db.Table("type_revisions").Insert(ctx, db.Values{"id": item.active, "type_id": item.id, "base_id": "", "definition": `{"plural":"Active labels"}`, "fingerprint": "x", "actor": "test", "created_at": now}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 0; i < 8; i++ {
		id := fmt.Sprintf("entry%d", i)
		typ, status := "active", "draft"
		if i == 6 {
			status = "in_trash"
		}
		if i == 7 {
			typ = "inactive"
		}
		if err := db.Table("documents").Insert(ctx, db.Values{"id": id, "type_id": typ, "slot": id, "title": id, "status": status, "creator": "test", "created_at": now, "updated_at": now}); err != nil {
			t.Fatal(err)
		}
	}
	client.Get("/dashboard").AssertOK().AssertProp("overview.activeTypes", 1).AssertProp("overview.drafts", 6).AssertProp("overview.trashed", 1).AssertProp("overview.recent.0.id", "entry0").AssertProp("overview.recent.0.typeId", "active").AssertProp("overview.recent.0.title", "entry0").AssertProp("overview.recent.0.plural", "Active labels").AssertProp("overview.recent.4.id", "entry4").AssertPropMissing("overview.recent.5")
}

func TestDashboardOverviewRequiresAdmin(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{"setup_token": {setupToken}, "mode": {"on"}, "name": {"Admin"}, "email": {"admin@example.com"}, "password": {password}, "password_confirmation": {password}, "site_name": {"Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"}}).AssertRedirect("/setup/complete")
	client.Get("/dashboard").AssertRedirect("/auth/login")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Get("/dashboard").AssertOK().AssertProp("overview.activeTypes", 0)
	client.ActingAs(&admin).Post("/dashboard/users", url.Values{"name": {"Member"}, "email": {"member@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	member := client.NewBrowser()
	member.Post("/auth/login", url.Values{"email": {"member@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	member.Get("/dashboard").AssertOK().AssertPropMissing("overview").AssertPropMissing("contentNavigation")
}
