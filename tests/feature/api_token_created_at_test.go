package feature_test

import (
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/integrations"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestAPITokenCreatedAtT01HTTP(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	token, _, err := integrations.CreateToken(client.Context(), "Timestamp test", []string{"content:read"}, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	createdAt := time.Date(2022, time.March, 4, 5, 6, 7, 0, time.UTC)
	if _, err := db.Table("cms_api_tokens").WhereEq("id", token.ID).Update(client.Context(), db.Values{"created_at": createdAt}); err != nil {
		t.Fatal(err)
	}
	auth.Get("/dashboard/integrations").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("tokens", func(tokens []struct {
			ID        string `json:"id"`
			CreatedAt string `json:"createdAt"`
		}) bool {
			return len(tokens) == 1 && tokens[0].ID == token.ID && tokens[0].CreatedAt == createdAt.Format(time.RFC3339)
		}).Etc()
	})
}
