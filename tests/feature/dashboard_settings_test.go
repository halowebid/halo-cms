package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestDashboardSiteSettingsRequireAdmin(t *testing.T) {
	const path = "/dashboard/settings"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"},
		"email": {"admin@example.com"}, "password": {"sufficiently long password"},
		"password_confirmation": {"sufficiently long password"}, "site_name": {"Studio CMS"},
		"site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	settings := url.Values{"site_name": {"New name"}, "site_language": {"id"}, "site_timezone": {"Invalid/Zone"}, "public_url": {"https://untrusted.example"}}
	client.Get(path).AssertRedirect("/auth/login")
	client.Post(path, settings).AssertRedirect("/auth/login")
	client.Post("/auth/login", url.Values{"email": {"admin@example.com"}, "password": {"sufficiently long password"}}).AssertRedirect("/dashboard")
	client.Get(path).AssertOK().AssertProp("site.name", "Studio CMS")
	client.Post(path, settings).AssertRedirect(path).AssertInvalid("site_timezone")
	settings.Set("site_timezone", "Asia/Jakarta")
	client.Post(path, settings).AssertRedirect(path)
	client.AssertDatabaseHas("cms_installation", db.Values{"auth_mode": "on", "site_settings": `{"name":"New name","language":"id","timezone":"Asia/Jakarta"}`})
	client.Get(path).AssertOK().AssertProp("site.name", "New name").AssertProp("name", "New name")
}

func TestDashboardSiteSettingsOffModeHasNoWrites(t *testing.T) {
	client := tests.New(t)
	client.Get("/dashboard/settings").AssertOK()
	client.Post("/dashboard/settings", url.Values{"site_name": {"New name"}}).AssertStatus(403)
}
