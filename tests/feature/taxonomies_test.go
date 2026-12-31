package feature_test

import (
	"testing"

	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/schema"
)

func TestLegacyTaxonomiesRemoved(t *testing.T) {
	client := tests.New(t)
	client.Get("/dashboard/taxonomies").AssertOK().AssertInertia("taxonomies/index")
	for _, table := range []string{"document_terms", "terms", "taxonomies"} {
		exists, err := schema.HasTable(client.Context(), table)
		if err != nil {
			t.Fatal(err)
		}
		if exists {
			t.Errorf("legacy table %s still exists", table)
		}
	}
}
