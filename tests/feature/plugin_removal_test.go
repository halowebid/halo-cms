package feature_test

import (
	"net/http"
	"testing"

	pluginactions "github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

func TestRemovingPluginRemovesAdminExtensions(t *testing.T) {
	client, admin, user := setupDeliveryEnv(t)
	ctx := client.Context()
	manifest := models.PluginManifest{
		ManifestVersion: 1, ID: "editorial-tools", Name: "Editorial tools", Version: "1.0.0", SDK: "^1.0.0",
		Contributes: models.PluginContributions{
			AdminMenuItems: []models.PluginAdminMenuItem{{
				ID: "editorial-menu", Label: "Editorial tools menu", Path: "/dashboard/plugins/editorial-tools",
				RequiredPermission: "manage_content",
			}},
			DocumentActions: []models.PluginDocumentAction{{
				ID: "editorial-action", Label: "Editorial action", Handler: "handleAction", RequiredPermission: "admin",
			}},
		},
	}
	if _, err := pluginactions.Register(ctx, manifest, t.TempDir(), "staff:"+user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pluginactions.SetEnabled(ctx, manifest.ID, true, false, false); err != nil {
		t.Fatal(err)
	}

	extensions := "/dashboard/plugins/extensions?locale=en"
	action := "/dashboard/plugins/editorial-tools/actions/editorial-action"
	admin.Get(extensions).AssertOK().AssertSee("Editorial tools menu").AssertSee("editorial-action")
	admin.Post(action, nil).AssertOK()
	admin.WithoutRedirects().Delete("/dashboard/plugins/editorial-tools").AssertStatus(http.StatusSeeOther)
	client.AssertDatabaseMissing("cms_plugins", db.Values{"id": manifest.ID})
	admin.Get(extensions).AssertOK().AssertDontSee("Editorial tools menu").AssertDontSee("editorial-action")
	admin.Post(action, nil).AssertStatus(http.StatusNotFound)
}
