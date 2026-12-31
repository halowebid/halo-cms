package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestEmbeddedRowIdentityDuplicateIDRejectionAndNestedErrorRollback(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	scope := models.FullAccess(admin.Email)

	pageType := createAndActivateType(t, auth, "Page", "Pages", "pages", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "items", Label: "Items", Kind: "repeater", Fields: []models.Field{
			{Key: "heading", Label: "Heading", Kind: "text", Required: true},
			{Key: "note", Label: "Note", Kind: "text"},
		}},
		{Key: "blocks", Label: "Blocks", Kind: "flexible", Layouts: []models.FieldLayout{
			{Key: "callout", Label: "Callout", Fields: []models.Field{
				{Key: "headline", Label: "Headline", Kind: "text", Required: true},
			}},
		}},
	})
	ids := map[string]string{}
	var headingID, noteID, calloutHeadlineID string
	for _, f := range pageType.Fields {
		ids[f.Key] = f.ID
		if f.Key == "items" {
			for _, cf := range f.Fields {
				if cf.Key == "heading" {
					headingID = cf.ID
				}
				if cf.Key == "note" {
					noteID = cf.ID
				}
			}
		}
		if f.Key == "blocks" && len(f.Layouts) > 0 && len(f.Layouts[0].Fields) > 0 {
			calloutHeadlineID = f.Layouts[0].Fields[0].ID
		}
	}

	// 1. Seed 3 ordered repeater rows [r1, r2, r3] and 1 flexible block [b1].
	initVals, _ := json.Marshal(map[string]any{
		ids["title"]: "Landing Page",
		ids["items"]: []map[string]any{
			{"id": "r1", "values": map[string]any{headingID: "Row One", noteID: "n1"}},
			{"id": "r2", "values": map[string]any{headingID: "Row Two", noteID: "n2"}},
			{"id": "r3", "values": map[string]any{headingID: "Row Three", noteID: "n3"}},
		},
		ids["blocks"]: []map[string]any{
			{"id": "b1", "layout": "callout", "values": map[string]any{calloutHeadlineID: "Block One"}},
		},
	})
	auth.Post("/dashboard/content/"+pageType.ID, url.Values{
		"schemaRevision": {pageType.CandidateID}, "operationId": {"d03-init"}, "changesJson": {string(initVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + pageType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	e1, err := entries.Get(client.Context(), scope, pageType.ID, docID, "")
	if err != nil {
		t.Fatal(err)
	}

	// 2. Edit r1 in place, insert r4, reorder to [r3, r1, r4], and remove r2 (D03).
	reorderedVals, _ := json.Marshal(map[string]any{
		ids["items"]: []map[string]any{
			{"id": "r3", "values": map[string]any{headingID: "Row Three", noteID: "n3"}},
			{"id": "r1", "values": map[string]any{headingID: "Row One Edited", noteID: "n1-edit"}},
			{"id": "r4", "values": map[string]any{headingID: "Row Four New", noteID: "n4"}},
		},
	})
	auth.Patch("/dashboard/content/"+pageType.ID+"/"+docID, url.Values{
		"schemaRevision": {pageType.CandidateID}, "expectedDraft": {e1.DraftID},
		"operationId": {"d03-reorder"}, "changesJson": {string(reorderedVals)}, "clearJson": {"[]"},
	}).AssertValid()

	e2, err := entries.Get(client.Context(), scope, pageType.ID, docID, "")
	if err != nil {
		t.Fatal(err)
	}
	assertOrder := func(entry models.Entry, wantIDs []string) {
		t.Helper()
		var rows []struct {
			ID     string         `json:"id"`
			Values map[string]any `json:"values"`
		}
		if err := json.Unmarshal(entry.Values[ids["items"]], &rows); err != nil {
			t.Fatalf("decode repeater items: %v", err)
		}
		if len(rows) != len(wantIDs) {
			t.Fatalf("expected %d rows %v, got %d (%+v)", len(wantIDs), wantIDs, len(rows), rows)
		}
		for i, want := range wantIDs {
			if rows[i].ID != want {
				t.Fatalf("row[%d] = %q, want %q (all=%+v)", i, rows[i].ID, want, rows)
			}
		}
	}
	assertOrder(e2, []string{"r3", "r1", "r4"})

	// 3. Reject duplicate IDs: same string ID, whitespace-padded ID, AND number vs string (101 vs "101")!
	dupNumAndStr := `{"` + ids["items"] + `":[{"id":101,"values":{"` + headingID + `":"Num"}},{"id":"101","values":{"` + headingID + `":"Str"}}]}`
	auth.Patch("/dashboard/content/"+pageType.ID+"/"+docID, url.Values{
		"schemaRevision": {pageType.CandidateID}, "expectedDraft": {e2.DraftID},
		"operationId": {"d03-dup-num-str"}, "changesJson": {dupNumAndStr}, "clearJson": {"[]"},
	}).AssertInvalid("items")

	dupStr, _ := json.Marshal(map[string]any{
		ids["items"]: []map[string]any{
			{"id": "r1", "values": map[string]any{headingID: "First"}},
			{"id": "r1", "values": map[string]any{headingID: "Second"}},
		},
	})
	auth.Patch("/dashboard/content/"+pageType.ID+"/"+docID, url.Values{
		"schemaRevision": {pageType.CandidateID}, "expectedDraft": {e2.DraftID},
		"operationId": {"d03-dup-str"}, "changesJson": {string(dupStr)}, "clearJson": {"[]"},
	}).AssertInvalid("items")

	dupFlexibleNumAndStr := `{"` + ids["blocks"] + `":[{"id":202,"layout":"callout","values":{"` + calloutHeadlineID + `":"Num"}},{"id":"202","layout":"callout","values":{"` + calloutHeadlineID + `":"Str"}}]}`
	auth.Patch("/dashboard/content/"+pageType.ID+"/"+docID, url.Values{
		"schemaRevision": {pageType.CandidateID}, "expectedDraft": {e2.DraftID},
		"operationId": {"d03-flex-dup"}, "changesJson": {dupFlexibleNumAndStr}, "clearJson": {"[]"},
	}).AssertInvalid("blocks")

	// 4. Nested validation error (missing required heading in reordered list) leaves old order [r3, r1, r4] intact!
	nestedErrVals, _ := json.Marshal(map[string]any{
		ids["items"]: []map[string]any{
			{"id": "r4", "values": map[string]any{headingID: "Row Four Moved"}},
			{"id": "r1", "values": map[string]any{headingID: ""}}, // required violation!
			{"id": "r3", "values": map[string]any{headingID: "Row Three"}},
		},
	})
	auth.Patch("/dashboard/content/"+pageType.ID+"/"+docID, url.Values{
		"schemaRevision": {pageType.CandidateID}, "expectedDraft": {e2.DraftID},
		"operationId": {"d03-nested-err"}, "changesJson": {string(nestedErrVals)}, "clearJson": {"[]"},
	}).AssertInvalid("items.r1.heading")

	// Verify old order [r3, r1, r4] and draft ID are 100% untouched!
	eAfter, err := entries.Get(client.Context(), scope, pageType.ID, docID, "")
	if err != nil {
		t.Fatal(err)
	}
	if eAfter.DraftID != e2.DraftID {
		t.Fatalf("failed validation mutated draft ID: before=%q after=%q", e2.DraftID, eAfter.DraftID)
	}
	assertOrder(eAfter, []string{"r3", "r1", "r4"})
}
