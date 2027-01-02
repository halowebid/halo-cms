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

func TestAdminTokenContentMatrixCeiling(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	password := "writer password long enough"
	passwordHash, err := hash.Make(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	if err := models.CreatePasswordMember(ctx, models.User{Name: "Writer", Email: "matrix-token@example.com", Password: passwordHash}); err != nil {
		t.Fatal(err)
	}
	user, err := model.Query[models.User]().WhereEq("email", "matrix-token@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := models.CreateRole(ctx, models.Role{Key: "token_legacy", Name: "Legacy", ManageContent: true, ContentScope: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, user.ID, legacy.ID); err != nil {
		t.Fatal(err)
	}
	browser := client.NewBrowser()
	browser.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	input := map[string]any{"name": "Scoped token", "scopesCsv": "admin:read"}
	response := browser.PostJSON("/dashboard/admin-tokens", input).AssertStatus(http.StatusCreated)
	var created struct {
		Token    models.APIToken `json:"token"`
		RawToken string          `json:"rawToken"`
	}
	if err := json.Unmarshal([]byte(response.Body), &created); err != nil || created.Token.ID == "" || created.RawToken == "" {
		t.Fatalf("invalid token response: %v", err)
	}
	emptyMatrix := models.AccessScope{CanManageContent: true, ContentRoles: []models.Role{{ContentActions: map[string][]string{}}}}
	if _, _, err := intactions.CreateScopedAdminToken(ctx, user.ID, emptyMatrix, intactions.TokenOptions{}); err != models.ErrForbidden {
		t.Fatalf("empty matrix create: got %v", err)
	}
	if _, err := intactions.UpdateOwnedAdminToken(ctx, created.Token.ID, user.ID, emptyMatrix, intactions.TokenOptions{}); err != models.ErrForbidden {
		t.Fatalf("empty matrix update: got %v", err)
	}
	request := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "types_list", "arguments": map[string]any{}}}
	client.NewBrowser().WithToken(created.RawToken).PostJSON("/api/mcp", request).AssertOK()

	for _, tc := range []struct {
		name    string
		actions map[string][]string
	}{
		{"restricted", map[string][]string{"articles": {"read"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			role, err := models.CreateRole(ctx, models.Role{Key: "token_matrix_" + tc.name, Name: "Matrix " + tc.name, ContentScope: "all", ContentActions: tc.actions})
			if err != nil {
				t.Fatal(err)
			}
			assignment, err := models.AssignRole(ctx, user.ID, role.ID)
			if err != nil {
				t.Fatal(err)
			}
			browser.PostJSON("/dashboard/admin-tokens", input).AssertStatus(http.StatusForbidden)
			browser.PatchJSON("/dashboard/admin-tokens/"+created.Token.ID, input).AssertStatus(http.StatusForbidden)
			client.NewBrowser().WithToken(created.RawToken).PostJSON("/api/mcp", request).AssertStatus(http.StatusForbidden)
			if err := models.RevokeRoleAssignment(ctx, assignment); err != nil {
				t.Fatal(err)
			}
			client.NewBrowser().WithToken(created.RawToken).PostJSON("/api/mcp", request).AssertOK()
		})
	}
	fullAdmin := models.FullAccess("")
	fullAdmin.ContentRoles = []models.Role{{ContentActions: map[string][]string{}}}
	adminOptions := intactions.TokenOptions{Name: "Admin token", Scopes: []string{"admin:read"}}
	if _, _, err := intactions.CreateScopedAdminToken(ctx, user.ID, fullAdmin, adminOptions); err != nil {
		t.Fatalf("full admin create: %v", err)
	}
	if _, err := intactions.UpdateOwnedAdminToken(ctx, created.Token.ID, user.ID, fullAdmin, adminOptions); err != nil {
		t.Fatalf("full admin update: %v", err)
	}
	admin.PostJSON("/dashboard/admin-tokens", input).AssertStatus(http.StatusCreated)
}
