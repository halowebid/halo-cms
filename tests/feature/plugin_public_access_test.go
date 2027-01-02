package feature_test

import (
	"net/http"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
)

func TestPluginInstallationDoesNotGrantPublicContentAccessA20(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	contentType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID: contentType.ID, PublicRead: false, AllowedFields: []string{"title"}, APIVersion: 1,
	}); err != nil {
		t.Fatal(err)
	}

	client.Get("/api/v2/articles").AssertStatus(http.StatusForbidden)
	plugin, err := plugins.Register(client.Context(), models.PluginManifest{
		ManifestVersion: 1, ID: "access-check", Name: "Access Check", Version: "1.0.0", SDK: "^1.0.0",
	}, "", admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	client.Get("/api/v2/articles").AssertStatus(http.StatusForbidden)
	if _, err := plugins.SetEnabled(client.Context(), plugin.ID, true, false, false); err != nil {
		t.Fatal(err)
	}
	client.Get("/api/v2/articles").AssertStatus(http.StatusForbidden)
}
