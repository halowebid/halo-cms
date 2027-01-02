package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/hash"
	"go.laravel.com/model"
)

func TestAdminTokenOwnerTypeCeilingT05(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	for _, typ := range []struct{ label, plural, key string }{
		{"Article", "Articles", "articles"},
		{"Page", "Pages", "pages"},
		{"Secret", "Secrets", "secrets"},
	} {
		createAndActivateType(t, auth, typ.label, typ.plural, typ.key, "collection", "", "", []models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}})
	}
	password := "writer password long enough"
	passwordHash, err := hash.Make(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	if err := models.CreatePasswordMember(ctx, models.User{Name: "Writer", Email: "ceiling@example.com", Password: passwordHash}); err != nil {
		t.Fatal(err)
	}
	user, err := model.Query[models.User]().WhereEq("email", "ceiling@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := models.CreateRole(ctx, models.Role{Key: "ceiling_initial", Name: "Initial", ManageContent: true, ContentScope: "all", AllowedTypes: []string{"articles", "pages"}})
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := models.CreateRole(ctx, models.Role{Key: "ceiling_narrow", Name: "Narrow", ManageContent: true, ContentScope: "all", AllowedTypes: []string{"pages"}})
	if err != nil {
		t.Fatal(err)
	}
	assignment, err := models.AssignRole(ctx, user.ID, initial.ID)
	if err != nil {
		t.Fatal(err)
	}
	browser := client.NewBrowser()
	browser.Post("/auth/login", url.Values{"email": {"ceiling@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	create := func(types string) string {
		t.Helper()
		response := browser.PostJSON("/dashboard/admin-tokens", map[string]any{"name": "Scoped token", "scopesCsv": "admin:read", "allowedTypesCsv": types}).AssertStatus(http.StatusCreated)
		var body struct {
			RawToken string `json:"rawToken"`
		}
		if err := json.Unmarshal([]byte(response.Body), &body); err != nil || body.RawToken == "" {
			t.Fatalf("invalid token response: %v", err)
		}
		return body.RawToken
	}
	disjoint := create("articles")
	partial := create("articles,pages")
	request := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "types_list", "arguments": map[string]any{}}}
	client.NewBrowser().WithToken(disjoint).PostJSON("/api/mcp", request).AssertOK().AssertSee(`"articles"`).AssertDontSee(`"pages"`).AssertDontSee(`"secrets"`)
	if err := models.RevokeRoleAssignment(ctx, assignment); err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, user.ID, narrow.ID); err != nil {
		t.Fatal(err)
	}
	client.NewBrowser().WithToken(disjoint).PostJSON("/api/mcp", request).AssertStatus(http.StatusForbidden).AssertDontSee(`"secrets"`).AssertDontSee(`"pages"`)
	client.NewBrowser().WithToken(partial).PostJSON("/api/mcp", request).AssertOK().AssertSee(`"pages"`).AssertDontSee(`"articles"`).AssertDontSee(`"secrets"`)
}
