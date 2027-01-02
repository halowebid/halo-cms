package feature_test

import (
	"net/http"
	"testing"

	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/portability"
	"github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
)

func TestTransferFailedPreflightPreservesExistingRedirects(t *testing.T) {
	client, _, admin := setupDeliveryEnv(t)
	_, err := site.CreateRedirect(client.Context(), site.CreateRedirectInput{
		SourcePath: "/existing", TargetURL: "/original", StatusCode: http.StatusMovedPermanently,
	})
	if err != nil {
		t.Fatalf("create redirect: %v", err)
	}
	_, token, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Push", Audience: models.TokenAudienceTransfer, Scopes: []string{"transfer:push"}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create transfer token: %v", err)
	}

	client.WithHeader("Authorization", "Bearer "+token).PostJSON("/api/transfer/push", struct {
		Bundle         portability.ScopedBundle `json:"bundle"`
		ConfirmReplace bool                     `json:"confirmReplace"`
	}{
		Bundle: portability.ScopedBundle{
			Version: "unsupported",
			Stages:  []string{"redirects"},
			Redirects: []models.SiteRedirect{
				{SourcePath: "/existing", TargetURL: "/changed", StatusCode: http.StatusMovedPermanently},
				{SourcePath: "/new", TargetURL: "/new-target", StatusCode: http.StatusMovedPermanently},
			},
		},
		ConfirmReplace: true,
	}).AssertStatus(http.StatusBadRequest)

	redirects, err := site.ListRedirects(client.Context())
	if err != nil {
		t.Fatalf("list redirects: %v", err)
	}
	if len(redirects) != 1 || redirects[0].SourcePath != "/existing" || redirects[0].TargetURL != "/original" {
		t.Fatalf("failed preflight changed redirects: %+v", redirects)
	}
}
