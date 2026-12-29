package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/database/factories"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

const setupToken = "test-setup-token-with-at-least-32-bytes"

func TestInstallationRequiresOperatorAndCanOnlyFinishOnce(t *testing.T) {
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken}))
	client.Get("/").AssertRedirect("/setup")
	client.Get("/account").AssertRedirect("/setup")
	client.Get("/dashboard").AssertRedirect("/setup")
	client.Get("/setup").AssertOK().AssertInertia("setup").AssertProp("step", "site").AssertHeader("Cache-Control", "no-store")
	client.Post("/setup", url.Values{"setup_token": {"wrong"}, "mode": {"off"}, "site_name": {"Studio CMS"}, "site_language": {"id"}, "site_timezone": {"Asia/Jakarta"}}).AssertStatus(403)
	client.AssertDatabaseMissing("cms_installation", db.Values{"id": "cms"})
	form := url.Values{"setup_token": {setupToken}, "mode": {"off"}, "site_name": {"Studio CMS"}, "site_language": {"id"}, "site_timezone": {"Nowhere/Invalid"}}
	client.Post("/setup", form).AssertRedirect("/setup?step=site").AssertInvalid("site_timezone")
	client.AssertDatabaseMissing("cms_installation", db.Values{"id": "cms"})
	form.Set("site_timezone", "Asia/Jakarta")
	client.Post("/setup", form).AssertRedirect("/setup/complete")
	client.AssertDatabaseHas("cms_installation", db.Values{"auth_mode": "off", "site_settings": `{"name":"Studio CMS","language":"id","timezone":"Asia/Jakarta"}`})
	client.Get("/dashboard/settings").AssertOK().AssertInertia("dashboard").AssertProp("section", "settings")
	client.Get("/dashboard/users").AssertOK().AssertInertia("dashboard").AssertProp("section", "users")
	client.Get("/").AssertOK().AssertInertia("welcome").AssertProp("signInEnabled", false)
	client.Get("/setup").AssertRedirect("/dashboard").AssertHeader("Cache-Control", "no-store")
	client.Get("/dashboard").AssertOK()
	client.Post("/setup", url.Values{"setup_token": {setupToken}, "mode": {"on"}}).AssertStatus(404)
}

func TestInstallationUpgradePreservesUsersAndOnlyNewAdminCanSignIn(t *testing.T) {
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Create(factories.User, func(user *models.User) {
		user.Email = "Legacy@example.com"
		user.Name = "Legacy"
	})
	client.Get("/account").AssertRedirect("/setup")
	form := url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"},
		"email": {"legacy@example.com"}, "password": {"sufficiently long password"},
		"password_confirmation": {"sufficiently long password"}, "site_name": {"Studio CMS"}, "site_language": {"id"}, "site_timezone": {"Asia/Jakarta"},
	}
	client.Post("/setup", form).AssertRedirect("/setup").AssertInvalid("email").AssertSessionMissingInput("setup_token")
	client.AssertDatabaseMissing("cms_installation", db.Values{"id": "cms"})
	form.Set("email", "admin@example.com")
	client.Post("/setup", form).AssertRedirect("/setup/complete")
	client.Get("/setup?step=site").AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertRedirect("/auth/login")
	client.AssertDatabaseHas("users", db.Values{"email": "Legacy@example.com", "name": "Legacy"})
	client.AssertDatabaseMissing("users", db.Values{"email": "admin@example.com", "password": "sufficiently long password"})
	client.Get("/account").AssertRedirect("/auth/login")
	client.Get("/dashboard/users").AssertRedirect("/auth/login")
	client.Post("/auth/login", url.Values{
		"email": {"legacy@example.com"}, "password": {"legacy password"},
	}).AssertRedirect("/auth/login").AssertInvalid("email")
	client.Post("/auth/login", url.Values{
		"email": {"admin@example.com"}, "password": {"incorrect password"},
	}).AssertRedirect("/auth/login").AssertInvalid("email").AssertSessionMissingInput("password")
	client.Post("/auth/login", url.Values{
		"email": {"admin@example.com"}, "password": {"sufficiently long password"},
	}).AssertRedirect("/dashboard")
	client.Get("/setup").AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()
	client.Get("/account").AssertOK().AssertInertia("account").AssertProp("profile.name", "CMS Admin")
	client.Post("/auth/logout", nil).AssertRedirect("/signed-out")
	client.Get("/account").AssertRedirect("/auth/login")
	client.Get("/dashboard/users").AssertRedirect("/auth/login")
}

func TestOIDCSetupDoesNotInstallBeforeVerification(t *testing.T) {
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"APP_URL": "https://cms.example", "SETUP_TOKEN": setupToken,
		"AUTH_MODE": "true", "OIDC_CLIENTS_CLIENT_ID": "cms-test-client",
		"OIDC_CLIENTS_CLIENT_SECRET": "test-client-secret",
	}))
	response := client.WithHeader("X-Inertia", "true").Post("/setup", url.Values{"setup_token": {setupToken}, "mode": {"oidc"}, "site_name": {"Studio CMS"}, "site_language": {"id"}, "site_timezone": {"Asia/Jakarta"}}).AssertStatus(409)
	redirect, err := url.Parse(response.Header.Get("X-Inertia-Location"))
	if err != nil || redirect.Host != "accounts.yopem.com" || redirect.Query().Get("state") == "" {
		t.Fatalf("expected an Accounts authorization redirect: %v", err)
	}
	client.Get("/auth/callback?state=wrong&code=fake").AssertStatus(400)
	client.AssertDatabaseMissing("cms_installation", db.Values{"id": "cms"})
	client.Get("/account").AssertRedirect("/setup")
}
