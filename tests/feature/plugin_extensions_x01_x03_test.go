package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	pluginactions "github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestPluginLifecycleServerAndAdminExtensionPointsX01ToX03(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	adminScope := models.FullAccess("staff:" + admin.ID)

	// Prepare a disposable Node ESM server plugin artifact on disk.
	artifactRoot := t.TempDir()
	serverFile := filepath.Join(artifactRoot, "server.mjs")
	serverSrc := `
export async function handlePublishNote(env) {
  return {
    ok: true,
    output: {
      handledBy: env.pluginId,
      echo: env.input.note ?? "",
      hasHostEnv: Boolean(process.env.APP_KEY || process.env.DATABASE_URL),
    },
  };
}
`
	if err := os.WriteFile(serverFile, []byte(serverSrc), 0o600); err != nil {
		t.Fatalf("write server.mjs: %v", err)
	}

	// Seed a CMS article so we can prove disabling a plugin never deletes stored content (X01).
	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	vals, _ := json.Marshal(map[string]any{articlePT.Fields[0].ID: "Preserved Content Entry"})
	auth.Post("/dashboard/content/"+articlePT.ID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "operationId": {"x01-content-1"}, "changesJson": {string(vals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articlePT.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	// 1. Register plugin with routes, translated menu item, widget, document action, and custom field (X01-X03).
	manifest := models.PluginManifest{
		ManifestVersion: 1,
		ID:              "acme-editorial",
		Name:            "Acme Editorial Tools",
		Version:         "1.0.0",
		SDK:             "^1.0.0",
		Entries:         models.PluginEntries{Server: "server.mjs"},
		Capabilities:    []string{"routes.register"},
		Contributes: models.PluginContributions{
			Routes: []models.PluginRouteContribution{
				{
					Method:             "POST",
					Path:               "/plugins/acme-editorial/note",
					Handler:            "handlePublishNote",
					RequiredPermission: "publish_content",
				},
			},
			AdminMenuItems: []models.PluginAdminMenuItem{
				{
					ID:                 "acme-menu",
					Label:              "Editorial Insights",
					Translations:       map[string]string{"en": "Editorial Insights", "fr": "Apercus Editoriaux"},
					Path:               "/dashboard/plugins/acme-editorial",
					RequiredPermission: "manage_content",
				},
			},
			DashboardWidgets: []models.PluginWidgetContribution{
				{
					ID:                 "acme-widget",
					Title:              "Release Pulse",
					Translations:       map[string]string{"en": "Release Pulse", "fr": "Pouls des Publications"},
					RequiredPermission: "manage_content",
				},
			},
			DocumentActions: []models.PluginDocumentAction{
				{
					ID:                 "acme-approve",
					Label:              "Approve via Acme",
					Translations:       map[string]string{"en": "Approve via Acme", "fr": "Approuver via Acme"},
					Handler:            "approveAction",
					RequiredPermission: "admin",
				},
			},
			CustomFields: []models.PluginCustomField{
				{
					Key:          "acme_color",
					Label:        "Brand Color",
					Translations: map[string]string{"en": "Brand Color", "fr": "Couleur de Marque"},
					ValueType:    "string",
				},
			},
		},
	}

	installed, err := pluginactions.Register(ctx, manifest, artifactRoot, adminScope.Actor)
	if err != nil {
		t.Fatalf("register plugin: %v", err)
	}
	if _, err := pluginactions.ApproveCapabilities(ctx, installed.ID, []string{"routes.register"}); err != nil {
		t.Fatalf("approve capabilities: %v", err)
	}
	if _, err := pluginactions.SetEnabled(ctx, installed.ID, true, true, false); err != nil {
		t.Fatalf("enable plugin: %v", err)
	}

	// X03: Duplicate extension registration by another plugin must be rejected!
	dupManifest := models.PluginManifest{
		ManifestVersion: 1,
		ID:              "acme-conflict",
		Name:            "Conflicting Plugin",
		Version:         "1.0.0",
		SDK:             "^1.0.0",
		Contributes: models.PluginContributions{
			AdminMenuItems: []models.PluginAdminMenuItem{
				{ID: "acme-menu", Label: "Hijack Menu", Path: "/dashboard/plugins/acme-conflict"},
			},
		},
	}
	if _, err := pluginactions.Register(ctx, dupManifest, artifactRoot, adminScope.Actor); err == nil {
		t.Fatalf("expected duplicate adminMenuItems ID registration to fail")
	}

	// X01: Lifecycle manager runs startup ONCE, rejects invalid config before serving, and releases on shutdown.
	allPlugins, _ := pluginactions.List(ctx)
	badMgr := pluginactions.NewLifecycleManager()
	badMgr.Register("acme-editorial", pluginactions.PluginLifecycleHooks{
		ValidateConfig: func() error { return errors.New("missing api key") },
	})
	if _, err := badMgr.Bootstrap(ctx, allPlugins); err == nil {
		t.Fatalf("expected invalid plugin config to fail bootstrap before serving traffic")
	}

	startCount, shutCount := 0, 0
	mgr := pluginactions.NewLifecycleManager()
	mgr.Register("acme-editorial", pluginactions.PluginLifecycleHooks{
		Bootstrap: func(context.Context) error { startCount++; return nil },
		Shutdown:  func(context.Context) error { shutCount++; return nil },
	})
	if _, err := mgr.Bootstrap(ctx, allPlugins); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	// Second bootstrap is idempotent (startup runs once per app lifecycle).
	if _, err := mgr.Bootstrap(ctx, allPlugins); err != nil {
		t.Fatalf("bootstrap 2: %v", err)
	}
	if startCount != 1 {
		t.Fatalf("expected startup hook to run once, got %d", startCount)
	}
	if err := mgr.Shutdown(ctx); err != nil || shutCount != 1 {
		t.Fatalf("expected shutdown hook to run once, got count=%d err=%v", shutCount, err)
	}

	// X03: Translations + fallback language (fr-CA -> fr, de -> en fallback).
	frRes := auth.Get("/dashboard/plugins/extensions?locale=fr-CA").AssertOK()
	frRes.AssertSee("Apercus Editoriaux").AssertSee("Pouls des Publications").AssertSee("Approuver via Acme").AssertSee("Couleur de Marque")

	deFallbackRes := auth.Get("/dashboard/plugins/extensions?locale=de").AssertOK()
	deFallbackRes.AssertSee("Editorial Insights").AssertSee("Release Pulse").AssertSee("Brand Color")

	// X03: Restricted role (ManageContent only, NOT admin/publish):
	//  - Does NOT see admin-only document action "acme-approve"
	//  - Direct server-side POST to /dashboard/plugins/acme-editorial/actions/acme-approve returns 403!
	editorRole, _ := models.CreateRole(ctx, models.Role{
		Key: "plugin_editor", Name: "Plugin Editor", ManageContent: true, ContentScope: "all",
	})
	hashed, _ := hash.Make(ctx, "editor-strong-password-123")
	_ = models.CreatePasswordMember(ctx, models.User{Name: "Editor", Email: "plugineditor@example.com", Password: hashed})
	editorUser, _ := model.Query[models.User]().WhereEq("email", "plugineditor@example.com").First(ctx)
	_, _ = models.AssignRole(ctx, editorUser.ID, editorRole.ID)
	editorClient := client.NewBrowser()
	editorClient.Post("/auth/login", url.Values{
		"email":    {"plugineditor@example.com"},
		"password": {"editor-strong-password-123"},
	}).AssertRedirect("/dashboard")

	editorExt := editorClient.Get("/dashboard/plugins/extensions?locale=en").AssertOK()
	editorExt.AssertSee("Editorial Insights").AssertDontSee("acme-approve")
	editorClient.Post("/dashboard/plugins/acme-editorial/actions/acme-approve", nil).AssertStatus(http.StatusForbidden)
	auth.Post("/dashboard/plugins/acme-editorial/actions/acme-approve", nil).AssertOK().AssertSee(`"ok":true`)

	// X02: Server route extension enforces AccessScope permission & custom policy BEFORE executing worker!
	editorScope := models.AccessScope{Actor: "staff:" + editorUser.ID, CanManageContent: true}
	if _, err := pluginactions.InvokePluginRoute(ctx, "acme-editorial", "POST", "/plugins/acme-editorial/note", editorScope, map[string]any{"note": "nope"}, artifactRoot, nil); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("expected forbidden for non-publisher calling publish_content plugin route, got %v", err)
	}
	policyDenied := func(context.Context, models.AccessScope, map[string]any) error { return models.ErrForbidden }
	if _, err := pluginactions.InvokePluginRoute(ctx, "acme-editorial", "POST", "/plugins/acme-editorial/note", adminScope, map[string]any{"note": "blocked"}, artifactRoot, policyDenied); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("expected custom route policy denial to return ErrForbidden, got %v", err)
	}
	workerRes, err := pluginactions.InvokePluginRoute(ctx, "acme-editorial", "POST", "/plugins/acme-editorial/note", adminScope, map[string]any{"note": "hello-x02"}, artifactRoot, nil)
	if err != nil || !workerRes.OK || workerRes.Output["echo"] != "hello-x02" || workerRes.Output["hasHostEnv"] != false {
		t.Fatalf("expected authorized isolated worker route to succeed without host env, got res=%+v err=%v", workerRes, err)
	}

	// X01: Disable plugin -> its routes and admin controls disappear, while stored CMS content stays intact!
	if _, err := pluginactions.SetEnabled(ctx, installed.ID, false, false, false); err != nil {
		t.Fatalf("disable plugin: %v", err)
	}
	auth.Get("/dashboard/plugins/extensions?locale=en").AssertOK().AssertDontSee("Editorial Insights").AssertDontSee("acme-approve")
	auth.Post("/dashboard/plugins/acme-editorial/actions/acme-approve", nil).AssertStatus(http.StatusNotFound)
	if _, err := pluginactions.InvokePluginRoute(ctx, "acme-editorial", "POST", "/plugins/acme-editorial/note", adminScope, map[string]any{"note": "after-disable"}, artifactRoot, nil); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected disabled plugin route to return ErrNotFound, got %v", err)
	}
	preserved, err := entries.Get(ctx, adminScope, articlePT.ID, docID, "")
	if err != nil || preserved.Title != "Preserved Content Entry" {
		t.Fatalf("disabling plugin must not delete stored content: err=%v entry=%+v", err, preserved)
	}
}
