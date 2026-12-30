package tests

import (
	"os"
	"testing"

	"github.com/halowebid/halo-cms/bootstrap"
	"github.com/halowebid/halo-cms/models"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	return InstalledWithOptions(t, bootstrap.Options(), with...)
}

func InstalledWithOptions(t testing.TB, options laravel.Options, with ...laraveltest.Option) *laraveltest.Client {
	client := uninstalled(t, options, with...)
	if err := (models.Installation{AuthMode: models.AuthOff}).Save(client.Context()); err != nil {
		t.Fatal(err)
	}
	return client
}

func Uninstalled(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	return uninstalled(t, bootstrap.Options(), with...)
}

func uninstalled(t testing.TB, options laravel.Options, with ...laraveltest.Option) *laraveltest.Client {
	databaseURL := os.Getenv("HALO_TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "sqlite::memory:"
	}
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":                    "testing",
			"APP_DEBUG":                  "false",
			"AUTH_MODE":                  "",
			"OIDC_CLIENTS_CLIENT_ID":     "",
			"OIDC_CLIENTS_CLIENT_SECRET": "",
			"OIDC_REDIRECT_URI":          "",
			"SETUP_TOKEN":                "",
			"DB_CONNECTION":              "",
			"DATABASE_URL":               databaseURL,
			"BCRYPT_ROUNDS":              "4",
			"BROADCAST_CONNECTION":       "discard",
			"CACHE_STORE":                "memory",
			"FEATURE_STORE":              "memory",
			"INERTIA_SSR":                "false",
			"CONTACT_NOTIFICATION_TO":    "",
			"MAIL_MAILER":                "log",
			"OTEL_SDK_DISABLED":          "true",
			"QUEUE_CONNECTION":           "sync",
			"SEARCH_ENGINE":              "database",
			"SESSION_DRIVER":             "memory",
			"SMS_SENDER":                 "log",
			"WORKFLOW_STORE":             "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, options, with...)
}
