package feature_test

import (
	"net/url"
	"testing"

	pluginactions "github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

func TestPluginWorkerActivationRequiresInstallationAdmin(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Staff"}, "email": {"worker-staff@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	staff, err := model.Query[models.User]().WhereEq("email", "worker-staff@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	role, err := models.CreateRole(client.Context(), models.Role{Key: "plugin_updater", Name: "Plugin updater", AdminPermissions: []string{"plugins.update"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), staff.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	_, err = pluginactions.Register(client.Context(), models.PluginManifest{
		ManifestVersion: 1, ID: "worker-plugin", Name: "Worker plugin", Version: "1.0.0", SDK: "^1.0.0",
		Entries: models.PluginEntries{Server: "server.mjs"}, Capabilities: []string{"outbound.http"},
	}, "", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pluginactions.ApproveCapabilities(client.Context(), "worker-plugin", []string{"outbound.http"}); err != nil {
		t.Fatal(err)
	}
	path := "/dashboard/plugins/worker-plugin"
	staffBrowser := client.NewBrowser()
	staffBrowser.Post("/auth/login", url.Values{"email": {"worker-staff@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	staffBrowser = staffBrowser.WithoutRedirects()

	staffBrowser.Patch(path, url.Values{"enabled": {"true"}, "serverWorkerEnabled": {"true"}}).AssertStatus(403)
	staffBrowser.PatchJSON(path, map[string]bool{"enabled": true, "serverWorkerEnabled": true}).AssertStatus(403)
	client.AssertDatabaseHas("cms_plugins", db.Values{"id": "worker-plugin", "enabled": false, "server_worker_enabled": false})

	staffBrowser.Patch(path, url.Values{"enabled": {"true"}}).AssertStatus(303)
	client.AssertDatabaseHas("cms_plugins", db.Values{"id": "worker-plugin", "enabled": true, "server_worker_enabled": false})
	staffBrowser.Patch(path, url.Values{"enabled": {"true"}, "serverWorkerEnabled": {"true"}}).AssertStatus(403)
	client.AssertDatabaseHas("cms_plugins", db.Values{"id": "worker-plugin", "enabled": true, "server_worker_enabled": false})

	admin.PatchJSON(path, map[string]bool{"enabled": true, "serverWorkerEnabled": true}).AssertStatus(200)
	client.AssertDatabaseHas("cms_plugins", db.Values{"id": "worker-plugin", "enabled": true, "server_worker_enabled": true})
	staffBrowser.Patch(path, url.Values{"enabled": {"false"}, "serverWorkerEnabled": {"true"}}).AssertStatus(303)
	client.AssertDatabaseHas("cms_plugins", db.Values{"id": "worker-plugin", "enabled": false, "server_worker_enabled": false})
	client.NewBrowser().WithoutRedirects().Patch(path, url.Values{"enabled": {"true"}, "serverWorkerEnabled": {"true"}}).AssertStatus(302)
}
