package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
)

func TestTaxonomyStaffWorkflow(t *testing.T) {
	client := tests.New(t)
	client.Get("/dashboard/taxonomies").AssertOK().AssertInertia("taxonomies/index")
	client.WithoutRedirects().Post("/dashboard/taxonomies", url.Values{"key": {"regions"}, "singular": {"Region"}, "plural": {"Regions"}, "maxDepth": {"2"}}).AssertStatus(303)
	vocabulary, err := db.Table("vocabularies").WhereEq("key", "regions").First[struct {
		ID string `db:"id"`
	}](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().Post("/dashboard/taxonomies/"+vocabulary.ID+"/terms", url.Values{"name": {"North"}, "slug": {"north"}}).AssertStatus(303)
	client.AssertDatabaseHas("taxonomy_terms", db.Values{"vocabulary_id": vocabulary.ID, "slug": "north"})
	client.WithoutRedirects().Post("/dashboard/taxonomies/"+vocabulary.ID+"/terms", url.Values{"name": {"Bad"}, "slug": {"../bad"}}).AssertInvalid("form")
}
