package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestDeliveryA01A02DocumentedCollectionAndSingletonPaths(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	for _, resource := range []struct {
		label  string
		plural string
		key    string
		kind   string
	}{
		{label: "Article", plural: "Articles", key: "articles", kind: "collection"},
		{label: "Home", plural: "Home", key: "homepage", kind: "singleton"},
	} {
		contentType := createAndActivateType(t, auth, resource.label, resource.plural, resource.key, resource.kind, "", "", []models.Field{
			{Key: "title", Label: "Title", Kind: "text", Required: true},
		})
		if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: contentType.ID, PublicRead: true, AllowedFields: []string{"title"}, APIVersion: 1}); err != nil {
			t.Fatal(err)
		}
	}
	_, raw, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Writer", Audience: models.TokenAudienceContent,
		Scopes: []string{"content:read", "content:write", "content:publish"}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	writer := client.WithHeader("Authorization", "Bearer "+raw)
	created := writer.PostJSON("/api/articles", map[string]map[string]string{"data": {"title": "Article"}}).AssertStatus(http.StatusCreated)
	writer.PutJSON("/api/homepage", map[string]map[string]string{"data": {"title": "Home"}}).AssertOK()
	client.Get("/api/articles").AssertOK().AssertSee("Article")
	client.Get("/api/homepage").AssertOK().AssertSee("Home")
	var payload struct {
		Data struct {
			ID string `json:"documentId"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(created.Body), &payload); err != nil || payload.Data.ID == "" {
		t.Fatalf("missing document ID: %v", err)
	}
	path := "/api/articles/" + payload.Data.ID
	client.Get(path).AssertOK().AssertSee("Article")
	writer.PutJSON(path, map[string]map[string]string{"data": {"title": "Revised"}}).AssertOK()
	client.Get("/api/v2/articles/" + payload.Data.ID).AssertOK().AssertSee("Revised")
	writer.Delete(path).AssertStatus(204)
	writer.Delete("/api/homepage").AssertStatus(204)
	client.Get("/api/v2/homepage").AssertStatus(404)
	client.Get("/api/version").AssertOK()
	client.Get("/api/v1/unknown").AssertStatus(404)
	client.Get("/api/transfer/unknown").AssertStatus(404)
}
