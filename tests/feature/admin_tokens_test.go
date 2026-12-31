package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	intactions "github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/hash"
	"go.laravel.com/model"
)

func TestScopedAdminTokensIssuerCeilingOwnerRegenerationAndLiveRevocation(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)

	// Create two post types: articles (permitted for editor) and secrets (not permitted).
	_ = createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	_ = createAndActivateType(t, auth, "Secret", "Secrets", "secrets", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})

	// Create an Editor role limited to articles, with ManageContent + PublishContent (no FullAdmin).
	editorRole, err := models.CreateRole(client.Context(), models.Role{
		Key:            "article-editor",
		Name:           "Article Editor",
		ManageContent:  true,
		PublishContent: true,
		ContentScope:   "all",
		AllowedTypes:   []string{"articles"},
	})
	if err != nil {
		t.Fatalf("create editor role: %v", err)
	}
	// Create a second narrower role without publish permission for later downgrade check.
	readerRole, err := models.CreateRole(client.Context(), models.Role{
		Key:           "article-writer",
		Name:          "Article Writer",
		ManageContent: true,
		ContentScope:  "all",
		AllowedTypes:  []string{"articles"},
	})
	if err != nil {
		t.Fatalf("create writer role: %v", err)
	}

	// Provision non-admin password member and assign the editor role.
	const editorPass = "editor password long enough"
	pwHash, err := hash.Make(client.Context(), editorPass)
	if err != nil {
		t.Fatal(err)
	}
	if err := models.CreatePasswordMember(client.Context(), models.User{
		Name:     "Rina Editor",
		Email:    "rina@example.com",
		Password: pwHash,
	}); err != nil {
		t.Fatal(err)
	}
	editorUser, err := model.Query[models.User]().WhereEq("email", "rina@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	assignID, err := models.AssignRole(client.Context(), editorUser.ID, editorRole.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Sign in as editor using password login so session carries access_key!
	client.Post("/auth/login", url.Values{
		"email":    {"rina@example.com"},
		"password": {editorPass},
	}).AssertRedirect("/dashboard")

	// 1. Issuer-ceiling check (T04 / R05):
	// Forging an unrestricted type list (omitting allowedTypesCsv when issuer is restricted to articles) is rejected!
	client.PostJSON("/dashboard/admin-tokens", map[string]any{
		"name":      "Forged Unrestricted Token",
		"scopesCsv": "admin:read,admin:write",
	}).AssertStatus(http.StatusForbidden)

	// Forging access to `secrets` type outside issuer's allowed types is rejected!
	client.PostJSON("/dashboard/admin-tokens", map[string]any{
		"name":            "Forged Secrets Token",
		"scopesCsv":       "admin:read",
		"allowedTypesCsv": "secrets",
	}).AssertStatus(http.StatusForbidden)

	// Forging transfer:push (admin-only scope) is rejected!
	client.PostJSON("/dashboard/admin-tokens", map[string]any{
		"name":            "Forged Transfer Token",
		"scopesCsv":       "transfer:push",
		"allowedTypesCsv": "articles",
	}).AssertStatus(http.StatusForbidden)

	// Valid scoped admin token within issuer's ceiling succeeds!
	createResp := client.PostJSON("/dashboard/admin-tokens", map[string]any{
		"name":            "Rina MCP Token",
		"scopesCsv":       "admin:read,admin:write,content:publish",
		"allowedTypesCsv": "articles",
	}).AssertStatus(http.StatusCreated)
	var created struct {
		Token    models.APIToken `json:"token"`
		RawToken string          `json:"rawToken"`
	}
	if err := json.Unmarshal([]byte(createResp.Body), &created); err != nil {
		t.Fatalf("decode token response: %v", err)
	}
	if created.Token.OwnerSubject != editorUser.ID || created.RawToken == "" {
		t.Fatalf("expected owner-bound token, got %+v", created)
	}

	// 2. Audience isolation (T08): admin token works on /api/mcp, rejected on Content API /api/v2/articles!
	authTok, err := intactions.AuthenticateTokenForAudience(client.Context(), created.RawToken, models.TokenAudienceAdmin, "content:publish")
	if err != nil {
		t.Fatalf("expected admin token to authenticate with content:publish: %v", err)
	}
	if len(authTok.AllowedTypes) != 1 || authTok.AllowedTypes[0] != "articles" {
		t.Fatalf("unexpected allowed types: %+v", authTok.AllowedTypes)
	}
	if _, err := intactions.AuthenticateTokenForAudience(client.Context(), created.RawToken, models.TokenAudienceContent, "content:read"); err != models.ErrForbidden {
		t.Fatalf("expected admin token rejected on content audience, got %v", err)
	}

	// 3. Owner-only regeneration (T05): another user (even installation admin!) CANNOT regenerate Rina's personal token!
	auth.PostJSON("/dashboard/admin-tokens/"+created.Token.ID+"/regenerate", map[string]any{}).AssertStatus(http.StatusForbidden)

	// Owner Rina CAN regenerate her own token; old secret fails, new secret works!
	regenResp := client.PostJSON("/dashboard/admin-tokens/"+created.Token.ID+"/regenerate", map[string]any{}).AssertOK()
	var regenOut struct {
		RawToken string `json:"rawToken"`
	}
	_ = json.Unmarshal([]byte(regenResp.Body), &regenOut)
	if regenOut.RawToken == "" || regenOut.RawToken == created.RawToken {
		t.Fatalf("expected rotated raw token, got %+v", regenOut)
	}
	if _, err := intactions.AuthenticateTokenForAudience(client.Context(), created.RawToken, models.TokenAudienceAdmin, "admin:read"); err == nil {
		t.Fatal("old raw token must fail immediately after regeneration")
	}
	if _, err := intactions.AuthenticateTokenForAudience(client.Context(), regenOut.RawToken, models.TokenAudienceAdmin, "content:publish"); err != nil {
		t.Fatalf("new rotated token should authenticate: %v", err)
	}

	// 4. Live owner-downgrade ceiling enforcement (T05 / R04):
	// Downgrade Rina from Editor (publish) to Writer (no publish) -> token immediately loses content:publish on next request!
	if err := models.RevokeRoleAssignment(client.Context(), assignID); err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), editorUser.ID, readerRole.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := intactions.AuthenticateTokenForAudience(client.Context(), regenOut.RawToken, models.TokenAudienceAdmin, "content:publish"); err != models.ErrForbidden {
		t.Fatalf("expected downgraded owner's token to lose content:publish immediately, got %v", err)
	}
	// Still retains admin:read & admin:write from writer role!
	if _, err := intactions.AuthenticateTokenForAudience(client.Context(), regenOut.RawToken, models.TokenAudienceAdmin, "admin:read"); err != nil {
		t.Fatalf("expected downgraded owner's token to retain admin:read: %v", err)
	}

	// 5. Owner deactivation immediately invalidates their admin token on the very next request!
	if err := models.UpdatePasswordMember(client.Context(), editorUser.ID, editorUser.Name, models.MemberInactive); err != nil {
		t.Fatal(err)
	}
	if _, err := intactions.AuthenticateTokenForAudience(client.Context(), regenOut.RawToken, models.TokenAudienceAdmin, "admin:read"); err != models.ErrNotFound {
		t.Fatalf("expected deactivated owner's token to fail immediately with ErrNotFound, got %v", err)
	}
}

func TestTokenUpdateClearingCustomGrantsAndOwnerCeilingT03T05(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	ctx := client.Context()

	// 1. T03: Create a Content API token with custom grants, then PATCH it to standard read-only scopes with empty grantsJson.
	customTok, rawCustom, err := intactions.CreateTokenWithOptions(ctx, intactions.TokenOptions{
		Name:     "Custom Grant Token",
		Audience: models.TokenAudienceContent,
		Grants:   map[string][]string{"articles": {"read", "create"}},
		Creator:  "staff:admin",
	})
	if err != nil {
		t.Fatalf("create custom token: %v", err)
	}
	authedBefore, err := intactions.AuthenticateToken(ctx, rawCustom, "")
	if err != nil || !intactions.TokenAllows(authedBefore, "articles", "create") {
		t.Fatalf("expected custom create grant to work before update: err=%v tok=%+v", err, authedBefore)
	}

	patchRes := auth.WithHeader("Accept", "application/json").PatchJSON("/dashboard/integrations/tokens/"+customTok.ID, map[string]any{
		"name":       "Read-Only Token",
		"scopesCsv":  "content:read",
		"grantsJson": "",
	}).AssertOK()
	var patchBody struct {
		Token models.APIToken `json:"token"`
	}
	if err := json.Unmarshal([]byte(patchRes.Body), &patchBody); err != nil {
		t.Fatalf("decode patched token: %v body=%s", err, patchRes.Body)
	}
	if patchBody.Token.Name != "Read-Only Token" || len(patchBody.Token.Grants) != 0 {
		t.Fatalf("T03: expected custom grants cleared when switching to read-only, got %+v", patchBody.Token)
	}
	// Stale custom create grant must NO LONGER work!
	authedAfter, err := intactions.AuthenticateToken(ctx, rawCustom, "")
	if err != nil {
		t.Fatalf("T03: updated token should still authenticate: %v", err)
	}
	if intactions.TokenAllows(authedAfter, "articles", "create") {
		t.Fatal("T03: stale custom create grant must not survive switching to read-only scopes")
	}
	if !intactions.TokenAllows(authedAfter, "articles", "read") {
		t.Fatalf("T03: read-only grant should succeed: %+v", authedAfter)
	}

	// 2. T05: Owner-bound admin token PATCH enforces ownership & issuer ceiling!
	hashed, err := hash.Make(ctx, "writer-strong-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if err := models.CreatePasswordMember(ctx, models.User{Name: "Writer One", Email: "writer1@example.com", Password: hashed}); err != nil {
		t.Fatal(err)
	}
	if err := models.CreatePasswordMember(ctx, models.User{Name: "Writer Two", Email: "writer2@example.com", Password: hashed}); err != nil {
		t.Fatal(err)
	}
	writer1, err := model.Query[models.User]().WhereEq("email", "writer1@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	writer2, err := model.Query[models.User]().WhereEq("email", "writer2@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	writerRole, err := models.CreateRole(ctx, models.Role{
		Key: "tok_writer", Name: "Token Writer", ManageContent: true, PublishContent: false, ContentScope: "own", AllowedTypes: []string{"articles"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, writer1.ID, writerRole.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, writer2.ID, writerRole.ID); err != nil {
		t.Fatal(err)
	}

	b1 := client.NewBrowser()
	b1.Post("/auth/login", url.Values{"email": {"writer1@example.com"}, "password": {"writer-strong-password-123"}}).AssertRedirect("/dashboard")
	b2 := client.NewBrowser()
	b2.Post("/auth/login", url.Values{"email": {"writer2@example.com"}, "password": {"writer-strong-password-123"}}).AssertRedirect("/dashboard")

	createRes := b1.PostJSON("/dashboard/admin-tokens", map[string]any{
		"name":            "Writer1 Token",
		"scopesCsv":       "admin:read",
		"allowedTypesCsv": "articles",
	}).AssertStatus(http.StatusCreated)
	var created struct {
		Token models.APIToken `json:"token"`
	}
	if err := json.Unmarshal([]byte(createRes.Body), &created); err != nil {
		t.Fatal(err)
	}

	// Owner can update within ceiling (add content:write on articles).
	b1.PatchJSON("/dashboard/admin-tokens/"+created.Token.ID, map[string]any{
		"name":            "Writer1 Updated",
		"scopesCsv":       "admin:read,content:write",
		"allowedTypesCsv": "articles",
	}).AssertOK().AssertSee("Writer1 Updated")

	// Owner CANNOT escalate beyond ceiling (content:publish or disallowed type "pages").
	b1.PatchJSON("/dashboard/admin-tokens/"+created.Token.ID, map[string]any{
		"name":            "Escalate Publish",
		"scopesCsv":       "content:publish",
		"allowedTypesCsv": "articles",
	}).AssertStatus(http.StatusForbidden)
	b1.PatchJSON("/dashboard/admin-tokens/"+created.Token.ID, map[string]any{
		"name":            "Escalate Type",
		"scopesCsv":       "admin:read",
		"allowedTypesCsv": "pages",
	}).AssertStatus(http.StatusForbidden)

	// Different non-admin user CANNOT edit Writer1's token.
	b2.PatchJSON("/dashboard/admin-tokens/"+created.Token.ID, map[string]any{
		"name":            "Hijacked",
		"scopesCsv":       "admin:read",
		"allowedTypesCsv": "articles",
	}).AssertStatus(http.StatusForbidden)
}
