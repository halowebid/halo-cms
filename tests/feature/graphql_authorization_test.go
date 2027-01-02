package feature_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/models"
)

func TestGraphQLDeniedResolverDoesNotDiscloseDataA13A14(t *testing.T) {
	client, _, _ := setupDeliveryEnv(t)
	if _, err := delivery.SaveSettings(client.Context(), delivery.SettingsInput{
		GraphQLEnabled: true,
		MaxPageSize:    10,
		MaxDepth:       4,
		MaxQueryCost:   40,
	}); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	delivery.ResetDefaultGraphQLExtensions()
	t.Cleanup(delivery.ResetDefaultGraphQLExtensions)
	ext := delivery.DefaultGraphQLExtensions()
	resolved := false
	ext.RegisterResolver("query", "publicMessage", delivery.GraphQLResolverDef{
		Resolve: func(context.Context, delivery.Caller, map[string]interface{}) (interface{}, error) {
			return "public", nil
		},
	})
	ext.RegisterResolver("query", "privateMessage", delivery.GraphQLResolverDef{
		Authorize: func(context.Context, delivery.Caller) error {
			return models.ErrForbidden
		},
		Resolve: func(context.Context, delivery.Caller, map[string]interface{}) (interface{}, error) {
			resolved = true
			return "private secret", nil
		},
	})

	response := client.PostJSON("/api/graphql", map[string]string{
		"query": `query { allowed: publicMessage denied: privateMessage }`,
	}).AssertOK()
	var body struct {
		Data   map[string]json.RawMessage `json:"data"`
		Errors []delivery.GraphQLError    `json:"errors"`
	}
	if err := json.Unmarshal([]byte(response.Body), &body); err != nil {
		t.Fatalf("decode GraphQL response: %v", err)
	}
	if string(body.Data["allowed"]) != `"public"` || len(body.Errors) != 1 || body.Errors[0].Code != "FORBIDDEN" {
		t.Fatalf("unexpected GraphQL response: %s", response.Body)
	}
	if _, present := body.Data["denied"]; present || resolved {
		t.Fatalf("denied resolver returned data or ran: %s", response.Body)
	}
	response.AssertDontSee("private secret")
}
