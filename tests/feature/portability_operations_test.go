package feature_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/portability"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/bootstrap"
	"github.com/halowebid/halo-cms/database/migrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func TestScopedExportEncryptedArchiveAndRestorePreservesCredentials(t *testing.T) {
	sourceClient, sourceAuth, sourceAdmin := setupDeliveryEnv(t)

	pt := createAndActivateType(t, sourceAuth, "Guide", "Guides", "guides", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	})
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	enVals, _ := json.Marshal(map[string]any{ids["title"]: "Install Guide", ids["slug"]: "install-guide"})
	sourceAuth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"port-1"}, "changesJson": {string(enVals)}, "clearJson": {"[]"},
	}).AssertValid()
	_, _ = site.CreateRedirect(sourceClient.Context(), site.CreateRedirectInput{
		SourcePath: "/old-guide", TargetURL: "/content/guides/install-guide", StatusCode: 301, Notes: "legacy",
	})
	_, rawSecretTok, _ := integrations.CreateToken(sourceClient.Context(), "Source Token", []string{"content:read"}, sourceAdmin.ID)

	// X10: Scoped export excludes staff accounts, passwords, and API tokens.
	bundle, err := portability.Export(sourceClient.Context(), portability.ExportScope{
		Stages:   []string{"schemas", "content", "redirects"},
		TypeKeys: []string{"guides"},
	})
	if err != nil {
		t.Fatalf("scoped export: %v", err)
	}
	rawJSON, _ := json.Marshal(bundle)
	if strings.Contains(string(rawJSON), "admin@example.com") || strings.Contains(string(rawJSON), rawSecretTok) {
		t.Fatalf("export leaked staff email or API token secret")
	}
	if len(bundle.PostTypes) != 1 || len(bundle.Documents) != 1 || len(bundle.Redirects) != 1 {
		t.Fatalf("unexpected scoped export counts: types=%d docs=%d redirects=%d", len(bundle.PostTypes), len(bundle.Documents), len(bundle.Redirects))
	}

	// X10: Encrypted archive rejects wrong passphrase cleanly.
	encrypted, err := portability.EncryptBundle(bundle, "correct-passphrase-123")
	if err != nil {
		t.Fatalf("encrypt bundle: %v", err)
	}
	if _, err := portability.DecryptBundle(encrypted, "wrong-passphrase-999"); !errors.Is(err, portability.ErrDecryptionFailed) {
		t.Fatalf("expected ErrDecryptionFailed on wrong key, got %v", err)
	}
	decrypted, err := portability.DecryptBundle(encrypted, "correct-passphrase-123")
	if err != nil || len(decrypted.Documents) != 1 {
		t.Fatalf("decrypt bundle failed: err=%v docs=%d", err, len(decrypted.Documents))
	}

	// X13: Restore into a clean isolated target installation while preserving target's own admin and tokens.
	targetClient, targetAuth, targetAdmin := setupDeliveryEnv(t)
	_, targetTokRaw, _ := integrations.CreateToken(targetClient.Context(), "Target Token", []string{"content:read"}, targetAdmin.ID)

	// Restore requires explicit confirmReplace=true.
	targetAuth.PostJSON("/dashboard/backups/restore", map[string]any{
		"bundleJson":     string(rawJSON),
		"confirmReplace": false,
	}).AssertInvalid("confirmReplace")

	// Apply restore via admin route.
	targetAuth.PostJSON("/dashboard/backups/restore", map[string]any{
		"bundleJson":     string(rawJSON),
		"confirmReplace": true,
	}).AssertOK().AssertSee(`"restoredTypes":1`).AssertSee(`"restoredDocuments":1`).AssertSee(`"restoredRedirects":1`)

	// Restored schema and draft content are readable in the target installation.
	restoredTypes, err := posttypes.List(targetClient.Context())
	if err != nil || len(restoredTypes) != 1 || restoredTypes[0].Key != "guides" {
		t.Fatalf("expected restored guides type, got %+v err=%v", restoredTypes, err)
	}
	restoredEntry, err := entries.Get(targetClient.Context(), models.FullAccess("staff:"+targetAdmin.ID), restoredTypes[0].ID, bundle.Documents[0].ID, "en")
	if err != nil || restoredEntry.Title != "Install Guide" {
		t.Fatalf("expected restored draft entry Install Guide, got %+v err=%v", restoredEntry, err)
	}
	// Target's own admin user and API token survive untouched, and /ready is healthy.
	if _, err := model.Query[models.User]().WhereEq("id", targetAdmin.ID).First(targetClient.Context()); err != nil {
		t.Fatalf("target admin lost after restore: %v", err)
	}
	targetClient.WithHeader("Authorization", "Bearer "+targetTokRaw).Get("/api/v1/types").AssertOK().AssertSee(`"guides"`)
	targetClient.Get("/ready").AssertOK()
}

func TestDirectTransferPullPushDirectionIsolationAndPreflight(t *testing.T) {
	sourceClient, sourceAuth, sourceAdmin := setupDeliveryEnv(t)
	targetClient, _, targetAdmin := setupDeliveryEnv(t)

	pt := createAndActivateType(t, sourceAuth, "Note", "Notes", "notes", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	vals, _ := json.Marshal(map[string]any{pt.Fields[0].ID: "Transferred Note"})
	sourceAuth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"xfr-1"}, "changesJson": {string(vals)}, "clearJson": {"[]"},
	}).AssertValid()
	_, _ = site.CreateRedirect(targetClient.Context(), site.CreateRedirectInput{
		SourcePath: "/keep-me", TargetURL: "/target", StatusCode: 301, Notes: "omitted stage",
	})

	// X11: Issue direction-scoped transfer tokens and verify cross-direction and wrong-audience rejections.
	_, pullOnlyRaw, _ := integrations.CreateTokenWithOptions(sourceClient.Context(), integrations.TokenOptions{
		Name: "Pull Only", Audience: models.TokenAudienceTransfer, Scopes: []string{"transfer:pull"}, Creator: sourceAdmin.ID,
	})
	_, pushOnlyRaw, _ := integrations.CreateTokenWithOptions(targetClient.Context(), integrations.TokenOptions{
		Name: "Push Only", Audience: models.TokenAudienceTransfer, Scopes: []string{"transfer:push"}, Creator: targetAdmin.ID,
	})
	_, contentRaw, _ := integrations.CreateToken(sourceClient.Context(), "Content Tok", []string{"content:read"}, sourceAdmin.ID)

	// Content token cannot call transfer endpoints; pull-only token cannot push; push-only token cannot pull.
	sourceClient.WithHeader("Authorization", "Bearer "+contentRaw).PostJSON("/api/transfer/pull", map[string]any{}).AssertStatus(http.StatusForbidden)
	sourceClient.WithHeader("Authorization", "Bearer "+pullOnlyRaw).PostJSON("/api/transfer/push", map[string]any{}).AssertStatus(http.StatusForbidden)
	targetClient.WithHeader("Authorization", "Bearer "+pushOnlyRaw).PostJSON("/api/transfer/pull", map[string]any{}).AssertStatus(http.StatusForbidden)

	// Pull schemas + content from source (omitting redirects).
	pullResp := sourceClient.WithHeader("Authorization", "Bearer "+pullOnlyRaw).PostJSON("/api/transfer/pull", map[string]any{
		"stages": []string{"schemas", "content"},
	})
	pullResp.AssertOK().AssertSee("Transferred Note")
	var pulled portability.ScopedBundle
	if err := json.Unmarshal([]byte(pullResp.Body), &pulled); err != nil {
		t.Fatalf("decode pulled bundle: %v", err)
	}

	// Failed preflight (bad version) returns 400 with ZERO writes.
	badBundle := pulled
	badBundle.Version = "9.9"
	targetClient.WithHeader("Authorization", "Bearer "+pushOnlyRaw).PostJSON("/api/transfer/push", map[string]any{
		"bundle": badBundle, "confirmReplace": true,
	}).AssertStatus(http.StatusBadRequest)
	targetTypesBefore, _ := posttypes.List(targetClient.Context())
	if len(targetTypesBefore) != 0 {
		t.Fatalf("expected zero types after failed preflight, got %d", len(targetTypesBefore))
	}

	// Dry-run preflight reports missing types/variants without writing.
	targetClient.WithHeader("Authorization", "Bearer "+pushOnlyRaw).PostJSON("/api/transfer/push", map[string]any{
		"bundle": pulled, "dryRun": true,
	}).AssertOK().AssertSee(pt.ID)

	// Real push applies only schemas + content and preserves omitted redirects on target!
	targetClient.WithHeader("Authorization", "Bearer "+pushOnlyRaw).PostJSON("/api/transfer/push", map[string]any{
		"bundle": pulled, "stages": []string{"schemas", "content"}, "confirmReplace": true,
	}).AssertOK().AssertSee(`"restoredTypes":1`).AssertSee(`"restoredDocuments":1`)

	redirects, _ := site.ListRedirects(targetClient.Context())
	if len(redirects) != 1 || redirects[0].SourcePath != "/keep-me" {
		t.Fatalf("expected omitted redirects stage preserved on target, got %+v", redirects)
	}
}

func TestPortabilityUpgradeAndCleanTargetRestore(t *testing.T) {
	// X13: Start from a real isolated SQLite installation, apply pending migrations once, restart, and restore into a clean target.
	const password = "sufficiently long password"
	sourceDB := "sqlite:" + filepath.Join(t.TempDir(), "x13-source.sqlite")
	sourceEnv := map[string]string{
		"APP_ENV": "testing", "APP_URL": setupOrigin, "SETUP_TOKEN": setupToken,
		"AUTH_MODE": "on", "DATABASE_URL": sourceDB, "SESSION_DRIVER": "database",
		"CACHE_STORE": "database", "OTEL_SDK_DISABLED": "true",
	}
	sourceClient := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(sourceEnv))
	migrator := db.Migrator{DB: db.From(sourceClient.Context()), Migrations: migrations.All}
	if _, err := migrator.Migrate(sourceClient.Context()); err != nil {
		t.Fatalf("initial migrate: %v", err)
	}
	sourceClient.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Upgrade Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	sourceAdmin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(sourceClient.Context())
	if err != nil {
		t.Fatalf("load source admin: %v", err)
	}
	sourceAuth := sourceClient.ActingAs(&sourceAdmin)

	pt := createAndActivateType(t, sourceAuth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	vals, _ := json.Marshal(map[string]any{ids["title"]: "Upgrade Safe Story", ids["slug"]: "upgrade-safe-story"})
	sourceAuth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"x13-create-1"}, "changesJson": {string(vals)}, "clearJson": {"[]"},
	}).AssertValid()

	// Re-applying migrations on the populated SQLite file is a clean no-op (0 newly applied).
	applied, err := migrator.Migrate(sourceClient.Context())
	if err != nil {
		t.Fatalf("expected idempotent re-migration on existing installation, got %v", err)
	}
	if applied != 0 {
		t.Fatalf("expected 0 pending migrations on second run, got %d", applied)
	}

	// Simulate process restart on the same SQLite database and verify readiness + persisted content.
	restarted := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(sourceEnv))
	restarted.Get("/ready").AssertOK()

	// Export encrypted archive from restarted installation.
	bundle, err := portability.Export(restarted.Context(), portability.ExportScope{})
	if err != nil {
		t.Fatalf("export scoped: %v", err)
	}
	encrypted, err := portability.EncryptBundle(bundle, "x13-upgrade-passphrase")
	if err != nil {
		t.Fatalf("encrypt archive: %v", err)
	}

	// Restore into a completely clean second installation and verify target accounts/tokens & /ready remain healthy.
	targetClient, _, targetAdmin := setupDeliveryEnv(t)
	targetTok, _, _ := integrations.CreateToken(targetClient.Context(), "Target Keep Token", []string{"content:read"}, targetAdmin.ID)

	decrypted, err := portability.DecryptBundle(encrypted, "x13-upgrade-passphrase")
	if err != nil {
		t.Fatalf("decrypt archive: %v", err)
	}
	res, err := portability.ApplyRestore(targetClient.Context(), decrypted, portability.RestoreOptions{ConfirmReplace: true}, sourceAdmin.Email)
	if err != nil {
		t.Fatalf("apply restore: %v", err)
	}
	if res.RestoredTypes != 1 || res.RestoredDocuments != 1 {
		t.Fatalf("unexpected restore counts: %+v", res)
	}
	targetClient.Get("/ready").AssertOK()
	tokensAfter, _ := integrations.ListTokens(targetClient.Context())
	if len(tokensAfter) != 1 || tokensAfter[0].ID != targetTok.ID {
		t.Fatalf("expected target API token preserved after clean restore, got %+v", tokensAfter)
	}
	restoredEntry, err := entries.Get(targetClient.Context(), models.FullAccess(targetAdmin.Email), pt.ID, bundle.Documents[0].ID, "")
	if err != nil || restoredEntry.Title != "Upgrade Safe Story" {
		t.Fatalf("expected restored entry on clean target, got %+v (err=%v)", restoredEntry, err)
	}
}
