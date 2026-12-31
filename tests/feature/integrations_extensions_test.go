package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/aiassist"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/mcp"
	"github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
)

func TestWebhooksTypeScopingCustomHeadersRedactionAndTestDelivery(t *testing.T) {
	client, _, _ := setupDeliveryEnv(t)

	var mu sync.Mutex
	var scopedEvents []string
	var scopedHeader string
	var unscopedBody string

	srvScoped := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		scopedEvents = append(scopedEvents, r.Header.Get("X-Halo-Event"))
		scopedHeader = r.Header.Get("X-Custom-Tenant")
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srvScoped.Close()

	srvAll := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		mu.Lock()
		unscopedBody = string(buf[:n])
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srvAll.Close()

	whScoped, _, err := integrations.CreateWebhookWithOptions(client.Context(), integrations.WebhookOptions{
		Name:         "Articles Only",
		URL:          srvScoped.URL,
		Events:       []string{"entry.publish"},
		TypeKeys:     []string{"articles"},
		Headers:      map[string]string{"X-Custom-Tenant": "editorial"},
		AllowPrivate: true,
	})
	if err != nil {
		t.Fatalf("create scoped webhook: %v", err)
	}
	_, _, err = integrations.CreateWebhookWithOptions(client.Context(), integrations.WebhookOptions{
		Name:         "All Types",
		URL:          srvAll.URL,
		Events:       []string{"entry.publish"},
		AllowPrivate: true,
	})
	if err != nil {
		t.Fatalf("create unscoped webhook: %v", err)
	}

	// Event for "properties" skips articles-only hook and redacts secret fields.
	integrations.DispatchEventWithOptions(client.Context(), "entry.publish", map[string]any{
		"typeKey":      "properties",
		"documentId":   "prop-1",
		"secret_token": "do-not-leak",
		"privateNote":  "hidden",
	}, integrations.DispatchOptions{TypeKey: "properties", HTTPClient: srvAll.Client()})

	mu.Lock()
	if len(scopedEvents) != 0 {
		t.Fatalf("expected articles-only hook to skip properties event, got %v", scopedEvents)
	}
	if strings.Contains(unscopedBody, "do-not-leak") || strings.Contains(unscopedBody, "hidden") {
		t.Fatalf("expected private/secret keys redacted from webhook payload, got %s", unscopedBody)
	}
	mu.Unlock()

	// Event for "articles" reaches scoped hook with custom header.
	integrations.DispatchEventWithOptions(client.Context(), "entry.publish", map[string]any{
		"typeKey":    "articles",
		"documentId": "art-1",
	}, integrations.DispatchOptions{TypeKey: "articles", HTTPClient: srvScoped.Client()})

	mu.Lock()
	if len(scopedEvents) != 1 || scopedHeader != "editorial" {
		t.Fatalf("expected scoped delivery with custom header, events=%v header=%q", scopedEvents, scopedHeader)
	}
	mu.Unlock()

	// Test delivery sends webhook.test ping.
	status, errText, err := integrations.TestWebhook(client.Context(), whScoped.ID, srvScoped.Client())
	if err != nil || status != http.StatusNoContent || errText != "" {
		t.Fatalf("expected 204 test webhook delivery, got status=%d errText=%q err=%v", status, errText, err)
	}
}

func TestEmailTemplateRenderingValidationAndIsolatedDelivery(t *testing.T) {
	client, _, _ := setupDeliveryEnv(t)
	emails := mailtest.New(client)

	// Omitting required subject or text fails BEFORE delivery.
	if err := integrations.SendTemplatedEmail(client.Context(), "editor@example.com", "", "Body", "", nil); err == nil {
		t.Fatal("expected missing subject validation error")
	}
	if err := integrations.SendTemplatedEmail(client.Context(), "editor@example.com", "Subject", "", "<p>HTML only</p>", nil); err == nil {
		t.Fatal("expected missing plain-text body validation error")
	}
	emails.AssertNothingSent()

	// Valid template escapes HTML variables and delivers cleanly.
	if _, err := integrations.SaveEmailTemplate(client.Context(), "review.ready", "Ready: {{title}}", "Review {{title}}", "<p>Review {{title}}</p>"); err != nil {
		t.Fatalf("save template: %v", err)
	}
	err := integrations.SendTemplatedEmail(
		client.Context(),
		"editor@example.com",
		"Ready: {{title}}",
		"Review {{title}}",
		"<p>Review {{title}}</p>",
		map[string]string{"title": `<script>alert(1)</script>`},
	)
	if err != nil {
		t.Fatalf("send templated email: %v", err)
	}
	emails.AssertSent(func(m mail.Message, email *mail.Email) bool {
		return email.HasTo("editor@example.com") &&
			strings.Contains(m.HTML, "&lt;script&gt;alert(1)&lt;/script&gt;") &&
			!strings.Contains(m.HTML, "<script>")
	})
}

func TestPluginManifestValidationDependenciesCapabilitiesAndIsolatedWorker(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()

	// J02 / J13 / J16: Reject incompatible SDK, escaping path, missing renderer/historicalReader, and core route shadowing.
	badSDK := models.PluginManifest{ManifestVersion: 1, ID: "bad-sdk", Name: "Bad SDK", Version: "1.0.0", SDK: "^2.0.0"}
	if _, err := plugins.Register(ctx, badSDK, "", admin.ID); err == nil {
		t.Fatal("expected incompatible SDK rejection")
	}
	escaping := models.PluginManifest{
		ManifestVersion: 1, ID: "escape-pkg", Name: "Escape", Version: "1.0.0", SDK: "^1.0.0",
		Entries: models.PluginEntries{Server: "../outside.mjs"},
	}
	if _, err := plugins.Register(ctx, escaping, "", admin.ID); err == nil {
		t.Fatal("expected escaping path rejection")
	}
	noReader := models.PluginManifest{
		ManifestVersion: 1, ID: "no-reader", Name: "No Reader", Version: "1.0.0", SDK: "^1.0.0",
		Contributes: models.PluginContributions{
			Nodes: []models.PluginNodeContribution{{Type: "no-reader:card", SchemaVersion: 1, Renderer: "renderCard"}},
		},
	}
	if _, err := plugins.Register(ctx, noReader, "", admin.ID); err == nil {
		t.Fatal("expected missing historicalReader rejection")
	}
	shadowCore := models.PluginManifest{
		ManifestVersion: 1, ID: "shadow-route", Name: "Shadow", Version: "1.0.0", SDK: "^1.0.0",
		Contributes: models.PluginContributions{
			Routes: []models.PluginRouteContribution{{Method: "GET", Path: "/dashboard/users"}},
		},
	}
	if _, err := plugins.Register(ctx, shadowCore, "", admin.ID); err == nil {
		t.Fatal("expected core route shadowing rejection")
	}

	// J03: Dependency graph order, missing required dep, optional fallback, and cycle detection.
	baseM := models.PluginManifest{ManifestVersion: 1, ID: "base-kit", Name: "Base Kit", Version: "1.0.0", SDK: "^1.0.0"}
	depM := models.PluginManifest{
		ManifestVersion: 1, ID: "prop-card", Name: "Property Card", Version: "1.0.0", SDK: "^1.0.0",
		Dependencies: models.PluginDependencies{
			Required: map[string]string{"base-kit": "^1.0.0"},
			Optional: map[string]string{"optional-missing": "^1.0.0"},
		},
		Capabilities: []string{"migration.convert", "editor.registerNode"},
		Contributes: models.PluginContributions{
			Nodes: []models.PluginNodeContribution{{
				Type: "prop-card:listing", SchemaVersion: 1, Renderer: "renderListing", HistoricalReader: "readListingV1",
			}},
		},
	}
	pBase, err := plugins.Register(ctx, baseM, "", admin.ID)
	if err != nil {
		t.Fatalf("register base-kit: %v", err)
	}
	pCard, err := plugins.Register(ctx, depM, "", admin.ID)
	if err != nil {
		t.Fatalf("register prop-card: %v", err)
	}
	order, err := plugins.ResolveStartupOrder([]models.InstalledPlugin{pCard, pBase})
	if err != nil || len(order) != 2 || order[0] != "base-kit" || order[1] != "prop-card" {
		t.Fatalf("expected deterministic topological order [base-kit, prop-card], got %v err=%v", order, err)
	}
	// Missing required dependency fails.
	if _, err := plugins.ResolveStartupOrder([]models.InstalledPlugin{pCard}); err == nil {
		t.Fatal("expected missing required dependency error")
	}
	// Dependency cycle fails with cycle path.
	cycA := models.InstalledPlugin{ID: "cyc-a", Manifest: models.PluginManifest{Dependencies: models.PluginDependencies{Required: map[string]string{"cyc-b": "^1.0.0"}}}}
	cycB := models.InstalledPlugin{ID: "cyc-b", Manifest: models.PluginManifest{Dependencies: models.PluginDependencies{Required: map[string]string{"cyc-a": "^1.0.0"}}}}
	if _, err := plugins.ResolveStartupOrder([]models.InstalledPlugin{cycA, cycB}); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected dependency cycle error, got %v", err)
	}

	// J08: Approve initial capabilities, then upgrade with new capability -> stays pending until approved.
	pCard, err = plugins.ApproveCapabilities(ctx, pCard.ID, []string{"migration.convert", "editor.registerNode"})
	if err != nil || len(pCard.ApprovedCapabilities) != 2 || len(pCard.PendingCapabilities) != 0 {
		t.Fatalf("expected 2 approved capabilities, got %+v err=%v", pCard, err)
	}
	upgradedM := depM
	upgradedM.Version = "1.1.0"
	upgradedM.Capabilities = append(slices.Clone(depM.Capabilities), "outbound.http")
	packageDir := t.TempDir()
	upgradedM.Entries.Server = "reader.mjs"
	reader := `export function readListingV1({input}) { return {ok:true, output:{propertyId:input.id}} }`
	fixtures := `[{"input":{"type":"prop-card:listing","schemaVersion":1,"id":"villa"},"output":{"propertyId":"villa"}}]`
	if err := os.WriteFile(filepath.Join(packageDir, upgradedM.Entries.Server), []byte(reader), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, "node-fixtures.json"), []byte(fixtures), 0o600); err != nil {
		t.Fatal(err)
	}
	pCard, err = plugins.Register(ctx, upgradedM, packageDir, admin.ID)
	if err != nil {
		t.Fatalf("upgrade plugin: %v", err)
	}
	if slices.Contains(pCard.ApprovedCapabilities, "outbound.http") || !slices.Contains(pCard.PendingCapabilities, "outbound.http") {
		t.Fatalf("expected new outbound.http capability held pending on upgrade, got approved=%v pending=%v", pCard.ApprovedCapabilities, pCard.PendingCapabilities)
	}

	// J20: Cannot uninstall base-kit while prop-card depends on it.
	if err := plugins.Uninstall(ctx, "base-kit"); err == nil {
		t.Fatal("expected uninstall blocked while dependent exists")
	}

	// J01 / J05 / J07 / J09 / J10 / B45: Isolated Node.js worker boundary with equivalent JS and compiled TS fixtures.
	tmpDir := t.TempDir()
	jsConverter := `export function convert(env) {
  return {
    ok: true,
    output: {
      nodeType: "prop-card:listing",
      propertyId: String(env.input.id ?? ""),
      destination: env.destination,
      leakedSecret: process.env.SETUP_TOKEN ?? null,
    },
    diagnostics: env.input.id ? [] : ["missing_property_id"],
  };
}
`
	// Compiled TypeScript ESM fixture emitting identical runtime contract.
	tsCompiledConverter := `export function convert(env) {
  const rawId = env.input && env.input.id !== undefined ? String(env.input.id) : "";
  return {
    ok: true,
    output: {
      nodeType: "prop-card:listing",
      propertyId: rawId,
      destination: env.destination,
      leakedSecret: process.env.SETUP_TOKEN ?? null,
    },
    diagnostics: rawId.length > 0 ? [] : ["missing_property_id"],
  };
}
`
	hangWorker := `export async function convert() { await new Promise((r) => setTimeout(r, 5000)); return { ok: true }; }`
	if err := os.WriteFile(filepath.Join(tmpDir, "js-converter.mjs"), []byte(jsConverter), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "ts-converter.mjs"), []byte(tsCompiledConverter), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "hang.mjs"), []byte(hangWorker), 0o600); err != nil {
		t.Fatal(err)
	}

	// J10: Worker refuses execution while server worker is disabled.
	_, err = plugins.InvokeWorker(ctx, pCard, tmpDir, "js-converter.mjs", "migration.convert", plugins.WorkerInvocation{
		RequestID: "r0", Handler: "convert", Destination: "site-a", Input: map[string]any{"id": 421},
	}, time.Second)
	if !errors.Is(err, plugins.ErrWorkerDisabled) {
		t.Fatalf("expected ErrWorkerDisabled, got %v", err)
	}

	// Enable base-kit and prop-card with server worker opt-in.
	_, _ = plugins.SetEnabled(ctx, "base-kit", true, false, false)
	pCard, err = plugins.SetEnabled(ctx, pCard.ID, true, true, false)
	if err != nil {
		t.Fatalf("enable prop-card: %v", err)
	}

	// J07: Unapproved capability rejected before spawning worker.
	_, err = plugins.InvokeWorker(ctx, pCard, tmpDir, "js-converter.mjs", "outbound.http", plugins.WorkerInvocation{
		RequestID: "r-cap", Handler: "convert", Destination: "site-a", Input: map[string]any{"id": 421},
	}, time.Second)
	if !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for unapproved capability, got %v", err)
	}

	// J01 & J05: Equivalent JS and compiled TS fixtures produce identical output with zero host env leakage.
	t.Setenv("SETUP_TOKEN", "top-secret-host-token")
	resJS, err := plugins.InvokeWorker(ctx, pCard, tmpDir, "js-converter.mjs", "migration.convert", plugins.WorkerInvocation{
		RequestID: "r-js", Handler: "convert", Destination: "site-a", Input: map[string]any{"id": 421},
	}, 2*time.Second)
	if err != nil || !resJS.OK {
		t.Fatalf("JS worker failed: res=%+v err=%v", resJS, err)
	}
	resTS, err := plugins.InvokeWorker(ctx, pCard, tmpDir, "ts-converter.mjs", "migration.convert", plugins.WorkerInvocation{
		RequestID: "r-ts", Handler: "convert", Destination: "site-a", Input: map[string]any{"id": 421},
	}, 2*time.Second)
	if err != nil || !resTS.OK {
		t.Fatalf("compiled TS worker failed: res=%+v err=%v", resTS, err)
	}
	rawJS, _ := json.Marshal(resJS)
	rawTS, _ := json.Marshal(resTS)
	if string(rawJS) != string(rawTS) {
		t.Fatalf("expected identical JS and compiled TS worker outputs, js=%s ts=%s", rawJS, rawTS)
	}
	if resJS.Output["leakedSecret"] != nil {
		t.Fatalf("worker inherited host SETUP_TOKEN secret: %+v", resJS.Output)
	}

	// J09: Hung worker is bounded by timeout.
	_, err = plugins.InvokeWorker(ctx, pCard, tmpDir, "hang.mjs", "migration.convert", plugins.WorkerInvocation{
		RequestID: "r-hang", Handler: "convert", Destination: "site-a", Input: map[string]any{},
	}, 150*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("expected deadline error from hung worker, got %v", err)
	}

	// Admin plugins JSON endpoint works cleanly.
	auth.Get("/dashboard/plugins").AssertOK().AssertSee("prop-card")
}

type fakeAIProvider struct {
	proposal aiassist.SchemaProposal
	fail     error
}

func (f fakeAIProvider) ProposeFields(_ context.Context, _ string) (aiassist.SchemaProposal, error) {
	if f.fail != nil {
		return aiassist.SchemaProposal{}, f.fail
	}
	return f.proposal, nil
}

func (f fakeAIProvider) TranslateStrings(_ context.Context, _, targetLocale string, texts map[string]string) (map[string]string, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	out := make(map[string]string, len(texts))
	for k, v := range texts {
		out[k] = "[" + targetLocale + "] " + v
	}
	return out, nil
}

func TestScopedCMSMCPServerAndProviderGatedAIAssist(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	pt := createAndActivateType(t, auth, "Property", "Properties", "properties", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "featured", Label: "Featured", Kind: "boolean", Localized: true},
		{
			Key: "rooms", Label: "Rooms", Kind: "repeater", Localized: true,
			Fields: []models.Field{
				{Key: "room_name", Label: "Room name", Kind: "text", Required: true},
				{Key: "beds", Label: "Beds", Kind: "integer"},
			},
		},
	})
	fieldIDs := map[string]string{}
	var roomNameID, bedsID string
	for _, f := range pt.Fields {
		fieldIDs[f.Key] = f.ID
		if f.Key == "rooms" {
			for _, sf := range f.Fields {
				if sf.Key == "room_name" {
					roomNameID = sf.ID
				}
				if sf.Key == "beds" {
					bedsID = sf.ID
				}
			}
		}
	}

	// X09: Content token rejected on /api/mcp; read-only admin token sees only read tools and cannot write.
	_, contentRaw, _ := integrations.CreateToken(client.Context(), "Content Only", []string{"content:read"}, admin.ID)
	client.WithHeader("Authorization", "Bearer "+contentRaw).PostJSON("/api/mcp", mcp.RPCRequest{
		JSONRPC: "2.0", ID: 1, Method: "tools/list",
	}).AssertStatus(http.StatusForbidden)

	_, readAdminRaw, _ := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "MCP Reader", Audience: models.TokenAudienceAdmin, Scopes: []string{"admin:read"}, Creator: admin.ID,
	})
	readMCP := client.WithHeader("Authorization", "Bearer "+readAdminRaw)
	readMCP.PostJSON("/api/mcp", mcp.RPCRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list"}).
		AssertOK().AssertSee("content_list").AssertDontSee("content_create").AssertDontSee("content_publish")
	readMCP.PostJSON("/api/mcp", mcp.RPCRequest{
		JSONRPC: "2.0", ID: 2, Method: "tools/call",
		Params: map[string]any{"name": "content_create", "arguments": map[string]any{"typeKey": "properties", "data": map[string]any{"title": "Blocked"}}},
	}).AssertOK().AssertSee("-32003")

	pubTok, pubAdminRaw, _ := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "MCP Publisher", Audience: models.TokenAudienceAdmin, Scopes: []string{"admin:read", "admin:write", "content:publish"}, Creator: admin.ID,
	})
	pubMCP := client.WithHeader("Authorization", "Bearer "+pubAdminRaw)
	pubMCP.PostJSON("/api/mcp", mcp.RPCRequest{JSONRPC: "2.0", ID: 3, Method: "tools/list"}).
		AssertOK().AssertSee("content_create").AssertSee("content_publish")

	// Create English entry with repeater row ID "en-row-1".
	createResp := pubMCP.PostJSON("/api/mcp", mcp.RPCRequest{
		JSONRPC: "2.0", ID: 4, Method: "tools/call",
		Params: map[string]any{
			"name": "content_create",
			"arguments": map[string]any{
				"typeKey": "properties",
				"locale":  "en",
				"data": map[string]any{
					"title":    "Garden House",
					"featured": true,
					"rooms": []map[string]any{
						{"id": "en-row-1", "values": map[string]any{roomNameID: "Master Suite", bedsID: 2}},
					},
				},
			},
		},
	})
	createResp.AssertOK().AssertSee("documentId")
	var createRPC struct {
		Result struct {
			DocumentID string `json:"documentId"`
		} `json:"result"`
	}
	_ = json.Unmarshal([]byte(createResp.Body), &createRPC)
	docID := createRPC.Result.DocumentID

	// X09: Creating French locale reusing English nested component ID "en-row-1" is REJECTED.
	pubMCP.PostJSON("/api/mcp", mcp.RPCRequest{
		JSONRPC: "2.0", ID: 5, Method: "tools/call",
		Params: map[string]any{
			"name": "content_update",
			"arguments": map[string]any{
				"typeKey":    "properties",
				"documentId": docID,
				"locale":     "fr",
				"data": map[string]any{
					"title": "Maison de Jardin",
					"rooms": []map[string]any{
						{"id": "en-row-1", "values": map[string]any{roomNameID: "Suite"}},
					},
				},
			},
		},
	}).AssertOK().AssertSee("-32602").AssertSee("cannot reuse nested component row ID")

	// Revoke admin token -> immediate 401.
	_ = integrations.RevokeToken(client.Context(), pubTok.ID)
	pubMCP.PostJSON("/api/mcp", mcp.RPCRequest{JSONRPC: "2.0", ID: 6, Method: "tools/list"}).AssertStatus(http.StatusUnauthorized)

	// X08: AI schema assistant requires configured provider, validates without mutating DB.
	if _, err := aiassist.ProposeSchema(client.Context(), nil, "Blog"); !errors.Is(err, aiassist.ErrProviderUnavailable) {
		t.Fatalf("expected ErrProviderUnavailable for nil provider, got %v", err)
	}
	proposal, err := aiassist.ProposeSchema(client.Context(), fakeAIProvider{
		proposal: aiassist.SchemaProposal{
			Label: "Case Study", Plural: "Case Studies", Key: "case_studies", Kind: "collection",
			Fields: []models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}},
		},
	}, "Case study")
	if err != nil || proposal.Key != "case_studies" {
		t.Fatalf("expected validated schema proposal, got %+v err=%v", proposal, err)
	}

	// X07 & B43: AI translation preserves booleans/numbers/repeater order, never publishes, and rejects concurrent edits.
	adminScope := models.FullAccess("staff:" + admin.ID)
	if _, err := aiassist.TranslateDraft(client.Context(), fakeAIProvider{}, adminScope, pt.ID, docID, "fr", ""); err != nil {
		t.Fatalf("translate draft: %v", err)
	}
	frEntry, err := entries.Get(client.Context(), adminScope, pt.ID, docID, "fr")
	if err != nil {
		t.Fatalf("load translated French draft: %v", err)
	}
	if frEntry.PublishedID != "" {
		t.Fatal("expected AI translation to remain a private draft, not published")
	}
	if string(frEntry.Values[fieldIDs["title"]]) != `"[fr] Garden House"` || string(frEntry.Values[fieldIDs["featured"]]) != "true" {
		t.Fatalf("expected translated title and preserved boolean, got %+v", frEntry.Values)
	}
	if !strings.Contains(string(frEntry.Values[fieldIDs["rooms"]]), `[fr] Master Suite`) || !strings.Contains(string(frEntry.Values[fieldIDs["rooms"]]), `"2"`) && !strings.Contains(string(frEntry.Values[fieldIDs["rooms"]]), `:2`) {
		t.Fatalf("expected translated room name and preserved integer beds, got %s", frEntry.Values[fieldIDs["rooms"]])
	}
	// B43: Stale expectedTargetDraft is rejected with ErrConflict so editor text is never overwritten.
	if _, err := aiassist.TranslateDraft(client.Context(), fakeAIProvider{}, adminScope, pt.ID, docID, "fr", "stale-draft-id"); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict on stale target translation, got %v", err)
	}
}
