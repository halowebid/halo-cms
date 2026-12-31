package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	edactions "github.com/halowebid/halo-cms/actions/editorial"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestBulkContentActionsAndFillFromAnotherLocale(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	authorType := createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	authorFieldID := authorType.Fields[0].ID
	authorVals, _ := json.Marshal(map[string]any{authorFieldID: "Elena Vance"})
	auth.Post("/dashboard/content/"+authorType.ID, url.Values{
		"schemaRevision": {authorType.CandidateID}, "operationId": {"bulk-author-1"}, "changesJson": {string(authorVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var authorDocID string
	auth.Get("/dashboard/content/" + authorType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { authorDocID = v; return v != "" }).Etc()
	})

	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Unique: true, Localized: true},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one"}},
		{Key: "sections", Label: "Sections", Kind: "repeater", Localized: true, Fields: []models.Field{
			{Key: "heading", Label: "Heading", Kind: "text", Required: true},
		}},
	})
	ids := map[string]string{}
	var sectionHeadingID string
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
		if f.Key == "sections" && len(f.Fields) > 0 {
			sectionHeadingID = f.Fields[0].ID
		}
	}

	// Attach a review workflow requiring "approved" before publishing so we verify D07 cannot bypass gates.
	_, err := edactions.CreateWorkflow(client.Context(), edactions.WorkflowInput{
		Name:                 "Editorial Gate",
		RequiredPublishStage: "approved",
		TypeIDs:              []string{articleType.ID},
		Stages: []models.ReviewStage{
			{Key: "draft", Name: "Draft", Color: "gray"},
			{Key: "approved", Name: "Approved", Color: "green", RequirePublishRight: true},
		},
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	// Create 2 entries: doc1 approved, doc2 stuck in draft.
	rowsVal := []map[string]any{
		{"id": "orig-row-1", "values": map[string]any{sectionHeadingID: "First section"}},
		{"id": "orig-row-2", "values": map[string]any{sectionHeadingID: "Second section"}},
	}
	v1, _ := json.Marshal(map[string]any{ids["title"]: "Ready Article", ids["slug"]: "ready-article", ids["author"]: authorDocID, ids["sections"]: rowsVal})
	v2, _ := json.Marshal(map[string]any{ids["title"]: "Blocked Article", ids["slug"]: "blocked-article"})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {"bulk-art-1"}, "changesJson": {string(v1)}, "clearJson": {"[]"},
	}).AssertValid()
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {"bulk-art-2"}, "changesJson": {string(v2)}, "clearJson": {"[]"},
	}).AssertValid()

	var doc1ID, doc2ID string
	auth.Get("/dashboard/content/" + articleType.ID + "?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(list []models.Entry) bool {
			for _, item := range list {
				if item.Title == "Ready Article" {
					doc1ID = item.ID
				}
				if item.Title == "Blocked Article" {
					doc2ID = item.ID
				}
			}
			return doc1ID != "" && doc2ID != ""
		}).Etc()
	})

	// Approve only doc1.
	if _, err := edactions.SetReviewStageForType(client.Context(), models.FullAccess(admin.Email), articleType.ID, doc1ID, "en", "approved", "OK"); err != nil {
		t.Fatalf("approve doc1: %v", err)
	}

	// D07: Mixed bulk publish (doc1 ready, doc2 blocked by workflow gate, missing-id not found) yields per-row outcomes!
	bulkResp := auth.Post("/dashboard/content/"+articleType.ID+"/bulk", url.Values{
		"action":         {"publish"},
		"locale":         {"en"},
		"documentIdsCsv": {doc1ID + "," + doc2ID + ",missing-doc-id"},
	}).AssertOK()
	var bulkRes entries.BulkResult
	if err := json.Unmarshal([]byte(bulkResp.Body), &bulkRes); err != nil {
		t.Fatalf("decode bulk result: %v", err)
	}
	if bulkRes.Succeeded != 1 || bulkRes.Failed != 2 || bulkRes.Total != 3 {
		t.Fatalf("expected 1 succeeded and 2 failed, got %+v", bulkRes)
	}
	if bulkRes.Outcomes[0].Status != "ok" || bulkRes.Outcomes[1].Status != "invalid" || bulkRes.Outcomes[2].Status != "not_found" {
		t.Fatalf("unexpected row-level outcomes: %+v", bulkRes.Outcomes)
	}

	// D09: Fill French draft from English with fresh repeater row IDs, skipping unique slug, and never persisting!
	fillResp := auth.Get("/dashboard/content/" + articleType.ID + "/" + doc1ID + "/fill-locale?sourceLocale=en&targetLocale=fr").AssertOK()
	var fill entries.FillLocalePreview
	if err := json.Unmarshal([]byte(fillResp.Body), &fill); err != nil {
		t.Fatalf("decode fill preview: %v", err)
	}
	if len(fill.SkippedUniqueFields) != 1 || fill.SkippedUniqueFields[0] != "slug" {
		t.Fatalf("expected unique slug skipped, got %+v", fill.SkippedUniqueFields)
	}
	if strings.Contains(string(fill.Values[ids["sections"]]), "orig-row-1") || !strings.Contains(string(fill.Values[ids["sections"]]), "First section") {
		t.Fatalf("expected fresh repeater row IDs preserving ordered content, got %s", string(fill.Values[ids["sections"]]))
	}
	if !strings.Contains(string(fill.Values[ids["author"]]), authorDocID) {
		t.Fatalf("expected accessible relation target preserved by document ID, got %s", string(fill.Values[ids["author"]]))
	}

	// D09: Restricted scope without access to "authors" excludes the inaccessible relation target!
	limitedScope := models.AccessScope{
		Actor:            "writer@example.com",
		CanManageContent: true,
		AllowedTypes:     map[string]bool{"articles": true},
	}
	limitedFill, err := entries.FillFromLocale(client.Context(), limitedScope, articleType.ID, doc1ID, "en", "fr")
	if err != nil {
		t.Fatalf("limited fill failed: %v", err)
	}
	if len(limitedFill.ExcludedTargets) != 1 || limitedFill.ExcludedTargets[0] != authorDocID {
		t.Fatalf("expected inaccessible author target excluded, got %+v", limitedFill.ExcludedTargets)
	}
	if _, hasAuthor := limitedFill.Values[ids["author"]]; hasAuthor {
		t.Fatalf("inaccessible relation value should not be copied into preview")
	}

	// Confirm canceling fill-from-locale left ZERO French variant persisted in DB!
	frEntry, err := entries.Get(client.Context(), models.FullAccess(admin.Email), articleType.ID, doc1ID, "fr")
	if err != nil {
		t.Fatalf("get fr entry: %v", err)
	}
	if frEntry.DraftID != "" {
		t.Fatalf("expected unpersisted French variant after fill-locale preview, got draftId=%s", frEntry.DraftID)
	}
}
