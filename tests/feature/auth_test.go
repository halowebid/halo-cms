package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
)

func TestAccountsModeOff(t *testing.T) {
	client := tests.New(t)
	client.Get("/").AssertOK().
		AssertInertia("welcome").AssertProp("signInEnabled", false).AssertProp("menuSignedIn", false)
	client.Get("/account").AssertStatus(404)
	client.Get("/auth/login").AssertStatus(404)
}

func TestAccountsModeOn(t *testing.T) {
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"APP_URL":                    "https://halo-cms.example",
		"AUTH_MODE":                  "oidc",
		"OIDC_CLIENTS_CLIENT_ID":     "halo-cms-test-client",
		"OIDC_CLIENTS_CLIENT_SECRET": "halo-cms-test-secret",
		"OIDC_REDIRECT_URI":          "https://halo-cms.example/auth/callback",
	}))
	subject := "verified-subject"
	if err := (models.Installation{AuthMode: models.AuthOIDC, OIDCSubject: &subject}).Save(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.WithSession(map[string]any{"yopem_subject": "not-the-admin"})
	client.Get("/account").AssertRedirect("/auth/login")
	client.Get("/").AssertOK().
		AssertInertia("welcome").AssertProp("signInEnabled", true)
	client.Get("/account").AssertRedirect("/auth/login")
	response := client.Get("/auth/login").AssertStatus(302).
		AssertHeader("Cache-Control", "no-store").AssertHeader("Referrer-Policy", "no-referrer")
	location, err := url.Parse(response.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	query := location.Query()
	if location.Scheme != "https" || location.Host != "accounts.yopem.com" || location.Path != "/authorize" ||
		query.Get("code_challenge_method") != "S256" || query.Get("code_challenge") == "" ||
		query.Get("state") == "" || query.Get("nonce") == "" {
		t.Fatal("Accounts authorization redirect lacks required OIDC parameters")
	}

	client.WithSession(map[string]any{
		"yopem_subject": "verified-subject",
		"yopem_profile": map[string]string{"name": "Test Account"},
	})
	client.Get("/account").AssertOK().AssertInertia("account").
		AssertHeader("Cache-Control", "no-store").
		AssertProp("account.subject", "verified-subject").
		AssertProp("profile.name", "Test Account")
	client.Get("/").AssertOK().AssertInertia("welcome").
		AssertProp("menuSignedIn", true).AssertPropMissing("menuIdentity").
		ReloadOnly("menuIdentity").AssertProp("menuIdentity.name", "Test Account")
}

func TestAccountsRoutesFailClosedWithoutCredentials(t *testing.T) {
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"AUTH_MODE":                  "oidc",
		"OIDC_CLIENTS_CLIENT_ID":     "",
		"OIDC_CLIENTS_CLIENT_SECRET": "",
	}))
	subject := "verified-subject"
	if err := (models.Installation{AuthMode: models.AuthOIDC, OIDCSubject: &subject}).Save(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.Get("/account").AssertStatus(503).AssertHeader("Cache-Control", "no-store")
	client.Get("/auth/login").AssertStatus(503)
}
