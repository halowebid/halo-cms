package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestGraphQLExtensionsBoundsFailuresAndRESTErrorContractA09A13A14(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()

	defer delivery.ResetDefaultGraphQLExtensions()
	delivery.ResetDefaultGraphQLExtensions()

	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "secret_note", Label: "Secret note", Kind: "text"},
	})
	hiddenPT := createAndActivateType(t, auth, "HiddenNote", "HiddenNotes", "hidden_notes", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})

	_, _ = delivery.SavePolicy(ctx, delivery.PolicyInput{
		TypeID:         articlePT.ID,
		PublicRead:     true,
		AllowedFields:  []string{"title"},
		PrivateFields:  []string{"secret_note"},
		APIVersion:     1,
		GraphQLEnabled: true,
	})
	// Per-type GraphQL disabled for hidden_notes.
	_, _ = delivery.SavePolicy(ctx, delivery.PolicyInput{
		TypeID:         hiddenPT.ID,
		PublicRead:     true,
		AllowedFields:  []string{"title"},
		APIVersion:     1,
		GraphQLEnabled: false,
	})
	_, _ = delivery.SaveSettings(ctx, delivery.SettingsInput{
		GraphQLEnabled: true,
		OpenAPIPublic:  false,
		MaxPageSize:    5,
		MaxDepth:       3,
		MaxQueryCost:   20,
	})

	_, rawTok, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name:     "GraphQL Content Writer",
		Audience: models.TokenAudienceContent,
		Grants: map[string][]string{
			"articles": {"read", "create", "update", "publish", "delete"},
		},
		Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	authed := client.WithHeader("Authorization", "Bearer "+rawTok)

	// 1. A09 REST Error Contract: missing `data` wrapper returns 400 with error.status/name/message/details and zero leaks.
	badWrite := authed.PostJSON("/api/v2/articles", map[string]any{"title": "Missing data wrapper"})
	badWrite.AssertStatus(http.StatusBadRequest)
	var errEnv struct {
		Error struct {
			Status  int    `json:"status"`
			Name    string `json:"name"`
			Message string `json:"message"`
			Details any    `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(badWrite.Body), &errEnv); err != nil {
		t.Fatalf("decode A09 error envelope: %v body=%s", err, badWrite.Body)
	}
	if errEnv.Error.Status != 400 || errEnv.Error.Name == "" || errEnv.Error.Message == "" {
		t.Fatalf("invalid A09 error envelope: %+v", errEnv.Error)
	}
	for _, leak := range []string{"SELECT", "INSERT", "goroutine", "panic", "sqlite"} {
		if strings.Contains(badWrite.Body, leak) {
			t.Fatalf("error body leaked internal detail %q: %s", leak, badWrite.Body)
		}
	}

	// Missing doc -> 404, invalid credentials -> 401, anonymous write -> 403.
	client.Get("/api/v2/articles/nonexistent-id-000").AssertStatus(http.StatusNotFound)
	client.WithHeader("Authorization", "Bearer invalid-token-xyz").Get("/api/v2/articles").AssertStatus(http.StatusUnauthorized)
	client.PostJSON("/api/v2/articles", map[string]any{"data": map[string]any{"title": "No Auth"}}).AssertStatus(http.StatusForbidden)

	// Create one published article via REST.
	createRes := authed.PostJSON("/api/v2/articles", map[string]any{
		"data": map[string]any{"title": "GraphQL Ready Article"},
	})
	createRes.AssertStatus(http.StatusCreated)
	var created struct {
		Data struct {
			DocumentID string `json:"documentId"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(createRes.Body), &created)
	docID := created.Data.DocumentID

	// 2. A13: Disable a generated operation (deleteArticles) + add custom type & resolver with auth, policy & middleware!
	ext := delivery.DefaultGraphQLExtensions()
	ext.DisableOperation("deleteArticles")
	ext.RegisterType(delivery.GraphQLCustomType{
		Name: "EditorialDigest",
		Fields: []map[string]string{
			{"name": "headline", "kind": "string"},
			{"name": "viaMiddleware", "kind": "boolean"},
		},
	})
	ext.RegisterResolver("query", "editorialDigest", delivery.GraphQLResolverDef{
		Authorize: func(_ context.Context, caller delivery.Caller) error {
			if caller.Anonymous || caller.Token == nil {
				return models.ErrForbidden
			}
			return nil
		},
		Policy: func(_ context.Context, _ delivery.Caller, args map[string]any) error {
			if channel, _ := args["channel"].(string); channel == "restricted" {
				return models.ErrForbidden
			}
			return nil
		},
		Middleware: []delivery.GraphQLMiddleware{
			func(next delivery.GraphQLResolverFunc) delivery.GraphQLResolverFunc {
				return func(ctx context.Context, caller delivery.Caller, args map[string]any) (any, error) {
					res, err := next(ctx, caller, args)
					if err != nil {
						return nil, err
					}
					if m, ok := res.(map[string]any); ok {
						m["viaMiddleware"] = true
					}
					return res, nil
				}
			},
		},
		Resolve: func(_ context.Context, _ delivery.Caller, args map[string]any) (any, error) {
			ch, _ := args["channel"].(string)
			return map[string]any{"headline": "Digest for " + ch, "viaMiddleware": false}, nil
		},
	})

	// Introspection includes Articles and EditorialDigest, but excludes per-type disabled HiddenNotes!
	schemaRes := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { __schema { types { name } } }`,
	}).AssertOK()
	schemaRes.AssertSee(`"Articles"`).AssertSee(`"EditorialDigest"`).AssertDontSee(`"HiddenNotes"`)

	// Direct query on per-type GraphQL-disabled hidden_notes is forbidden!
	hiddenRes := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { hidden_notes { documentId title } }`,
	}).AssertOK()
	hiddenRes.AssertSee(`"FORBIDDEN"`)

	// Disabled generated mutation deleteArticles returns OPERATION_DISABLED and leaves document intact!
	disabledMut := authed.PostJSON("/api/graphql", map[string]any{
		"query": `mutation { deleteArticles(documentId: "` + docID + `") { deleted } }`,
	}).AssertOK()
	disabledMut.AssertSee(`"OPERATION_DISABLED"`)
	client.Get("/api/v2/articles/" + docID).AssertOK().AssertSee("GraphQL Ready Article")

	// Custom resolver: anonymous denied, policy-denied channel rejected, authorized allowed with middleware flag!
	client.PostJSON("/api/graphql", map[string]any{
		"query": `query { editorialDigest(channel: "public") { headline viaMiddleware } }`,
	}).AssertOK().AssertSee(`"FORBIDDEN"`).AssertDontSee("Digest for")

	authed.PostJSON("/api/graphql", map[string]any{
		"query": `query { editorialDigest(channel: "restricted") { headline viaMiddleware } }`,
	}).AssertOK().AssertSee(`"FORBIDDEN"`).AssertDontSee("Digest for")

	okCustom := authed.PostJSON("/api/graphql", map[string]any{
		"query": `query { editorialDigest(channel: "public") { headline viaMiddleware } }`,
	}).AssertOK()
	okCustom.AssertSee(`"Digest for public"`).AssertSee(`"viaMiddleware":true`).AssertDontSee(`"errors"`)

	// 3. A13 / A14: Over-limit pageSize, invalid syntax, and nonexistent field fail cleanly with zero partial disclosure.
	overLimit := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { articles(pagination: { page: 1, pageSize: 50 }) { documentId title } }`,
	}).AssertOK()
	overLimit.AssertSee(`"VALIDATION_ERROR"`).AssertDontSee("GraphQL Ready Article")

	syntaxErr := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { articles { title `,
	}).AssertOK()
	syntaxErr.AssertSee(`"GRAPHQL_PARSE_FAILED"`)

	unknownField := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { nonexistentCollection { documentId } }`,
	}).AssertOK()
	unknownField.AssertSee(`"VALIDATION_ERROR"`)
}
