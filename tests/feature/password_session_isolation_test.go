package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
)

func TestPasswordLogoutIsolatesBrowserSessions(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"},
		"email": {"admin@example.com"}, "password": {password}, "password_confirmation": {password},
		"site_name": {"Studio CMS"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	first := client.NewBrowser()
	second := client.NewBrowser()
	first.Post("/auth/login", url.Values{"email": {"admin@example.com"}, "password": {"wrong password"}}).
		AssertRedirect("/auth/login").AssertInvalid("email")
	first.Get("/dashboard").AssertRedirect("/auth/login")
	credentials := url.Values{"email": {"admin@example.com"}, "password": {password}}
	first.Post("/auth/login", credentials).AssertRedirect("/dashboard")
	second.Post("/auth/login", credentials).AssertRedirect("/dashboard")
	first.Get("/dashboard").AssertOK()
	second.Get("/dashboard").AssertOK()

	first.Post("/auth/logout", nil).AssertRedirect("/signed-out")
	first.Get("/dashboard").AssertRedirect("/auth/login")
	second.Get("/dashboard").AssertOK()
}
