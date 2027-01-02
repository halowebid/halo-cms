package feature_test

import (
	"net/url"
	"strings"
	"testing"

	pluginactions "github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func TestIndependentAdminPermissionsU17(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{"setup_token": {setupToken}, "mode": {"on"}, "name": {"Admin"}, "email": {"admin@example.com"}, "password": {password}, "password_confirmation": {password}, "site_name": {"Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"}}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post("/dashboard/users", url.Values{"name": {"Staff"}, "email": {"staff@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	staff, err := model.Query[models.User]().WhereEq("email", "staff@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	browser := client.NewBrowser()
	browser.Post("/auth/login", url.Values{"email": {"staff@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	browser = browser.WithoutRedirects()

	for _, id := range []string{"u17-update", "u17-delete"} {
		_, err := pluginactions.Register(client.Context(), models.PluginManifest{ManifestVersion: 1, ID: id, Name: id, Version: "1.0.0", SDK: "^1.0.0"}, "", "admin")
		if err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		permission string
		method     string
		path       string
		status     int
	}{
		{"settings.read", "GET", "/dashboard/settings", 200},
		{"settings.update", "POST", "/dashboard/settings", 303},
		{"plugins.read", "GET", "/dashboard/plugins", 200},
		{"plugins.create", "POST", "/dashboard/plugins", 303},
		{"plugins.update", "PATCH", "/dashboard/plugins/u17-update", 303},
		{"plugins.delete", "DELETE", "/dashboard/plugins/u17-delete", 303},
	}
	for _, tc := range cases {
		t.Run(tc.permission, func(t *testing.T) {
			role, err := models.CreateRole(client.Context(), models.Role{Key: strings.ReplaceAll(tc.permission, ".", "_"), Name: tc.permission, AdminPermissions: []string{tc.permission}})
			if err != nil {
				t.Fatal(err)
			}
			assignment, err := models.AssignRole(client.Context(), staff.ID, role.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := models.RevokeRoleAssignment(client.Context(), assignment); err != nil {
					t.Fatal(err)
				}
			}()
			values := url.Values{"site_name": {"Updated"}, "site_language": {"en"}, "site_timezone": {"UTC"}, "enabled": {"true"}, "manifestJson": {`{"manifestVersion":1,"id":"u17-test","name":"U17 test","version":"1.0.0","sdk":"^1.0.0"}`}}
			switch tc.method {
			case "GET":
				browser.Get(tc.path).AssertStatus(tc.status)
			case "POST":
				browser.Post(tc.path, values).AssertStatus(tc.status)
			case "PATCH":
				browser.Patch(tc.path, values).AssertStatus(tc.status)
			case "DELETE":
				browser.Delete(tc.path).AssertStatus(tc.status)
			}
			switch tc.permission {
			case "settings.update":
				client.AssertDatabaseHas("cms_installation", db.Values{"site_settings": `{"name":"Updated","language":"en","timezone":"UTC"}`})
			case "plugins.create":
				client.AssertDatabaseHas("cms_plugins", db.Values{"id": "u17-test"})
			case "plugins.update":
				client.AssertDatabaseHas("cms_plugins", db.Values{"id": "u17-update", "enabled": true})
			case "plugins.delete":
				client.AssertDatabaseMissing("cms_plugins", db.Values{"id": "u17-delete"})
			}
			if tc.permission != "settings.read" {
				browser.Get("/dashboard/settings").AssertStatus(403)
			}
			if tc.permission != "plugins.read" {
				browser.Get("/dashboard/plugins").AssertStatus(403)
			}
			if tc.permission != "settings.update" {
				browser.Post("/dashboard/settings", values).AssertStatus(403)
			}
			if tc.permission != "plugins.create" {
				browser.Post("/dashboard/plugins", values).AssertStatus(403)
			}
			if tc.permission != "plugins.update" {
				browser.Patch("/dashboard/plugins/missing", values).AssertStatus(403)
			}
			if tc.permission != "plugins.delete" {
				browser.Delete("/dashboard/plugins/missing").AssertStatus(403)
			}
			browser.Post("/dashboard/plugins/missing/capabilities", values).AssertStatus(403)
		})
	}
}
