package feature_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestContentRESTAPITokensAndSignedWebhooks(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"API Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Create and activate Articles post type.
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	auth.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	// Create a draft entry (not published yet).
	vals, _ := json.Marshal(map[string]any{ids["title"]: "API Hello", ids["slug"]: "api-hello"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"api-1"}, "changesJson": {string(vals)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID, draftID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})

	// Unauthenticated REST API calls return 401 JSON.
	client.Get("/api/v1/types").AssertStatus(http.StatusUnauthorized).AssertHeader("Cache-Control", "no-store")

	// Issue a read-only token scoped only to content:read.
	tok, rawToken, err := integrations.CreateToken(client.Context(), "CI Reader", []string{"content:read"}, admin.ID)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	bearer := client.WithHeader("Authorization", "Bearer "+rawToken)

	// Content tokens cannot read menus; the removed taxonomy endpoint returns 404.
	bearer.Get("/api/v1/types").AssertOK().AssertSee(`"articles"`)
	bearer.Get("/api/v1/menus").AssertStatus(http.StatusForbidden).AssertHeader("Cache-Control", "no-store")
	bearer.Get("/api/v1/taxonomies").AssertStatus(http.StatusNotFound)

	menuToken, rawMenuToken, err := integrations.CreateToken(client.Context(), "Menu Reader", []string{"menus:read", "taxonomies:read"}, admin.ID)
	if err != nil {
		t.Fatalf("create menu token: %v", err)
	}
	if len(menuToken.Scopes) != 1 || menuToken.Scopes[0] != "menus:read" {
		t.Fatalf("unexpected menu token scopes: %v", menuToken.Scopes)
	}
	menuBearer := client.WithHeader("Authorization", "Bearer "+rawMenuToken)
	menuBearer.Get("/api/v1/menus").AssertOK().AssertSee(`"menus"`)
	menuBearer.Get("/api/v1/types").AssertStatus(http.StatusForbidden)

	// Draft entry is NOT exposed over the REST API until published.
	bearer.Get("/api/v1/content/articles/api-hello").AssertStatus(http.StatusNotFound)

	// Publish entry -> now visible over REST API!
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"expectedPublished": {""},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {draftID},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")

	bearer.Get("/api/v1/content/articles").AssertOK().AssertHeader("Cache-Control", "no-store").AssertSee(`"API Hello"`)
	bearer.Get("/api/v1/content/articles/api-hello").AssertOK().AssertSee(`"API Hello"`).AssertDontSee(`"termIds"`)
	client.Get("/content/articles/api-hello").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("document.title", "API Hello").Missing("terms").Etc()
	})

	// Unknown API route returns JSON 404 (not HTML).
	client.Get("/api/v1/does-not-exist").AssertStatus(http.StatusNotFound)

	// Revoke token -> immediate 401.
	auth.Post("/dashboard/integrations/tokens/"+tok.ID+"/revoke", url.Values{}).
		AssertRedirect("/dashboard/integrations")
	bearer.Get("/api/v1/types").AssertStatus(http.StatusUnauthorized)

	// Admin UI rejects localhost/private webhook SSRF URLs.
	auth.Post("/dashboard/integrations/webhooks", url.Values{
		"name": {"Bad Localhost"},
		"url":  {"http://127.0.0.1:9999/hook"},
	}).AssertInvalid("url")

	// Verify signed HMAC-SHA256 webhook delivery against an httptest server.
	var receivedEvent, receivedSig string
	var receivedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedEvent = r.Header.Get("X-Halo-Event")
		receivedSig = r.Header.Get("X-Halo-Signature")
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	wh, secret, err := integrations.CreateWebhook(client.Context(), "Build Hook", srv.URL, []string{"content.published"}, "test-secret-key", true)
	if err != nil {
		t.Fatalf("create test webhook: %v", err)
	}
	integrations.DispatchEvent(client.Context(), "content.published", map[string]any{"documentId": docID}, srv.Client())

	if receivedEvent != "content.published" {
		t.Fatalf("expected X-Halo-Event content.published, got %q", receivedEvent)
	}
	expectedSig := integrations.SignPayload(secret, receivedBody)
	if receivedSig != expectedSig {
		t.Fatalf("expected valid HMAC signature %q, got %q", expectedSig, receivedSig)
	}

	hooks, _ := integrations.ListWebhooks(client.Context())
	if len(hooks) != 1 || hooks[0].ID != wh.ID || hooks[0].LastStatus != http.StatusNoContent {
		t.Fatalf("expected recorded webhook status 204, got %+v", hooks)
	}

	// Render admin integrations page cleanly.
	auth.Get("/dashboard/integrations").AssertOK().AssertHeader("Cache-Control", "no-store").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("webhooks.0.name", func(v string) bool { return v == "Build Hook" }).Etc()
	})
}
