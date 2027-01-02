package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestLocaleRemovalPreservesContentTypeDefault(t *testing.T) {
	_, auth, _ := setupDeliveryEnv(t)

	auth.PostJSON("/dashboard/locales", map[string]any{"code": "en", "name": "English"}).AssertStatus(http.StatusCreated)
	auth.PostJSON("/dashboard/locales", map[string]any{"code": "fr", "name": "French"}).AssertStatus(http.StatusCreated)
	postType := createAndActivateType(t, auth, "Guide", "Guides", "guides", "collection", `["en"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	values, err := json.Marshal(map[string]string{postType.Fields[0].ID: "English guide"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/dashboard/content/" + postType.ID
	auth.Post(path, url.Values{
		"schemaRevision": {postType.CandidateID}, "locale": {"en"},
		"operationId": {"locale-guard-create"}, "changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()
	var entry models.Entry
	auth.Get(path + "?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { entry = value; return value.ID != "" }).Etc()
	})

	auth.PostJSON("/dashboard/locales/fr/default", map[string]any{}).AssertOK()
	impact := auth.Get("/dashboard/locales/en/impact").AssertOK()
	if !strings.Contains(impact.Body, "still the default locale for a post type") {
		t.Fatalf("expected type default removal guard in impact: %s", impact.Body)
	}
	response := auth.Delete("/dashboard/locales/en?confirm=true").AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(response.Body, "still the default locale for a post type") {
		t.Fatalf("expected type default removal guard: %s", response.Body)
	}
	auth.Get("/dashboard/locales").AssertOK().AssertSee(`"code":"en"`).AssertSee(`"defaultLocale":"fr"`)
	auth.Get(path + "/" + entry.ID + "/edit?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return value.ID == entry.ID && value.Locale == "en" && strings.Contains(string(value.Values[postType.Fields[0].ID]), "English guide")
		}).Etc()
	})
}
