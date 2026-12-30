package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
)

func TestTermMovePreviewAndCycleProtection(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	scope := models.FullAccess("admin")
	vocabulary, err := taxonomies.CreateVocabulary(ctx, scope, taxonomies.VocabularyInput{Key: "regions", Singular: "Region", Plural: "Regions", MaxDepth: 3})
	if err != nil {
		t.Fatal(err)
	}
	create := func(name, parent string) taxonomies.Term {
		t.Helper()
		term, err := taxonomies.CreateTerm(ctx, scope, vocabulary.ID, taxonomies.TermInput{Name: name, Slug: name, ParentID: parent})
		if err != nil {
			t.Fatal(err)
		}
		return term
	}
	root := create("north", "")
	child := create("coast", root.ID)
	target := create("south", "")
	deep := create("inland", target.ID)
	base := "/dashboard/taxonomies/" + vocabulary.ID + "/terms/" + root.ID
	preview, err := taxonomies.PreviewTermMove(ctx, scope, vocabulary.ID, root.ID, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Terms) != 2 || preview.Terms[0].OldBreadcrumb != "north" || preview.Terms[0].NewBreadcrumb != "south / north" || preview.Terms[1].NewBreadcrumb != "south / north / coast" || preview.Terms[0].ArchivePath != "/archive/regions/"+root.ID {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	client.Post(base+"/move-preview", url.Values{"parentId": {target.ID}}).AssertOK()
	client.Post(base+"/merge-preview", url.Values{"targetId": {target.ID}}).AssertOK()
	client.WithoutRedirects().Post(base+"/move", url.Values{"parentId": {child.ID}}).AssertInvalid("form")
	client.AssertDatabaseHas("taxonomy_terms", db.Values{"id": root.ID, "parent_id": "", "depth": 1})
	client.AssertDatabaseHas("taxonomy_terms", db.Values{"id": child.ID, "parent_id": root.ID, "depth": 2})
	client.WithoutRedirects().Post(base+"/move", url.Values{"parentId": {root.ID}}).AssertInvalid("form")
	client.WithoutRedirects().Post(base+"/move", url.Values{"parentId": {deep.ID}}).AssertInvalid("form")
	_, err = taxonomies.PreviewTermMove(ctx, models.AccessScope{}, vocabulary.ID, root.ID, target.ID)
	if err == nil {
		t.Fatal("unauthorized preview allowed")
	}
	client.WithoutRedirects().Post(base+"/move", url.Values{"parentId": {target.ID}}).AssertStatus(303)
	client.AssertDatabaseHas("taxonomy_terms", db.Values{"id": root.ID, "parent_id": target.ID, "depth": 2})
	client.AssertDatabaseHas("taxonomy_terms", db.Values{"id": child.ID, "parent_id": root.ID, "depth": 3})
}
