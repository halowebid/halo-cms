package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	pluginactions "github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
)

func TestPluginRuntimeIsolationWorkerSecurityAndLifecycleJ01J20(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)

	tmpDir := t.TempDir()
	// J01: Equivalent JS and compiled-TS ESM workers producing identical mapping output & secret isolation (J05).
	jsWorker := `export async function convert(env) {
  return {
    ok: true,
    output: {
      mappedTitle: String(env.input.title || "").trim().toUpperCase(),
      hasAppKey: Boolean(process.env.APP_KEY),
      hasDatabaseUrl: Boolean(process.env.DATABASE_URL),
      pluginId: env.pluginId,
      destination: env.destination
    }
  };
}
export function readCardV1({input, grantedCapabilities}) {
  if (grantedCapabilities?.length) return {ok: false};
  return {ok: true, output: {title: input.title, schemaVersion: input.schemaVersion}};
}
export default readCardV1;
export async function crash() {
  throw new Error("simulated worker crash");
}
export async function slow() {
  await new Promise((r) => setTimeout(r, 1500));
  return { ok: true };
}
`
	// Compiled TypeScript output (pure ESM JS — no runtime TS compiler required!).
	compiledTSWorker := `// compiled from converter.ts
export async function convert(env) {
  const title = typeof env.input.title === "string" ? env.input.title.trim().toUpperCase() : "";
  return {
    ok: true,
    output: {
      mappedTitle: title,
      hasAppKey: Boolean(process.env.APP_KEY),
      hasDatabaseUrl: Boolean(process.env.DATABASE_URL),
      pluginId: env.pluginId,
      destination: env.destination
    }
  };
}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "js-worker.mjs"), []byte(jsWorker), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "ts-compiled-worker.mjs"), []byte(compiledTSWorker), 0o600); err != nil {
		t.Fatal(err)
	}

	// J02: Reject incompatible SDK, escaping entry path, and undeclared node renderer before activation!
	badSDK := models.PluginManifest{
		ManifestVersion: 1, ID: "bad-sdk", Name: "Bad SDK", Version: "1.0.0", SDK: "^9.0.0",
	}
	if _, err := pluginactions.Register(ctx, badSDK, tmpDir, scope.Actor); err == nil {
		t.Fatal("J02: expected incompatible SDK to be rejected")
	}
	escapingEntry := models.PluginManifest{
		ManifestVersion: 1, ID: "escape-pkg", Name: "Escape", Version: "1.0.0", SDK: "^1.0.0",
		Entries: models.PluginEntries{Server: "../outside.mjs"},
	}
	if _, err := pluginactions.Register(ctx, escapingEntry, tmpDir, scope.Actor); err == nil {
		t.Fatal("J02: expected escaping entry path to be rejected")
	}
	missingRenderer := models.PluginManifest{
		ManifestVersion: 1, ID: "bad-node", Name: "Bad Node", Version: "1.0.0", SDK: "^1.0.0",
		Contributes: models.PluginContributions{
			Nodes: []models.PluginNodeContribution{{Type: "bad-node:card", SchemaVersion: 1}},
		},
	}
	if _, err := pluginactions.Register(ctx, missingRenderer, tmpDir, scope.Actor); err == nil {
		t.Fatal("J16: expected node without renderer/historicalReader to be rejected")
	}

	// Register JS plugin and compiled-TS plugin, approve capabilities, and enable server worker.
	jsPlugin, err := pluginactions.Register(ctx, models.PluginManifest{
		ManifestVersion: 1, ID: "js-conv", Name: "JS Converter", Version: "1.0.0", SDK: "^1.0.0",
		Entries:      models.PluginEntries{Server: "js-worker.mjs"},
		Capabilities: []string{"migration.convert", "events.subscribe", "content.read:articles"},
		Contributes: models.PluginContributions{
			Nodes: []models.PluginNodeContribution{{
				Type: "js-conv:property-card", SchemaVersion: 1,
				Renderer: "renderCard", HistoricalReader: "readCardV1",
			}},
		},
	}, tmpDir, scope.Actor)
	if err != nil {
		t.Fatalf("register js-conv: %v", err)
	}
	jsPlugin, err = pluginactions.ApproveCapabilities(ctx, jsPlugin.ID, []string{"migration.convert", "events.subscribe", "content.read:articles"})
	if err != nil {
		t.Fatalf("approve js-conv: %v", err)
	}
	jsPlugin, err = pluginactions.SetEnabled(ctx, jsPlugin.ID, true, true, false)
	if err != nil {
		t.Fatalf("enable js-conv: %v", err)
	}

	tsPlugin, err := pluginactions.Register(ctx, models.PluginManifest{
		ManifestVersion: 1, ID: "ts-conv", Name: "TS Converter", Version: "1.0.0", SDK: "^1.0.0",
		Entries:      models.PluginEntries{Server: "ts-compiled-worker.mjs"},
		Capabilities: []string{"migration.convert"},
	}, tmpDir, scope.Actor)
	if err != nil {
		t.Fatalf("register ts-conv: %v", err)
	}
	tsPlugin, err = pluginactions.ApproveCapabilities(ctx, tsPlugin.ID, []string{"migration.convert"})
	if err != nil {
		t.Fatalf("approve ts-conv: %v", err)
	}
	tsPlugin, err = pluginactions.SetEnabled(ctx, tsPlugin.ID, true, true, false)
	if err != nil {
		t.Fatalf("enable ts-conv: %v", err)
	}

	// J01 & J05: Set host secrets in env, invoke both workers, verify identical outputs and ZERO host secret leakage!
	t.Setenv("APP_KEY", "super-secret-host-key")
	t.Setenv("DATABASE_URL", "postgres://secret:pass@localhost/halo")

	conversion := pluginactions.WorkerInvocation{
		RequestID: "req-1", Handler: "convert", Destination: "site-a", Input: map[string]any{"title": "  Villa Sunset  "},
	}
	jsRes, err := pluginactions.InvokeWorker(ctx, jsPlugin, tmpDir, "js-worker.mjs", "migration.convert", conversion, 3*time.Second)
	if err != nil || !jsRes.OK {
		t.Fatalf("J01 js worker failed: err=%v res=%+v", err, jsRes)
	}
	tsRes, err := pluginactions.InvokeWorker(ctx, tsPlugin, tmpDir, "ts-compiled-worker.mjs", "migration.convert", pluginactions.WorkerInvocation{
		RequestID: "req-1", Handler: "convert", Destination: "site-a", Input: map[string]any{"title": "  Villa Sunset  "},
	}, 3*time.Second)
	if err != nil || !tsRes.OK {
		t.Fatalf("J01 compiled-ts worker failed: err=%v res=%+v", err, tsRes)
	}
	if jsRes.Output["mappedTitle"] != "VILLA SUNSET" || tsRes.Output["mappedTitle"] != "VILLA SUNSET" {
		t.Fatalf("J01: JS and compiled-TS results diverged: js=%+v ts=%+v", jsRes.Output, tsRes.Output)
	}
	if jsRes.Output["hasAppKey"] != false || jsRes.Output["hasDatabaseUrl"] != false {
		t.Fatalf("J05: host secrets leaked into isolated worker env: %+v", jsRes.Output)
	}

	// The private catalog mount is offline. A different version is still on disk.
	catalog := t.TempDir()
	candidate := jsPlugin.Manifest
	candidate.Version = "1.1.0"
	unavailable := filepath.Join(catalog, candidate.Version)
	if err := os.Mkdir(unavailable, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(tmpDir, "ts-compiled-worker.mjs"), filepath.Join(unavailable, candidate.Entries.Server)); err != nil {
		t.Fatal(err)
	}
	if _, err := pluginactions.Register(ctx, candidate, unavailable, scope.Actor); err == nil {
		t.Fatal("accepted a worker outside the reviewed package")
	}
	if err := os.Rename(unavailable, filepath.Join(catalog, "1.2.0")); err != nil {
		t.Fatal(err)
	}
	if _, err := pluginactions.Register(ctx, candidate, unavailable, scope.Actor); err == nil {
		t.Fatal("replaced the installed version without its requested artifact")
	}
	manifestJSON, err := json.Marshal(candidate)
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/plugins", url.Values{"manifestJson": {string(manifestJSON)}}).AssertInvalid("form")
	retained, err := pluginactions.Get(ctx, jsPlugin.ID)
	if err != nil || !reflect.DeepEqual(retained, jsPlugin) {
		t.Fatalf("catalog outage changed installed plugin: %+v, %v", retained, err)
	}
	result, err := pluginactions.InvokeWorker(ctx, retained, tmpDir, retained.Manifest.Entries.Server, "migration.convert", conversion, 3*time.Second)
	if err != nil || !result.OK || !reflect.DeepEqual(result.Output, jsRes.Output) {
		t.Fatalf("installed worker failed during outage: %+v, %v", result, err)
	}

	// B48: A failed reader and a permission request need separate decisions.
	candidate.Capabilities = append(candidate.Capabilities, "outbound.http")
	checkRejected := func(candidate models.PluginManifest) {
		t.Helper()
		_, err := pluginactions.Register(ctx, candidate, tmpDir, scope.Actor)
		var validation *models.ValidationError
		if !errors.As(err, &validation) || len(validation.Fields["nodeFixtures"]) == 0 || !reflect.DeepEqual(validation.Fields["pendingCapabilities"], []string{"outbound.http"}) {
			t.Fatalf("expected separate compatibility and permission diagnostics: %+v", validation)
		}
		unchanged, err := pluginactions.Get(ctx, jsPlugin.ID)
		if err != nil || !reflect.DeepEqual(unchanged, jsPlugin) {
			t.Fatalf("failed upgrade changed installation: %+v, %v", unchanged, err)
		}
	}
	checkRejected(candidate)
	fixturePath := filepath.Join(tmpDir, "node-fixtures.json")
	fixture := `[{"input":{"type":"js-conv:property-card","schemaVersion":1,"title":"Villa"},"output":{"title":"Villa","schemaVersion":1}}]`
	for _, invalid := range []string{"[]", "{", strings.Replace(fixture, `"title":"Villa"`, `"title":"Other"`, 1), strings.ReplaceAll(fixture, `"schemaVersion":1`, `"schemaVersion":2`)} {
		if err := os.WriteFile(fixturePath, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		checkRejected(candidate)
	}
	if err := os.WriteFile(fixturePath, []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}
	missingReader := candidate
	missingReader.Contributes.Nodes = append([]models.PluginNodeContribution(nil), candidate.Contributes.Nodes...)
	missingReader.Contributes.Nodes[0].HistoricalReader = "missing"
	checkRejected(missingReader)
	missingReader.Contributes.Nodes = nil
	checkRejected(missingReader)

	// J08: A compatible reader does not authorize the new capability.
	upgraded, err := pluginactions.Register(ctx, candidate, tmpDir, scope.Actor)
	if err != nil {
		t.Fatalf("J08 upgrade: %v", err)
	}
	if len(upgraded.PendingCapabilities) != 1 || upgraded.PendingCapabilities[0] != "outbound.http" {
		t.Fatalf("J08: expected outbound.http pending after upgrade, got %+v", upgraded.PendingCapabilities)
	}
	if _, err := pluginactions.InvokeWorker(ctx, upgraded, tmpDir, "js-worker.mjs", "outbound.http", pluginactions.WorkerInvocation{
		RequestID: "req-2", Handler: "convert", Destination: "site-a",
	}, 2*time.Second); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("J08: unapproved upgraded capability must be forbidden, got %v", err)
	}

	// J06 & J07: Destination isolation & caller/plugin strict permission intersection!
	if err := pluginactions.AuthorizePluginOperation(jsPlugin, "site-a", "site-b", scope, "articles", "title", "content.read:articles"); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("J06: cross-destination request must be rejected even for FullAdmin, got %v", err)
	}
	limitedCaller := models.AccessScope{
		Actor: "staff:limited", CanManageContent: true, AllowedTypes: map[string]bool{"articles": true},
		DeniedFields: map[string]bool{"articles.secret_notes": true},
	}
	if err := pluginactions.AuthorizePluginOperation(jsPlugin, "site-a", "site-a", limitedCaller, "articles", "secret_notes", "content.read:articles"); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("J07: plugin cannot elevate caller into denied field, got %v", err)
	}
	if err := pluginactions.AuthorizePluginOperation(jsPlugin, "site-a", "site-a", scope, "articles", "title", "content.write:articles"); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("J07: admin caller cannot elevate plugin lacking content.write:articles, got %v", err)
	}
	if err := pluginactions.AuthorizePluginOperation(jsPlugin, "site-a", "site-a", limitedCaller, "articles", "title", "content.read:articles"); err != nil {
		t.Fatalf("J07: permitted intersection should succeed, got %v", err)
	}

	// J09: Worker crash and deadline timeout are cleanly bounded!
	if _, err := pluginactions.InvokeWorker(ctx, jsPlugin, tmpDir, "js-worker.mjs", "migration.convert", pluginactions.WorkerInvocation{
		RequestID: "req-crash", Handler: "crash", Destination: "site-a",
	}, 2*time.Second); err == nil || !strings.Contains(err.Error(), "failed") {
		t.Fatalf("J09: expected worker crash error, got %v", err)
	}
	if _, err := pluginactions.InvokeWorker(ctx, jsPlugin, tmpDir, "js-worker.mjs", "migration.convert", pluginactions.WorkerInvocation{
		RequestID: "req-slow", Handler: "slow", Destination: "site-a",
	}, 150*time.Millisecond); err == nil || !strings.Contains(err.Error(), "exceeded deadline") {
		t.Fatalf("J09: expected deadline exceeded error, got %v", err)
	}

	// J12: Post-commit event deduplication, recursion bounding, and failure isolation!
	bus := pluginactions.NewPluginEventBus(2)
	calls := 0
	d1 := bus.Deliver(ctx, jsPlugin, "entry.publish", "evt-1", 0, func(context.Context) error { calls++; return nil })
	d2 := bus.Deliver(ctx, jsPlugin, "entry.publish", "evt-1", 0, func(context.Context) error { calls++; return nil })
	dLoop := bus.Deliver(ctx, jsPlugin, "entry.publish", "evt-loop", 3, func(context.Context) error { calls++; return nil })
	dFail := bus.Deliver(ctx, jsPlugin, "entry.publish", "evt-fail", 0, func(context.Context) error { return errors.New("downstream 503") })
	if calls != 1 || d1.Status != "delivered" || d2.Status != "deduplicated" || dLoop.Status != "blocked_recursion" || dFail.Status != "failed" {
		t.Fatalf("J12 unexpected event outcomes: calls=%d d1=%+v d2=%+v dLoop=%+v dFail=%+v", calls, d1, d2, dLoop, dFail)
	}

	// J18 & J20: Custom node in-use guard + emergency withhold + dependent uninstall block!
	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "raw_json", Label: "Payload", Kind: "text"},
	})
	changesBytes, _ := json.Marshal(map[string]any{
		articlePT.Fields[0].ID: "Card Doc",
		articlePT.Fields[1].ID: "js-conv:property-card",
	})
	_, err = entries.Write(ctx, scope, articlePT.ID, "", "create", entries.Input{
		SchemaRevision: articlePT.CandidateID,
		OperationID:    "op-j18-node-ref",
		ChangesJSON:    string(changesBytes),
	})
	if err != nil {
		t.Fatalf("create doc referencing custom node: %v", err)
	}
	if _, err := pluginactions.SetEnabled(ctx, jsPlugin.ID, false, false, false); err == nil {
		t.Fatal("J18: disabling plugin whose custom node is referenced must fail without emergencyDisable")
	}
	withheld, err := pluginactions.SetEnabled(ctx, jsPlugin.ID, false, false, true)
	if err != nil || withheld.Status != "withheld" {
		t.Fatalf("J18: emergency disable should withhold cleanly, got err=%v status=%q", err, withheld.Status)
	}

	// J20: Dependent plugin blocks uninstall of its required dependency!
	_, err = pluginactions.Register(ctx, models.PluginManifest{
		ManifestVersion: 1, ID: "child-plugin", Name: "Child Plugin", Version: "1.0.0", SDK: "^1.0.0",
		Dependencies: models.PluginDependencies{Required: map[string]string{"ts-conv": "^1.0.0"}},
	}, tmpDir, scope.Actor)
	if err != nil {
		t.Fatalf("register child-plugin: %v", err)
	}
	if err := pluginactions.Uninstall(ctx, "ts-conv"); err == nil {
		t.Fatal("J20: uninstalling a plugin required by child-plugin must be blocked")
	}
}
