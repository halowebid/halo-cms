package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/halowebid/halo-cms/actions/aiassist"
	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
)

type stubSchemaProvider struct {
	proposal aiassist.SchemaProposal
	err      error
}

func (s stubSchemaProvider) ProposeFields(_ context.Context, _ string) (aiassist.SchemaProposal, error) {
	return s.proposal, s.err
}

func (s stubSchemaProvider) TranslateStrings(_ context.Context, _, _ string, texts map[string]string) (map[string]string, error) {
	return texts, nil
}

func TestAISchemaAssistantRequiresConfirmationAndNeverMutatesOnCancelOrFailure(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	t.Cleanup(func() { aiassist.SetProvider(nil) })

	// Seed an existing Authors post type for relation target testing.
	_ = createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	client.AssertDatabaseCount("post_types", 1)

	// 1. Unavailable provider (nil) returns 503 Service Unavailable and does NOT mutate schema (X08)!
	aiassist.SetProvider(nil)
	auth.PostJSON("/dashboard/post-types/ai-proposals", map[string]any{
		"prompt": "Create a Book collection with an Author relation",
	}).AssertStatus(http.StatusServiceUnavailable)
	client.AssertDatabaseCount("post_types", 1)

	// 2. Invalid proposal (unknown relation target) returns 422 and does NOT mutate schema!
	aiassist.SetProvider(stubSchemaProvider{
		proposal: aiassist.SchemaProposal{
			Label:  "Book",
			Plural: "Books",
			Key:    "books",
			Kind:   "collection",
			Fields: []models.Field{
				{Key: "title", Label: "Title", Kind: "text", Required: true},
				{Key: "publisher", Label: "Publisher", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "nonexistent_publishers", Cardinality: "one"}},
			},
		},
	})
	auth.PostJSON("/dashboard/post-types/ai-proposals", map[string]any{
		"prompt": "Create Book with missing Publisher relation",
	}).AssertStatus(http.StatusUnprocessableEntity)
	client.AssertDatabaseCount("post_types", 1)

	// 3. Valid proposal with relation to existing `authors` -> pending until operator confirms!
	validProposal := aiassist.SchemaProposal{
		Label:  "Book",
		Plural: "Books",
		Key:    "books",
		Kind:   "collection",
		Fields: []models.Field{
			{Key: "title", Label: "Title", Kind: "text", Required: true},
			{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one"}},
		},
	}
	aiassist.SetProvider(stubSchemaProvider{proposal: validProposal})

	propResp := auth.PostJSON("/dashboard/post-types/ai-proposals", map[string]any{
		"prompt": "Create Book collection linked to Author",
	}).AssertStatus(http.StatusCreated)
	var propOut struct {
		Proposal models.PersistedSchemaProposal `json:"proposal"`
	}
	if err := json.Unmarshal([]byte(propResp.Body), &propOut); err != nil {
		t.Fatalf("decode proposal: %v", err)
	}
	if propOut.Proposal.Status != models.SchemaProposalPending || propOut.Proposal.Key != "books" {
		t.Fatalf("expected pending books proposal, got %+v", propOut.Proposal)
	}
	// Crucial X08 invariant: proposing alone MUST NOT mutate post_types!
	client.AssertDatabaseCount("post_types", 1)

	// Cancellation leaves schema completely unmutated and blocks subsequent confirmation!
	cancelResp := auth.PostJSON("/dashboard/post-types/ai-proposals/"+propOut.Proposal.ID+"/cancel", map[string]any{}).AssertOK()
	var cancelOut struct {
		Proposal models.PersistedSchemaProposal `json:"proposal"`
	}
	_ = json.Unmarshal([]byte(cancelResp.Body), &cancelOut)
	if cancelOut.Proposal.Status != models.SchemaProposalCancelled {
		t.Fatalf("expected cancelled status, got %+v", cancelOut.Proposal)
	}
	client.AssertDatabaseCount("post_types", 1)
	auth.PostJSON("/dashboard/post-types/ai-proposals/"+propOut.Proposal.ID+"/confirm", map[string]any{}).AssertStatus(http.StatusConflict)
	client.AssertDatabaseCount("post_types", 1)

	// 4. Fresh proposal + explicit operator confirmation -> creates draft post type via ordinary builder!
	prop2Resp := auth.PostJSON("/dashboard/post-types/ai-proposals", map[string]any{
		"prompt": "Create Book collection linked to Author",
	}).AssertStatus(http.StatusCreated)
	var prop2Out struct {
		Proposal models.PersistedSchemaProposal `json:"proposal"`
	}
	_ = json.Unmarshal([]byte(prop2Resp.Body), &prop2Out)

	confirmResp := auth.PostJSON("/dashboard/post-types/ai-proposals/"+prop2Out.Proposal.ID+"/confirm", map[string]any{}).AssertOK()
	var confirmOut struct {
		Proposal models.PersistedSchemaProposal `json:"proposal"`
	}
	_ = json.Unmarshal([]byte(confirmResp.Body), &confirmOut)
	if confirmOut.Proposal.Status != models.SchemaProposalConfirmed || confirmOut.Proposal.CreatedTypeID == "" {
		t.Fatalf("expected confirmed proposal with createdTypeId, got %+v", confirmOut.Proposal)
	}

	// Double-confirm is rejected with 409 Conflict.
	auth.PostJSON("/dashboard/post-types/ai-proposals/"+prop2Out.Proposal.ID+"/confirm", map[string]any{}).AssertStatus(http.StatusConflict)

	// Verify created Books type exists in ordinary builder with its Author relation!
	client.AssertDatabaseCount("post_types", 2)
	booksType, err := posttypes.Get(client.Context(), confirmOut.Proposal.CreatedTypeID, false)
	if err != nil {
		t.Fatalf("load created books type: %v", err)
	}
	if booksType.Key != "books" || len(booksType.Fields) != 2 || booksType.Fields[1].Constraints == nil || booksType.Fields[1].Constraints.TargetTypeKey != "authors" {
		t.Fatalf("unexpected confirmed post type schema: %+v", booksType)
	}

	// Verify audit trail recorded confirmation!
	auditPage, err := auditactions.Search(client.Context(), auditactions.Filter{Event: "ai.schema_proposal.confirmed"})
	if err != nil || len(auditPage.Items) != 1 {
		t.Fatalf("expected 1 ai.schema_proposal.confirmed audit entry, got %+v (err=%v)", auditPage.Items, err)
	}
}
