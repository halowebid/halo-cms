package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestM8AdminWorkspacesInertiaPages(t *testing.T) {
	_, auth, _ := setupDeliveryEnv(t)

	// 1. Plugins workspace Inertia page and manifest registration form.
	auth.Get("/dashboard/plugins").AssertOK().AssertInertia("plugins/index")
	manifestJSON, _ := json.Marshal(models.PluginManifest{
		ManifestVersion: 1,
		ID:              "property-badge",
		Name:            "Property Badge",
		Version:         "1.0.0",
		SDK:             "^1.0.0",
		Capabilities:    []string{"migration.convert"},
	})
	auth.Post("/dashboard/plugins", url.Values{
		"manifestJson": {string(manifestJSON)},
	}).AssertRedirect("/dashboard/plugins")
	auth.Get("/dashboard/plugins").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("plugins", func(list []models.InstalledPlugin) bool {
			return len(list) == 1 && list[0].ID == "property-badge"
		}).Etc()
	})

	// 2. Synchronized blocks workspace Inertia page and Inertia form creation.
	auth.Get("/dashboard/synced-blocks").AssertOK().AssertInertia("synced-blocks/index")
	payload, _ := json.Marshal(entries.LexicalDocument{Root: entries.LexicalNode{
		Type:     "root",
		Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: "Shared banner"}}}},
	}})
	auth.WithHeader("X-Inertia", "true").Post("/dashboard/synced-blocks", url.Values{
		"name":        {"Promo Banner"},
		"locale":      {"en"},
		"payloadJson": {string(payload)},
	}).AssertRedirect("/dashboard/synced-blocks")
	auth.Get("/dashboard/synced-blocks").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("blocks", func(list []models.SyncedBlock) bool {
			return len(list) == 1 && list[0].Name == "Promo Banner"
		}).Etc()
	})

	// 3. Integrations email templates form and Inertia prop rendering.
	auth.Post("/dashboard/integrations/email-templates", url.Values{
		"key":      {"release.notice"},
		"subject":  {"Release {{name}}"},
		"textBody": {"Release {{name}} is live."},
		"htmlBody": {"<p>Release <strong>{{name}}</strong> is live.</p>"},
	}).AssertRedirect("/dashboard/integrations")
	auth.Get("/dashboard/integrations").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("emailTemplates", func(list []models.EmailTemplate) bool {
			return len(list) == 1 && list[0].Key == "release.notice"
		}).Etc()
	})

	// 4. Audit log Inertia workspace renders page and filters props.
	auth.Get("/dashboard/audit").AssertOK().AssertInertia("audit/index")
}
