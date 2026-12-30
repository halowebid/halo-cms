package feature_test

import (
	"net/url"
	"path/filepath"
	"testing"

	"github.com/halowebid/halo-cms/bootstrap"
	"github.com/halowebid/halo-cms/database/migrations"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

const setupOrigin = "http://localhost:8000"

func TestLocalSetupWithoutToken(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV": "local", "APP_URL": setupOrigin, "SETUP_TOKEN": "", "DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "local.sqlite"), "SESSION_DRIVER": "database", "CACHE_STORE": "database", "OTEL_SDK_DISABLED": "true",
	}))
	local := client.WithIP("127.0.0.1").WithHeader("Origin", setupOrigin)
	remote := client.WithIP("192.0.2.10").WithHeader("Origin", setupOrigin)
	remote.Post(setupOrigin+"/setup/database", url.Values{}).AssertStatus(503)
	local.WithHeader("X-Forwarded-For", "192.0.2.10").Post(setupOrigin+"/setup/database", url.Values{}).AssertStatus(503)
	local.WithHeader("Origin", "https://other.example").Post(setupOrigin+"/setup/database", url.Values{}).AssertStatus(403)
	assertSetupTable(t, client, false)
	local.Get(setupOrigin+"/setup/database").AssertOK().AssertProp("localSetup", true)
	local.Post(setupOrigin+"/setup/database", url.Values{}).AssertRedirect("/setup")
	local.Get(setupOrigin+"/setup").AssertOK().AssertProp("localSetup", true)
	form := url.Values{"mode": {"off"}, "site_name": {"Local CMS"}, "site_language": {"en"}, "site_timezone": {"UTC"}}
	remote.Post(setupOrigin+"/setup", form).AssertStatus(503)
	local.Post(setupOrigin+"/setup", form).AssertRedirect("/setup/complete")
	local.Post(setupOrigin+"/setup", form).AssertStatus(404)
}

func TestSetupPreparesAnEmptyDatabase(t *testing.T) {
	client := freshSetupDatabase(t, setupToken)
	form := url.Values{"setup_token": {setupToken}}
	client.Get("/").AssertRedirect("/setup/database")
	client.Get("/setup/database").AssertOK().AssertInertia("setup").AssertProp("step", "database")
	client.WithHeader("Sec-Fetch-Site", "none").Post("/setup/database", form).AssertStatus(403)
	client.WithHeader("Origin", "https://other.example").Post("/setup/database", form).AssertStatus(403)
	operator := client.WithHeader("Origin", setupOrigin)
	operator.Post("/setup/database", url.Values{"setup_token": {"invalid"}}).AssertStatus(403)
	assertSetupTable(t, client, false)

	operator.Post("/setup/database", form).AssertRedirect("/setup")
	assertSetupTable(t, client, true)
	client.Get("/setup").AssertOK().AssertInertia("setup").AssertProp("step", "site")
	client.Post("/setup", url.Values{"setup_token": {setupToken}, "mode": {"off"}, "site_name": {"Studio CMS"}, "site_language": {"id"}, "site_timezone": {"Asia/Jakarta"}}).AssertRedirect("/setup/complete")
	client.Get("/setup/database").AssertStatus(404)
	operator.Post("/setup/database", form).AssertStatus(404)
}

func TestSetupDoesNotMigrateWithoutAnOperatorToken(t *testing.T) {
	client := freshSetupDatabase(t, "")
	client.Get("/setup/database").AssertStatus(503).AssertSee("SETUP_TOKEN")
	client.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertStatus(503)
	assertSetupTable(t, client, false)
}

func TestSetupRequiresBackupConfirmationBeforeUpgrading(t *testing.T) {
	client := freshSetupDatabase(t, setupToken)
	ctx := client.Context()
	migrator := db.Migrator{DB: db.From(ctx), Migrations: migrations.All[:4]}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("users").Insert(ctx, db.Values{"id": "legacy", "name": "Legacy", "email": "legacy@example.test", "password": "unchanged"}); err != nil {
		t.Fatal(err)
	}
	operator := client.WithHeader("Origin", setupOrigin)
	form := url.Values{"setup_token": {setupToken}}
	client.Get("/setup/database").AssertOK().AssertInertia("setup").AssertProp("upgrade", true)
	operator.Post("/setup/database", form).AssertStatus(422).AssertSee("Confirm the backup")
	assertSiteSettingsColumn(t, client, false)

	form.Set("backup_confirmed", "on")
	operator.Post("/setup/database", form).AssertRedirect("/setup")
	assertSiteSettingsColumn(t, client, true)
	client.AssertDatabaseHas("users", db.Values{"id": "legacy", "password": "unchanged"})
}

func TestSetupUpgradesAnInstalledDatabaseWithoutChangingItsRecords(t *testing.T) {
	client := freshSetupDatabase(t, setupToken)
	ctx := client.Context()
	migrator := db.Migrator{DB: db.From(ctx), Migrations: migrations.All[:4]}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("cms_installation").Insert(ctx, db.Values{"id": "cms", "auth_mode": "off"}); err != nil {
		t.Fatal(err)
	}
	operator := client.WithHeader("Origin", setupOrigin)
	form := url.Values{"setup_token": {setupToken}}
	client.Get("/setup/database").AssertOK().AssertInertia("setup").AssertProp("upgrade", true)
	operator.Post("/setup/database", form).AssertStatus(422)
	form.Set("backup_confirmed", "on")
	operator.Post("/setup/database", form).AssertRedirect("/setup")
	client.AssertDatabaseHas("cms_installation", db.Values{"id": "cms", "auth_mode": "off"})
	for _, table := range []string{"post_types", "type_revisions", "documents", "document_variants", "content_revisions", "entry_operations"} {
		client.AssertDatabaseCount(table, 0)
	}
	client.Get("/setup/database").AssertStatus(404)
}

func TestSetupRefusesAnUnrecognizedDatabase(t *testing.T) {
	client := freshSetupDatabase(t, setupToken)
	if _, err := db.From(client.Context()).ExecContext(client.Context(), "CREATE TABLE unrelated (id integer)"); err != nil {
		t.Fatal(err)
	}
	client.Get("/setup/database").AssertStatus(409).AssertSee("not a recognized Halo CMS database")
	client.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertStatus(409)
	assertSetupTable(t, client, false)
}

func freshSetupDatabase(t *testing.T, token string) *laraveltest.Client {
	t.Helper()
	return openSetupDatabase(t, token, filepath.Join(t.TempDir(), "cms.sqlite"))
}

func openSetupDatabase(t *testing.T, token, path string, options ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, bootstrap.Options(), append(options, laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "APP_URL": setupOrigin, "APP_DEBUG": "false",
		"DATABASE_URL": "sqlite:" + path,
		"SETUP_TOKEN":  token, "SESSION_DRIVER": "database", "CACHE_STORE": "database",
		"OTEL_SDK_DISABLED": "true",
	}))...)
}

func assertSetupTable(t *testing.T, client *laraveltest.Client, want bool) {
	t.Helper()
	ctx := client.Context()
	got, err := db.From(ctx).Schema().HasTable(ctx, "cms_installation")
	if err != nil || got != want {
		t.Fatalf("cms_installation exists = %t, want %t; error: %v", got, want, err)
	}
}

func assertSiteSettingsColumn(t *testing.T, client *laraveltest.Client, want bool) {
	t.Helper()
	ctx := client.Context()
	got, err := db.From(ctx).Schema().HasColumn(ctx, "cms_installation", "site_settings")
	if err != nil || got != want {
		t.Fatalf("site_settings exists = %t, want %t; error: %v", got, want, err)
	}
}
