package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestAPIHistoryToggleAndDeliveryPublicationTimestamps(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess(admin.Email)

	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	if _, err := delivery.SavePolicy(ctx, delivery.PolicyInput{
		TypeID:         pt.ID,
		PublicRead:     true,
		AllowedFields:  []string{"title", "slug"},
		APIVersion:     1,
		GraphQLEnabled: true,
	}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	_, rawTok, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name:     "Full Content Token",
		Audience: models.TokenAudienceContent,
		Grants: map[string][]string{
			"articles": {"read", "read_draft", "create", "update", "publish", "delete"},
		},
		Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}

	// Default settings must have RecordAPIHistory = true.
	initialSettings, err := delivery.GetSettings(ctx)
	if err != nil {
		t.Fatalf("get initial settings: %v", err)
	}
	if !initialSettings.RecordAPIHistory {
		t.Fatalf("expected RecordAPIHistory default true, got false")
	}

	// 1. Disable API history + enable GraphQL via dashboard settings route (D14).
	auth.Post("/dashboard/integrations/delivery-settings", url.Values{
		"graphqlEnabled":   {"true"},
		"openapiPublic":    {"false"},
		"recordApiHistory": {"false"},
		"maxPageSize":      {"100"},
		"maxDepth":         {"4"},
		"maxQueryCost":     {"100"},
	}).AssertRedirect("/dashboard/integrations")

	updatedSettings, err := delivery.GetSettings(ctx)
	if err != nil {
		t.Fatalf("get updated settings: %v", err)
	}
	if updatedSettings.RecordAPIHistory {
		t.Fatalf("expected RecordAPIHistory false after toggling off")
	}

	apiClient := client.WithHeader("Authorization", "Bearer "+rawTok)

	// 2. REST draft create + multiple REST draft updates with API history disabled.
	createDraftRes := apiClient.PostJSON("/api/v2/articles?status=draft", map[string]any{
		"data": map[string]any{"title": "Draft V1", "slug": "draft-v1"},
	})
	createDraftRes.AssertStatus(201)
	var createdDraft struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(createDraftRes.Body), &createdDraft); err != nil {
		t.Fatalf("decode created draft: %v", err)
	}
	docID, _ := createdDraft.Data["documentId"].(string)
	if docID == "" {
		t.Fatalf("expected documentId from REST create")
	}
	if _, hasPub := createdDraft.Data["publishedAt"]; hasPub {
		t.Fatalf("expected never-published draft to omit publishedAt, got %v", createdDraft.Data["publishedAt"])
	}

	apiClient.PutJSON("/api/v2/articles/"+docID+"?status=draft", map[string]any{
		"data": map[string]any{"title": "Draft V2"},
	}).AssertOK()
	apiClient.PutJSON("/api/v2/articles/"+docID+"?status=draft", map[string]any{
		"data": map[string]any{"title": "Draft V3"},
	}).AssertOK()

	revsAfterAPIDrafts, err := entries.ListRevisions(ctx, scope, pt.ID, docID, "")
	if err != nil {
		t.Fatalf("list revisions after API drafts: %v", err)
	}
	if len(revsAfterAPIDrafts) != 1 {
		t.Fatalf("expected 1 revision when API history is disabled across draft REST writes, got %d", len(revsAfterAPIDrafts))
	}

	// 3. Publish via REST PUT (default status=published), then travel +30m and republish via REST PUT.
	putPubRes1 := apiClient.PutJSON("/api/v2/articles/"+docID, map[string]any{
		"data": map[string]any{"title": "Published V1"},
	})
	putPubRes1.AssertOK()
	var pub1 struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(putPubRes1.Body), &pub1); err != nil {
		t.Fatalf("decode pub1: %v", err)
	}
	firstPubAt, _ := pub1.Data["firstPublishedAt"].(string)
	pubAt1, _ := pub1.Data["publishedAt"].(string)
	if firstPubAt == "" || pubAt1 == "" {
		t.Fatalf("expected publishedAt and firstPublishedAt on REST published response, got %+v", pub1.Data)
	}

	client.Travel(30 * time.Minute)
	putPubRes2 := apiClient.PutJSON("/api/v2/articles/"+docID, map[string]any{
		"data": map[string]any{"title": "Published V2"},
	})
	putPubRes2.AssertOK()
	var pub2 struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(putPubRes2.Body), &pub2); err != nil {
		t.Fatalf("decode pub2: %v", err)
	}
	if pub2.Data["firstPublishedAt"] != firstPubAt {
		t.Fatalf("expected firstPublishedAt %q to remain unchanged on republish, got %v", firstPubAt, pub2.Data["firstPublishedAt"])
	}
	if pub2.Data["publishedAt"] == pubAt1 {
		t.Fatalf("expected publishedAt to advance on republish, still %q", pubAt1)
	}

	revsAfterAPIPub, err := entries.ListRevisions(ctx, scope, pt.ID, docID, "")
	if err != nil {
		t.Fatalf("list revisions after API publish: %v", err)
	}
	if len(revsAfterAPIPub) != 1 {
		t.Fatalf("expected 1 revision after published REST writes with API history disabled, got %d", len(revsAfterAPIPub))
	}

	// 4. Compare with an Admin UI edit: admin edits ALWAYS keep revision history even when API history is off (D14).
	entryNow, err := entries.Get(ctx, scope, pt.ID, docID, "")
	if err != nil {
		t.Fatalf("get entry for admin edit: %v", err)
	}
	adminChanges, _ := json.Marshal(map[string]any{ids["title"]: "Admin Edit V3"})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
		"schemaRevision": {pt.CandidateID},
		"expectedDraft":  {entryNow.DraftID},
		"operationId":    {"admin-edit-history-check"},
		"changesJson":    {string(adminChanges)},
		"clearJson":      {"[]"},
	}).AssertValid()

	revsAfterAdminEdit, err := entries.ListRevisions(ctx, scope, pt.ID, docID, "")
	if err != nil {
		t.Fatalf("list revisions after admin edit: %v", err)
	}
	if len(revsAfterAdminEdit) != 2 {
		t.Fatalf("expected admin edit to preserve prior snapshot (2 revisions), got %d", len(revsAfterAdminEdit))
	}

	// 5. Verify Delivery REST GET (with sort by publishedAt) and GraphQL expose publishedAt + firstPublishedAt.
	listRes := client.Get("/api/v2/articles?sort[0]=publishedAt:desc")
	listRes.AssertOK()
	var listBody struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(listRes.Body), &listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody.Data) != 1 || listBody.Data[0]["publishedAt"] != pub2.Data["publishedAt"] || listBody.Data[0]["firstPublishedAt"] != firstPubAt {
		t.Fatalf("expected REST list to expose publishedAt and firstPublishedAt, got %+v", listBody.Data)
	}

	gqlRes := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { articles { documentId title publishedAt firstPublishedAt } }`,
	})
	gqlRes.AssertOK()
	var gqlBody struct {
		Data struct {
			Articles []map[string]any `json:"articles"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.Unmarshal([]byte(gqlRes.Body), &gqlBody); err != nil {
		t.Fatalf("decode graphql: %v", err)
	}
	if len(gqlBody.Errors) > 0 || len(gqlBody.Data.Articles) != 1 {
		t.Fatalf("expected clean GraphQL result, got errors=%v articles=%v", gqlBody.Errors, gqlBody.Data.Articles)
	}
	if gqlBody.Data.Articles[0]["publishedAt"] != pub2.Data["publishedAt"] || gqlBody.Data.Articles[0]["firstPublishedAt"] != firstPubAt {
		t.Fatalf("expected GraphQL to expose publishedAt and firstPublishedAt, got %+v", gqlBody.Data.Articles[0])
	}
}
