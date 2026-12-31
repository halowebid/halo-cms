package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
)

func TestDeliveryKeyRenameB52(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "headline", Label: "Title", Kind: "text", Required: true},
		{Key: "summary", Label: "Summary", Kind: "text"},
	})
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"headline", "summary"}}); err != nil {
		t.Fatal(err)
	}
	auth.PostJSON(postTypesPath+"/"+pt.ID+"/fields/"+pt.Fields[0].ID+"/rename", map[string]string{"newKey": "title"}).AssertOK()
	if _, err := delivery.SaveSettings(client.Context(), delivery.SettingsInput{GraphQLEnabled: true, OpenAPIPublic: true, MaxPageSize: 25, MaxDepth: 4, MaxQueryCost: 40}); err != nil {
		t.Fatal(err)
	}
	policy := url.Values{"graphqlEnabled": {"true"}, "typeId": {pt.ID}, "publicRead": {"true"}, "allowedFieldsCsv": {"title,summary"}, "apiVersion": {"1"}}
	policy.Set("keyAliasesJson", `{"summary":"title"}`)
	auth.From("/dashboard/integrations").Post("/dashboard/integrations/delivery-policies", policy).AssertInvalid("keyAliases")
	policy.Set("keyAliasesJson", `{"headline":"title"," headline ":"summary"}`)
	auth.From("/dashboard/integrations").Post("/dashboard/integrations/delivery-policies", policy).AssertInvalid("keyAliases")
	policy.Set("keyAliasesJson", `{"headline":"title"}`)
	auth.Post("/dashboard/integrations/delivery-policies", policy).AssertValid()
	_, token, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Rename writer", Audience: models.TokenAudienceContent,
		Grants: map[string][]string{"articles": {"read", "create", "update", "publish"}}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithHeader("Authorization", "Bearer "+token)
	api.PostJSON("/api/v2/articles", map[string]map[string]string{"data": {"headline": "same", "title": "same"}}).AssertStatus(http.StatusBadRequest).AssertSee("Conflicting input")
	created := api.PostJSON("/api/v2/articles", map[string]map[string]string{"data": {"headline": "Original", "summary": "Keep"}}).AssertStatus(http.StatusCreated).AssertSee(`"title":"Original"`).AssertDontSee(`"headline"`)
	var result struct {
		Data struct {
			DocumentID string `json:"documentId"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(created.Body), &result); err != nil || result.Data.DocumentID == "" {
		t.Fatalf("missing document ID: %s (%v)", created.Body, err)
	}
	path := "/api/v2/articles/" + result.Data.DocumentID
	api.PutJSON(path, map[string]map[string]json.RawMessage{"data": {"headline": nil, "title": json.RawMessage(`"Replacement"`)}}).AssertStatus(http.StatusBadRequest).AssertSee("Conflicting input")
	api.PostJSON("/api/graphql", map[string]string{"query": `mutation { updateArticles(documentId: "` + result.Data.DocumentID + `", data: {headline: "Old", title: "New"}) { title } }`}).AssertOK().AssertSee("VALIDATION_ERROR").AssertSee("Conflicting input")
	client.Get("/api/openapi.json").AssertOK().AssertSee(`"title"`).AssertDontSee(`"headline"`)
	client.PostJSON("/api/graphql", map[string]string{"query": `query { __schema { types { name key fields } } }`}).AssertOK().AssertSee(`"title"`).AssertDontSee(`"headline"`)
	api.Get(path).AssertOK().AssertSee(`"title":"Original"`).AssertSee(`"summary":"Keep"`).AssertDontSee(`"headline"`)
}

func TestDeliveryKeyRenameB52PublishedSchemaUsesActiveRevision(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{{Key: "title", Label: "Title", Kind: "text"}})
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"title"}, KeyAliases: map[string]string{"headline": "title"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := delivery.SaveSettings(client.Context(), delivery.SettingsInput{GraphQLEnabled: true, OpenAPIPublic: true, MaxPageSize: 25, MaxDepth: 4, MaxQueryCost: 40}); err != nil {
		t.Fatal(err)
	}
	fields := append([]models.Field(nil), pt.Fields...)
	fields = append(fields, models.Field{Key: "headline", Label: "Headline", Kind: "text"})
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	auth.Patch(postTypesPath+"/"+pt.ID, url.Values{"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "candidateId": {pt.CandidateID}, "activeId": {pt.CandidateID}, "fieldsJson": {string(raw)}}).AssertValid()
	client.Get("/api/openapi.json").AssertOK().AssertSee(`"title"`).AssertDontSee(`"headline"`)

	_, token, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Schema writer", Audience: models.TokenAudienceContent,
		Grants: map[string][]string{"articles": {"read", "create", "publish"}}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: pt.ID, GraphQLEnabled: true, KeyAliases: map[string]string{"headline": "title"}}); err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Authorization", "Bearer "+token).PostJSON("/api/graphql", map[string]string{"query": `query { __schema { types { name key fields } } }`}).AssertOK().AssertSee(`"title"`).AssertDontSee(`"headline"`)
	candidate, err := posttypes.Get(client.Context(), pt.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {candidate.CandidateID}, "activeId": {pt.CandidateID}}).AssertValid()
	client.WithHeader("Authorization", "Bearer "+token).PostJSON("/api/v2/articles", map[string]map[string]string{
		"data": {"title": "Title value", "headline": "Headline value"},
	}).AssertStatus(http.StatusCreated).AssertSee(`"title":"Title value"`)
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"title", "headline"}}); err != nil {
		t.Fatal(err)
	}
	client.Get("/api/v2/articles").AssertOK().AssertSee(`"title":"Title value"`).AssertSee(`"headline":"Headline value"`)
}
