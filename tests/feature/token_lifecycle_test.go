package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestTokenLifecycleT06T07HTTP(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	issued := auth.PostJSON("/dashboard/admin-tokens", map[string]string{
		"name": "Lifecycle token", "scopesCsv": "admin:read",
	}).AssertStatus(http.StatusCreated)
	var token struct {
		Token    models.APIToken `json:"token"`
		RawToken string          `json:"rawToken"`
	}
	if err := json.Unmarshal([]byte(issued.Body), &token); err != nil || token.Token.ID == "" || token.RawToken == "" {
		t.Fatalf("invalid issuance response: %v", err)
	}
	request := map[string]string{"jsonrpc": "2.0", "id": "1", "method": "tools/list"}
	client.WithHeader("Authorization", "Bearer "+token.RawToken).PostJSON("/api/mcp", request).AssertOK()

	rotated := auth.PostJSON("/dashboard/admin-tokens/"+token.Token.ID+"/regenerate", map[string]string{}).AssertOK()
	var replacement struct {
		RawToken string `json:"rawToken"`
	}
	if err := json.Unmarshal([]byte(rotated.Body), &replacement); err != nil || replacement.RawToken == "" || replacement.RawToken == token.RawToken {
		t.Fatalf("invalid regeneration response: %v", err)
	}
	client.WithHeader("Authorization", "Bearer "+token.RawToken).PostJSON("/api/mcp", request).AssertStatus(http.StatusUnauthorized)
	client.WithHeader("Authorization", "Bearer "+replacement.RawToken).PostJSON("/api/mcp", request).AssertOK()
	auth.PostJSON("/dashboard/admin-tokens/"+token.Token.ID+"/revoke", map[string]string{}).AssertOK()
	client.WithHeader("Authorization", "Bearer "+replacement.RawToken).PostJSON("/api/mcp", request).AssertStatus(http.StatusUnauthorized)
}

func TestContentTokenRotationAndRevocationHTTP(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	token, original, err := integrations.CreateToken(client.Context(), "Content lifecycle", []string{"content:read"}, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Authorization", "Bearer "+original).Get("/api/v1/types").AssertOK()

	auth.WithoutRedirects().Post("/dashboard/integrations/tokens/"+token.ID+"/regenerate", url.Values{}).
		AssertRedirect("/dashboard/integrations")
	var replacement string
	auth.Get("/dashboard/integrations").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("createdToken", func(value string) bool {
			replacement = value
			return value != "" && value != original
		}).Etc()
	})
	if replacement == "" || replacement == original {
		t.Fatal("regeneration did not return a new content token")
	}
	client.WithHeader("Authorization", "Bearer "+original).Get("/api/v1/types").AssertStatus(http.StatusUnauthorized)
	client.WithHeader("Authorization", "Bearer "+replacement).Get("/api/v1/types").AssertOK()

	auth.Post("/dashboard/integrations/tokens/"+token.ID+"/revoke", url.Values{}).
		AssertRedirect("/dashboard/integrations")
	client.WithHeader("Authorization", "Bearer "+replacement).Get("/api/v1/types").AssertStatus(http.StatusUnauthorized)
}

func TestContentTokenRevocationHTTP(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	token, raw, err := integrations.CreateToken(client.Context(), "Content revocation", []string{"content:read"}, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Authorization", "Bearer "+raw).Get("/api/v1/types").AssertOK()
	auth.Post("/dashboard/integrations/tokens/"+token.ID+"/revoke", url.Values{}).
		AssertRedirect("/dashboard/integrations")
	client.WithHeader("Authorization", "Bearer "+raw).Get("/api/v1/types").AssertStatus(http.StatusUnauthorized)
}

func TestTokenExpirationAndAudienceIsolationT08HTTP(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	_, content, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Expiring content", Audience: models.TokenAudienceContent,
		Scopes: []string{"content:read"}, ExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339), Creator: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, adminToken, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Admin", Audience: models.TokenAudienceAdmin, Scopes: []string{"admin:read"}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := map[string]string{"jsonrpc": "2.0", "id": "1", "method": "tools/list"}
	client.WithHeader("Authorization", "Bearer "+content).Get("/api/v2/articles").AssertOK()
	client.WithHeader("Authorization", "Bearer "+adminToken).PostJSON("/api/mcp", request).AssertOK()
	client.WithHeader("Authorization", "Bearer "+content).PostJSON("/api/mcp", request).AssertStatus(http.StatusForbidden)
	client.WithHeader("Authorization", "Bearer "+adminToken).Get("/api/v2/articles").AssertStatus(http.StatusForbidden)
	client.WithHeader("Authorization", "Bearer malformed").Get("/api/v2/articles").AssertStatus(http.StatusUnauthorized)
	client.Travel(2 * time.Hour)
	client.WithHeader("Authorization", "Bearer "+content).Get("/api/v2/articles").AssertStatus(http.StatusUnauthorized)
}
