package taxonomies_test

import (
	"errors"
	"testing"

	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
)

func TestTaxonomyCreationAndHierarchy(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	admin := models.FullAccess("admin")
	v, err := taxonomies.CreateVocabulary(ctx, admin, taxonomies.VocabularyInput{Key: "regions", Singular: "Region", Plural: "Regions", MaxDepth: 2})
	if err != nil {
		t.Fatal(err)
	}
	root, err := taxonomies.CreateTerm(ctx, admin, v.ID, taxonomies.TermInput{Name: "North", Slug: "North"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := taxonomies.CreateTerm(ctx, admin, v.ID, taxonomies.TermInput{Name: "Coast", Slug: "coast", ParentID: root.ID})
	if err != nil {
		t.Fatal(err)
	}
	if root.Slug != "north" || child.ParentID != root.ID {
		t.Fatalf("unexpected terms: %+v %+v", root, child)
	}
	terms, err := taxonomies.ListTerms(ctx, admin, v.ID)
	if err != nil || len(terms) != 2 {
		t.Fatalf("list terms: %+v, %v", terms, err)
	}
	_, err = taxonomies.CreateTerm(ctx, admin, v.ID, taxonomies.TermInput{Name: "Duplicate", Slug: "NORTH"})
	if !errors.Is(err, models.ErrConflict) {
		t.Fatalf("duplicate slug: %v", err)
	}
	_, err = taxonomies.CreateTerm(ctx, admin, v.ID, taxonomies.TermInput{Name: "North in branch", Slug: "north", ParentID: root.ID})
	if err != nil {
		t.Fatalf("same slug in another branch: %v", err)
	}
	_, err = taxonomies.CreateTerm(ctx, admin, v.ID, taxonomies.TermInput{Name: "Too deep", Slug: "deep", ParentID: child.ID})
	if !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("depth: %v", err)
	}
	_, err = taxonomies.CreateTerm(ctx, admin, v.ID, taxonomies.TermInput{Name: "Invalid", Slug: "../bad"})
	if !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("slug: %v", err)
	}
	_, err = taxonomies.CreateTerm(ctx, models.AccessScope{}, v.ID, taxonomies.TermInput{Name: "Denied", Slug: "denied"})
	if !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("permission: %v", err)
	}
	other, err := taxonomies.CreateVocabulary(ctx, admin, taxonomies.VocabularyInput{Key: "tags", Singular: "Tag", Plural: "Tags", MaxDepth: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = taxonomies.CreateTerm(ctx, admin, other.ID, taxonomies.TermInput{Name: "Wrong parent", Slug: "wrong", ParentID: root.ID})
	if !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("cross-vocabulary parent: %v", err)
	}
	_, err = taxonomies.CreateVocabulary(ctx, models.AccessScope{}, taxonomies.VocabularyInput{Key: "denied", Singular: "Denied", Plural: "Denied", MaxDepth: 1})
	if !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("vocabulary permission: %v", err)
	}
	_, err = taxonomies.CreateVocabulary(ctx, admin, taxonomies.VocabularyInput{Key: "regions", Singular: "Region", Plural: "Regions", MaxDepth: 2})
	if !errors.Is(err, models.ErrConflict) {
		t.Fatalf("duplicate vocabulary: %v", err)
	}
}
