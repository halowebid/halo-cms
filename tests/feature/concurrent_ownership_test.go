package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

func TestConcurrentEntryOwnership(t *testing.T) {
	client := freshConcurrencyClient(t)
	ctx := client.Context()
	caller := delivery.Caller{Token: &models.APIToken{ID: "ownership", Audience: models.TokenAudienceContent, Scopes: []string{"content:read", "content:draft", "content:write", "content:publish"}}}
	title := models.Field{Key: "title", Label: "Title", Kind: "text", Required: true}
	createAndActivateType(t, client, "Region", "Regions", "regions", "collection", "", "", []models.Field{title})
	region, err := delivery.Create(ctx, caller, "regions", delivery.WriteInput{Status: "published", Data: map[string]json.RawMessage{"title": json.RawMessage(`"Coast"`)}})
	if err != nil {
		t.Fatal(err)
	}
	regionID, ok := region.Data["documentId"].(string)
	if !ok || regionID == "" {
		t.Fatal("missing region ID")
	}
	target, err := json.Marshal(regionID)
	if err != nil {
		t.Fatal(err)
	}
	relation := models.Field{Key: "region", Label: "Region", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "regions"}}
	singleton := createAndActivateType(t, client, "Homepage", "Homepages", "homepages", "singleton", "", "", []models.Field{title, relation})
	property := createAndActivateType(t, client, "Property", "Properties", "properties", "collection", "", "", []models.Field{title, relation, {Key: "slug", Label: "Slug", Kind: "slug", Required: true}})
	input := func(i int, slug string) delivery.WriteInput {
		data := map[string]json.RawMessage{"title": json.RawMessage([]string{`"First"`, `"Second"`}[i]), "region": target}
		if slug != "" {
			data["slug"] = json.RawMessage(slug)
		}
		return delivery.WriteInput{Status: "published", Data: data}
	}
	race := func(pt models.PostType, slug string) {
		t.Helper()
		first, second := raceWrites(ctx, func(ctx context.Context, i int) error {
			_, err := delivery.Create(ctx, caller, pt.Key, input(i, slug))
			return err
		})
		if first != nil || (!errors.Is(second, models.ErrConflict) && !errors.Is(second, models.ErrInvalid)) {
			t.Fatalf("%s: expected one owner and one conflict: %v, %v", pt.Key, first, second)
		}
	}
	checkRows := func(documents, revisions int) {
		t.Helper()
		client.AssertDatabaseCount("documents", documents).AssertDatabaseCount("document_variants", documents)
		client.AssertDatabaseCount("content_revisions", revisions).AssertDatabaseCount("entry_operations", revisions)
		client.AssertDatabaseCount("revision_references", revisions-1).AssertDatabaseEmpty("revision_media_references")
	}
	race(singleton, "")
	checkRows(2, 2)
	client.AssertDatabaseHas("documents", db.Values{"type_id": singleton.ID, "slot": "singleton"})
	race(property, `"coastal-home"`)
	checkRows(3, 3)
	owner, err := entries.GetPublishedBySlug(ctx, property.Key, "coastal-home", "")
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("revision_references", db.Values{"source_document_id": owner.DocumentID, "target_document_id": regionID})
	client.AssertDatabaseCount("field_unique_claims", 1).AssertDatabaseHas("field_unique_claims", db.Values{"type_id": property.ID, "document_id": owner.DocumentID, "normalized_value": "coastal-home"})
	// A new draft releases its draft claim, but the old public route still belongs to this document.
	draft := input(0, `"next-home"`)
	draft.Status = "draft"
	if _, err := delivery.Update(ctx, caller, property.Key, owner.DocumentID, draft); err != nil {
		t.Fatal(err)
	}
	if _, err := delivery.Create(ctx, caller, property.Key, input(1, `"coastal-home"`)); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected public route conflict: %v", err)
	}
	checkRows(3, 4)
	client.AssertDatabaseCount("field_unique_claims", 1).AssertDatabaseHas("field_unique_claims", db.Values{"document_id": owner.DocumentID, "normalized_value": "next-home"})

	other, err := delivery.Create(ctx, caller, property.Key, input(1, `"other-home"`))
	if err != nil {
		t.Fatal(err)
	}
	otherID, ok := other.Data["documentId"].(string)
	if !ok || otherID == "" {
		t.Fatal("missing second property ID")
	}
	if _, err := delivery.Update(ctx, caller, property.Key, otherID, input(0, `"coastal-home"`)); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected public route conflict on update: %v", err)
	}
	checkRows(4, 5)
	client.AssertDatabaseCount("field_unique_claims", 2).AssertDatabaseHas("field_unique_claims", db.Values{"document_id": otherID, "normalized_value": "other-home"})
	for slug, id := range map[string]string{"coastal-home": owner.DocumentID, "other-home": otherID} {
		live, err := entries.GetPublishedBySlug(ctx, property.Key, slug, "")
		if err != nil || live.DocumentID != id {
			t.Fatalf("public route %s: got %s, want %s: %v", slug, live.DocumentID, id, err)
		}
	}
}
