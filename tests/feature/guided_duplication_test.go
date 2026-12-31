package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestGuidedDuplicationBlocksAutomaticCopyAndPreservesSourceOwnership(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	// Exclusive child target (one-to-one bidirectional link) + Article with unique slug.
	badgeType := createAndActivateType(t, auth, "Badge", "Badges", "badges", "collection", "", "", []models.Field{
		{Key: "code", Label: "Code", Kind: "text", Required: true},
	})
	badgeCodeID := badgeType.Fields[0].ID
	b1Vals, _ := json.Marshal(map[string]any{badgeCodeID: "BADGE-001"})
	auth.Post("/dashboard/content/"+badgeType.ID, url.Values{
		"schemaRevision": {badgeType.CandidateID}, "operationId": {"s20-badge-1"}, "changesJson": {string(b1Vals)}, "clearJson": {"[]"},
	}).AssertValid()
	var badge1ID string
	auth.Get("/dashboard/content/" + badgeType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { badge1ID = v; return v != "" }).Etc()
	})

	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Unique: true},
		{Key: "badge", Label: "Exclusive Badge", Kind: "relation", Constraints: &models.Constraints{
			TargetTypeKey:      "badges",
			Cardinality:        "one",
			InverseKey:         "owner_article",
			InverseCardinality: "one",
		}},
	})
	ids := map[string]string{}
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
	}

	artVals, _ := json.Marshal(map[string]any{
		ids["title"]: "Original Article",
		ids["slug"]:  "original-article",
		ids["badge"]: badge1ID,
	})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"s20-art-1"}, "changesJson": {string(artVals)}, "clearJson": {"[]"},
	}).AssertValid()

	var sourceDocID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { sourceDocID = v; return v != "" }).Etc()
	})

	// Scenario 20: Duplicate plan identifies BOTH unique slug and exclusive relation conflicts!
	planResp := auth.Get("/dashboard/content/" + articleType.ID + "/" + sourceDocID + "/duplicate-plan").AssertOK()
	var plan entries.DuplicationPlan
	if err := json.Unmarshal([]byte(planResp.Body), &plan); err != nil {
		t.Fatalf("decode plan: %v", err)
	}
	if !plan.RequiresGuided || len(plan.Conflicts) != 2 {
		t.Fatalf("expected guided duplication with 2 conflicts, got %+v", plan)
	}

	// Automatic duplication is blocked with explicit field errors for slug and badge.
	auth.PostJSON("/dashboard/content/"+articleType.ID+"/"+sourceDocID+"/guided-duplicate", map[string]any{
		"auto": true,
	}).AssertInvalid("slug", "badge")

	// Attempting to reuse the source's exclusive badge is rejected!
	reusedOverride, _ := json.Marshal(map[string]any{"slug": "copied-article", "badge": badge1ID})
	auth.PostJSON("/dashboard/content/"+articleType.ID+"/"+sourceDocID+"/guided-duplicate", map[string]any{
		"overridesJson": string(reusedOverride),
	}).AssertInvalid("badge")

	// Resolving slug with a fresh value and clearing the exclusive relation succeeds cleanly!
	goodOverride, _ := json.Marshal(map[string]any{"slug": "copied-article"})
	dupResp := auth.PostJSON("/dashboard/content/"+articleType.ID+"/"+sourceDocID+"/guided-duplicate", map[string]any{
		"overridesJson": string(goodOverride),
		"clearCsv":      "badge",
		"operationId":   "s20-gdup-1",
	}).AssertStatus(http.StatusCreated)
	var dupOut struct {
		DocumentID string `json:"documentId"`
	}
	_ = json.Unmarshal([]byte(dupResp.Body), &dupOut)
	if dupOut.DocumentID == "" || dupOut.DocumentID == sourceDocID {
		t.Fatalf("expected fresh duplicate document ID, got %+v", dupOut)
	}

	// Confirm the source entry STILL owns its exclusive badge and retains its original slug!
	srcAfter, err := entries.Get(client.Context(), models.FullAccess(admin.Email), articleType.ID, sourceDocID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(srcAfter.Values[ids["slug"]]), "original-article") || !strings.Contains(string(srcAfter.Values[ids["badge"]]), badge1ID) {
		t.Fatalf("source entry lost slug or exclusive relation after guided duplication: %+v", srcAfter.Values)
	}
	dupEntry, err := entries.Get(client.Context(), models.FullAccess(admin.Email), articleType.ID, dupOut.DocumentID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dupEntry.Values[ids["slug"]]), "copied-article") || len(dupEntry.Values[ids["badge"]]) > 0 {
		t.Fatalf("unexpected duplicate values: %+v", dupEntry.Values)
	}
}
