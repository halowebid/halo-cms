package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestTransactionalAtomicityNestedFailureNoSuccessEventsAndStaleRetryD05(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)

	var mu sync.Mutex
	var events []string
	hookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Event string `json:"event"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		events = append(events, body.Event)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer hookServer.Close()

	_, _, err := integrations.CreateWebhookWithOptions(ctx, integrations.WebhookOptions{
		Name:         "Atomicity Observer",
		URL:          hookServer.URL,
		Events:       []string{"entry.create", "entry.update", "entry.publish", "entry.discard"},
		AllowPrivate: true,
	})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}

	authorPT := createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	authorNameID := authorPT.Fields[0].ID

	makeAuthor := func(op, name string) string {
		vals, _ := json.Marshal(map[string]any{authorNameID: name})
		auth.Post("/dashboard/content/"+authorPT.ID, url.Values{
			"schemaRevision": {authorPT.CandidateID}, "operationId": {op}, "changesJson": {string(vals)}, "clearJson": {"[]"},
		}).AssertValid()
		var id string
		auth.Get("/dashboard/content/" + authorPT.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			var list []models.Entry
			props.Where("entries", func(v []models.Entry) bool { list = v; return len(v) > 0 }).Etc()
			for _, item := range list {
				if item.Title == name {
					id = item.ID
				}
			}
		})
		return id
	}
	author1 := makeAuthor("d05-auth-1", "Author One")
	author2 := makeAuthor("d05-auth-2", "Author Two")

	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "lead_author", Label: "Lead author", Kind: "relation", Constraints: &models.Constraints{
			TargetTypeKey: "authors", Cardinality: "one", InverseKey: "articles", InverseCardinality: "many",
		}},
		{
			Key:   "blocks",
			Label: "Blocks",
			Kind:  "repeater",
			Fields: []models.Field{
				{Key: "heading", Label: "Heading", Kind: "text", Required: true},
				{Key: "reviewer", Label: "Reviewer", Kind: "relation", Constraints: &models.Constraints{
					TargetTypeKey: "authors", Cardinality: "one",
				}},
			},
		},
	})
	titleID := articlePT.Fields[0].ID
	leadID := articlePT.Fields[1].ID
	blocksID := articlePT.Fields[2].ID
	headingID := articlePT.Fields[2].Fields[0].ID
	reviewerID := articlePT.Fields[2].Fields[1].ID

	// Create and publish baseline Article V1.
	mu.Lock()
	events = nil
	mu.Unlock()

	v1Vals, _ := json.Marshal(map[string]any{
		titleID: "Baseline Parent Title",
		leadID:  author1,
		blocksID: []map[string]any{
			{"id": "blk-1", "values": map[string]any{headingID: "Block 1 Heading", reviewerID: author1}},
		},
	})
	auth.Post("/dashboard/content/"+articlePT.ID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "operationId": {"d05-create-v1"}, "changesJson": {string(v1Vals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articlePT.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})
	v1Entry, err := entries.Get(ctx, scope, articlePT.ID, docID, "")
	if err != nil {
		t.Fatalf("get v1: %v", err)
	}
	auth.Post("/dashboard/content/"+articlePT.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {v1Entry.DraftID}, "expectedPublished": {""},
	}).AssertValid()

	mu.Lock()
	if len(events) != 2 || events[0] != "entry.create" || events[1] != "entry.publish" {
		t.Fatalf("expected [entry.create entry.publish] for baseline, got %v", events)
	}
	events = nil
	mu.Unlock()

	// Snapshot parent, component rows, and links before the failing nested write.
	beforeEntry, _ := entries.Get(ctx, scope, articlePT.ID, docID, "")
	beforeAuthor1Refs, _ := entries.InverseReferences(ctx, scope, author1)
	beforeAuthor2Refs, _ := entries.InverseReferences(ctx, scope, author2)

	// 1. Fail a nested write AFTER modifying parent title & parent relation in the same request (D05):
	//    nested repeater row references a nonexistent target document ID ("nonexistent-author-id")!
	failingWriteVals, _ := json.Marshal(map[string]any{
		titleID: "Mutated Parent That Must Roll Back",
		leadID:  author2,
		blocksID: []map[string]any{
			{"id": "blk-1", "values": map[string]any{headingID: "Block 1 Updated", reviewerID: "nonexistent-author-id"}},
		},
	})
	auth.Patch("/dashboard/content/"+articlePT.ID+"/"+docID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {beforeEntry.DraftID}, "operationId": {"d05-fail-nested"}, "changesJson": {string(failingWriteVals)}, "clearJson": {"[]"},
	}).AssertInvalid()

	// Verify 100% atomic rollback: parent, component rows, draftId, and inverse links unchanged, AND zero success events!
	afterFailEntry, _ := entries.Get(ctx, scope, articlePT.ID, docID, "")
	afterAuthor1Refs, _ := entries.InverseReferences(ctx, scope, author1)
	afterAuthor2Refs, _ := entries.InverseReferences(ctx, scope, author2)
	if afterFailEntry.DraftID != beforeEntry.DraftID || !reflect.DeepEqual(afterFailEntry.Values, beforeEntry.Values) {
		t.Fatalf("nested write failure partially mutated entry!\nbefore=%+v\nafter=%+v", beforeEntry.Values, afterFailEntry.Values)
	}
	if len(afterAuthor1Refs) != len(beforeAuthor1Refs) || len(afterAuthor2Refs) != len(beforeAuthor2Refs) {
		t.Fatalf("nested write failure leaked relation links: a1=%d->%d a2=%d->%d", len(beforeAuthor1Refs), len(afterAuthor1Refs), len(beforeAuthor2Refs), len(afterAuthor2Refs))
	}
	mu.Lock()
	if len(events) != 0 {
		t.Fatalf("failed nested write must emit zero success events, got %v", events)
	}
	mu.Unlock()

	// 2. Fail a nested publish: save valid draft V2 referencing author2 in nested repeater, then trash author2
	//    so publish fails nested reference validation cleanly with zero publish event!
	draftV2Vals, _ := json.Marshal(map[string]any{
		titleID: "Draft V2 Referencing Author Two",
		blocksID: []map[string]any{
			{"id": "blk-1", "values": map[string]any{headingID: "Block 1 V2", reviewerID: author2}},
		},
	})
	auth.Patch("/dashboard/content/"+articlePT.ID+"/"+docID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {beforeEntry.DraftID}, "operationId": {"d05-v2-draft"}, "changesJson": {string(draftV2Vals)}, "clearJson": {"[]"},
	}).AssertValid()
	v2Entry, _ := entries.Get(ctx, scope, articlePT.ID, docID, "")

	mu.Lock()
	if len(events) != 1 || events[0] != "entry.update" {
		t.Fatalf("expected 1 entry.update event on valid draft save, got %v", events)
	}
	events = nil
	mu.Unlock()

	author2Entry, _ := entries.Get(ctx, scope, authorPT.ID, author2, "")
	auth.Post("/dashboard/content/"+authorPT.ID+"/"+author2+"/trash", url.Values{
		"schemaRevision": {authorPT.CandidateID}, "expectedDraft": {author2Entry.DraftID}, "operationId": {"d05-trash-a2"},
	}).AssertValid()

	auth.Post("/dashboard/content/"+articlePT.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {v2Entry.DraftID}, "expectedPublished": {v2Entry.PublishedID},
	}).AssertInvalid()
	afterFailPub, _ := entries.Get(ctx, scope, articlePT.ID, docID, "")
	if afterFailPub.PublishedID != beforeEntry.PublishedID {
		t.Fatalf("failed publish mutated published revision: before=%q after=%q", beforeEntry.PublishedID, afterFailPub.PublishedID)
	}
	mu.Lock()
	if len(events) != 0 {
		t.Fatalf("failed publish must emit zero success events, got %v", events)
	}
	mu.Unlock()

	// 3. Stale retry rejection (D05 / Case 15): submitting an update with stale expectedDraft (V1) is rejected!
	staleVals, _ := json.Marshal(map[string]any{titleID: "Stale Overwrite Attempt"})
	auth.Patch("/dashboard/content/"+articlePT.ID+"/"+docID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {beforeEntry.DraftID}, "operationId": {"d05-stale-retry"}, "changesJson": {string(staleVals)}, "clearJson": {"[]"},
	}).AssertInvalid("form")

	// Also reusing an operationId with a mismatched payload is rejected without mutation or events!
	auth.Patch("/dashboard/content/"+articlePT.ID+"/"+docID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {v2Entry.DraftID}, "operationId": {"d05-v2-draft"}, "changesJson": {string(staleVals)}, "clearJson": {"[]"},
	}).AssertInvalid("form")

	afterStale, _ := entries.Get(ctx, scope, articlePT.ID, docID, "")
	if afterStale.DraftID != v2Entry.DraftID {
		t.Fatalf("stale retry mutated draftId: before=%q after=%q", v2Entry.DraftID, afterStale.DraftID)
	}
	mu.Lock()
	if len(events) != 0 {
		t.Fatalf("stale retry must emit zero success events, got %v", events)
	}
	mu.Unlock()

	// 4. Discard draft emits entry.discard cleanly (X04).
	auth.Post("/dashboard/content/"+articlePT.ID+"/"+docID+"/discard", url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {v2Entry.DraftID},
	}).AssertValid()
	mu.Lock()
	if len(events) != 1 || events[0] != "entry.discard" {
		t.Fatalf("expected [entry.discard] after discarding draft, got %v", events)
	}
	mu.Unlock()
}
