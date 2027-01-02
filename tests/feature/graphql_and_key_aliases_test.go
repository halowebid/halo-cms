package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestGraphQLA11A12A13A14AndRESTParityB50B51B52(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess(admin.ID)

	agentPT := createAndActivateType(t, auth, "Agent", "Agents", "agents", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
		{Key: "commission_secret", Label: "Commission Secret", Kind: "text"},
	})
	agentF := map[string]string{}
	for _, f := range agentPT.Fields {
		agentF[f.Key] = f.ID
	}

	listingPT := createAndActivateType(t, auth, "Listing", "Listings", "listings", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "price", Label: "Price", Kind: "money", Constraints: &models.Constraints{Currencies: []string{"EUR", "USD"}}},
		{Key: "owner_code", Label: "Owner Code", Kind: "text"},
		{Key: "agent", Label: "Agent", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "agents"}},
	})
	listF := map[string]string{}
	for _, f := range listingPT.Fields {
		listF[f.Key] = f.ID
	}

	// Enable GraphQL + public policies + key alias "headline" -> "title" (B52).
	if _, err := delivery.SaveSettings(ctx, delivery.SettingsInput{
		GraphQLEnabled: true,
		OpenAPIPublic:  false,
		MaxPageSize:    25,
		MaxDepth:       4,
		MaxQueryCost:   40,
	}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if _, err := delivery.SavePolicy(ctx, delivery.PolicyInput{
		TypeID:         agentPT.ID,
		PublicRead:     true,
		AllowedFields:  []string{"name"},
		PrivateFields:  []string{"commission_secret"},
		GraphQLEnabled: true,
		APIVersion:     1,
	}); err != nil {
		t.Fatalf("save agent policy: %v", err)
	}
	if _, err := delivery.SavePolicy(ctx, delivery.PolicyInput{
		TypeID:         listingPT.ID,
		PublicRead:     true,
		AllowedFields:  []string{"title", "price", "agent"},
		PrivateFields:  []string{"owner_code"},
		KeyAliases:     map[string]string{"headline": "title"},
		GraphQLEnabled: true,
		APIVersion:     1,
	}); err != nil {
		t.Fatalf("save listing policy: %v", err)
	}

	// Publish one agent and two localized French listings with exact money values.
	aVals, _ := json.Marshal(map[string]any{agentF["name"]: "Claire", agentF["commission_secret"]: "12.5%"})
	agentID, err := entries.Write(ctx, scope, agentPT.ID, "", "create", entries.Input{
		SchemaRevision: agentPT.CandidateID, OperationID: "gql-ag-1", ChangesJSON: string(aVals), ClearJSON: "[]",
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	agEntry, _ := entries.Get(ctx, scope, agentPT.ID, agentID, "")
	if err := entries.Publish(ctx, scope, agentPT.ID, agentID, entries.PublicationInput{
		Input: entries.Input{SchemaRevision: agentPT.CandidateID, ExpectedDraft: agEntry.DraftID},
	}); err != nil {
		t.Fatalf("publish agent: %v", err)
	}

	seedListing := func(op, enTitle, frTitle, amount string) string {
		enMap := map[string]any{
			listF["title"]:      enTitle,
			listF["price"]:      map[string]any{"amount": amount, "currency": "EUR"},
			listF["owner_code"]: "SEC-" + op,
			listF["agent"]:      agentID,
		}
		enRaw, _ := json.Marshal(enMap)
		docID, err := entries.Write(ctx, scope, listingPT.ID, "", "create", entries.Input{
			SchemaRevision: listingPT.CandidateID, OperationID: op + "-en", Locale: "en", ChangesJSON: string(enRaw), ClearJSON: "[]",
		})
		if err != nil {
			t.Fatalf("create en listing: %v", err)
		}
		enE, _ := entries.Get(ctx, scope, listingPT.ID, docID, "en")
		if err := entries.Publish(ctx, scope, listingPT.ID, docID, entries.PublicationInput{
			Input: entries.Input{SchemaRevision: listingPT.CandidateID, ExpectedDraft: enE.DraftID, Locale: "en"},
		}); err != nil {
			t.Fatalf("publish en listing: %v", err)
		}
		frRaw, _ := json.Marshal(map[string]any{listF["title"]: frTitle})
		if _, err := entries.Write(ctx, scope, listingPT.ID, docID, "update", entries.Input{
			SchemaRevision: listingPT.CandidateID, OperationID: op + "-fr", Locale: "fr", ChangesJSON: string(frRaw), ClearJSON: "[]",
		}); err != nil {
			t.Fatalf("write fr listing: %v", err)
		}
		frE, _ := entries.Get(ctx, scope, listingPT.ID, docID, "fr")
		if err := entries.Publish(ctx, scope, listingPT.ID, docID, entries.PublicationInput{
			Input: entries.Input{SchemaRevision: listingPT.CandidateID, ExpectedDraft: frE.DraftID, Locale: "fr"},
		}); err != nil {
			t.Fatalf("publish fr listing: %v", err)
		}
		return docID
	}
	villa1ID := seedListing("v1", "Villa Coast", "Villa Cote", "1250000.50")
	villa2ID := seedListing("v2", "Chalet Alps", "Chalet Alpes", "890000.25")

	// A11: __schema introspection exposes permitted Listing fields and excludes private owner_code.
	introResp := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { __schema { types { name key fields } } }`,
	}).AssertOK()
	introResp.AssertSee(`"Listings"`).AssertSee(`"price"`).AssertDontSee("owner_code").AssertDontSee("commission_secret")

	// A12 & B50: French listing parity between REST v2 and GraphQL connection (exact order, IDs, money values, relation).
	restResp := client.Get("/api/v2/listings?locale=fr&sort[0]=price:asc&populate[agent][fields][0]=name").AssertOK()
	var restData struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(restResp.Body), &restData); err != nil {
		t.Fatalf("decode rest listings: %v", err)
	}
	gqlResp := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { listings(locale: "fr", sort: ["price:asc"]) { nodes { documentId title price agent { name } } pageInfo { total pageCount } } }`,
	}).AssertOK()
	var gqlData struct {
		Data struct {
			Listings struct {
				Nodes    []map[string]any `json:"nodes"`
				PageInfo struct {
					Total int `json:"total"`
				} `json:"pageInfo"`
			} `json:"listings"`
		} `json:"data"`
		Errors []delivery.GraphQLError `json:"errors"`
	}
	if err := json.Unmarshal([]byte(gqlResp.Body), &gqlData); err != nil {
		t.Fatalf("decode gql listings: %v body=%s", err, gqlResp.Body)
	}
	if len(gqlData.Errors) != 0 || gqlData.Data.Listings.PageInfo.Total != 2 || len(gqlData.Data.Listings.Nodes) != 2 {
		t.Fatalf("B50 unexpected graphql response: %+v", gqlData)
	}
	if gqlData.Data.Listings.Nodes[0]["documentId"] != villa2ID || gqlData.Data.Listings.Nodes[1]["documentId"] != villa1ID {
		t.Fatalf("B50 order mismatch: got %v, %v", gqlData.Data.Listings.Nodes[0]["documentId"], gqlData.Data.Listings.Nodes[1]["documentId"])
	}
	if restData.Data[0]["documentId"] != gqlData.Data.Listings.Nodes[0]["documentId"] ||
		restData.Data[1]["documentId"] != gqlData.Data.Listings.Nodes[1]["documentId"] {
		t.Fatalf("B50 REST vs GraphQL ID order diverged")
	}
	price0, _ := gqlData.Data.Listings.Nodes[0]["price"].(map[string]any)
	if price0["amount"] != "890000.25" || price0["currency"] != "EUR" {
		t.Fatalf("B50 expected exact money 890000.25 EUR, got %+v", price0)
	}
	gqlResp.AssertSee("Claire").AssertDontSee("SEC-").AssertDontSee("12.5%")

	// A14 & B51: Invalid syntax, nonexistent field, private field selection, and over-depth query all fail cleanly.
	synResp := client.PostJSON("/api/graphql", map[string]any{"query": `query { listings { `}).AssertOK()
	synResp.AssertSee("GRAPHQL_PARSE_FAILED")

	nonExist := client.PostJSON("/api/graphql", map[string]any{"query": `query { listings { documentId bogusField } }`}).AssertOK()
	nonExist.AssertSee("VALIDATION_ERROR").AssertSee("bogusField")

	privField := client.PostJSON("/api/graphql", map[string]any{"query": `query { listings { documentId owner_code } }`}).AssertOK()
	privField.AssertSee("VALIDATION_ERROR").AssertDontSee("SEC-")

	privNested := client.PostJSON("/api/graphql", map[string]any{"query": `query { listings { documentId agent { name commission_secret } } }`}).AssertOK()
	privNested.AssertSee("VALIDATION_ERROR").AssertDontSee("12.5%")

	deepResp := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { listings { a { b { c { d { e } } } } } }`,
	}).AssertOK()
	deepResp.AssertSee("QUERY_DEPTH_LIMIT").AssertDontSee(`"total"`).AssertDontSee(villa1ID).AssertDontSee(villa2ID)

	for _, query := range []string{"filters[owner_code][$eq]=SEC-v1", "sort[0]=owner_code:asc", "filters[$not][$not][$not][$not][$not][title][$eq]=Villa"} {
		client.Get("/api/v2/listings?locale=fr&" + query).AssertStatus(http.StatusBadRequest).
			AssertDontSee(`"total"`).AssertDontSee(villa1ID).AssertDontSee(villa2ID).AssertDontSee("SEC-")
	}
	for _, argument := range []string{`filters: {owner_code: {"$eq": "SEC-v1"}}`, `sort: ["owner_code:asc"]`} {
		client.PostJSON("/api/graphql", map[string]string{"query": `query { listings(locale: "fr", ` + argument + `) { nodes { documentId } pageInfo { total } } }`}).AssertOK().
			AssertSee("VALIDATION_ERROR").AssertDontSee(`"total"`).AssertDontSee(villa1ID).AssertDontSee(villa2ID).AssertDontSee("SEC-")
	}
	for _, query := range []string{`{ listings { nodes { agent { name {`, `{ listings(filters: ` + strings.Repeat("[", 100)} {
		client.PostJSON("/api/graphql", map[string]string{"query": query}).AssertOK().AssertSee("QUERY_DEPTH_LIMIT").AssertDontSee(`"total"`).AssertDontSee(villa1ID).AssertDontSee(villa2ID)
	}

	// A13: Custom extension type, custom resolver with Authorize/Policy/Middleware, and DisableOperation.
	t.Cleanup(delivery.ResetDefaultGraphQLExtensions)
	ext := delivery.DefaultGraphQLExtensions()
	ext.DisableOperation("listingsItem")
	ext.RegisterType(delivery.GraphQLCustomType{
		Name:   "MarketSummary",
		Fields: []map[string]string{{"name": "region", "kind": "string"}},
	})
	mwRan := false
	ext.RegisterResolver("query", "marketSummary", delivery.GraphQLResolverDef{
		Authorize: func(_ context.Context, caller delivery.Caller) error {
			if caller.Anonymous {
				return models.ErrForbidden
			}
			return nil
		},
		Policy: func(_ context.Context, _ delivery.Caller, args map[string]any) error {
			if args["region"] == "restricted" {
				return models.ErrForbidden
			}
			return nil
		},
		Middleware: []delivery.GraphQLMiddleware{
			func(next delivery.GraphQLResolverFunc) delivery.GraphQLResolverFunc {
				return func(ctx context.Context, caller delivery.Caller, args map[string]any) (any, error) {
					mwRan = true
					return next(ctx, caller, args)
				}
			},
		},
		Resolve: func(_ context.Context, _ delivery.Caller, args map[string]any) (any, error) {
			return map[string]any{"region": args["region"]}, nil
		},
	})

	// Disabled generated operation rejected.
	client.PostJSON("/api/graphql", map[string]any{
		"query": `query { listingsItem(documentId: "` + villa1ID + `") { documentId } }`,
	}).AssertOK().AssertSee("OPERATION_DISABLED")

	// Anonymous call to custom resolver rejected by Authorize.
	client.PostJSON("/api/graphql", map[string]any{
		"query": `query { marketSummary(region: "eu") { region } }`,
	}).AssertOK().AssertSee("FORBIDDEN")

	_, rwRaw, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name: "GQL RW", Audience: models.TokenAudienceContent,
		Scopes:  []string{"content:read", "content:write", "content:publish"},
		Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create gql token: %v", err)
	}
	rwClient := client.WithHeader("Authorization", "Bearer "+rwRaw)

	// Authorized call passes Policy & runs Middleware; restricted policy region denied.
	rwClient.PostJSON("/api/graphql", map[string]any{
		"query": `query { marketSummary(region: "eu") { region } }`,
	}).AssertOK().AssertSee(`"eu"`)
	if !mwRan {
		t.Fatalf("A13: expected custom GraphQL middleware to execute")
	}
	rwClient.PostJSON("/api/graphql", map[string]any{
		"query": `query { marketSummary(region: "restricted") { region } }`,
	}).AssertOK().AssertSee("FORBIDDEN")

	// B52: Key alias ("headline" -> "title") works alone; supplying BOTH "headline" and "title" rejects with conflict error!
	aliasResp := rwClient.PostJSON("/api/v2/listings", map[string]any{
		"data": map[string]any{"headline": "Alias Created"},
	}).AssertStatus(http.StatusCreated)
	aliasResp.AssertSee(`"Alias Created"`)

	conflictResp := rwClient.PostJSON("/api/v2/listings", map[string]any{
		"data": map[string]any{"headline": "Old Name", "title": "New Name"},
	}).AssertStatus(http.StatusBadRequest)
	if !strings.Contains(conflictResp.Body, "Conflicting input") {
		t.Fatalf("B52: expected conflicting alias+canonical key error, got %s", conflictResp.Body)
	}

	// A11: Disabling GraphQL returns 404.
	if _, err := delivery.SaveSettings(ctx, delivery.SettingsInput{
		GraphQLEnabled: false,
		MaxPageSize:    25,
		MaxDepth:       4,
		MaxQueryCost:   40,
	}); err != nil {
		t.Fatalf("disable graphql: %v", err)
	}
	client.PostJSON("/api/graphql", map[string]any{"query": `query { listings { documentId } }`}).AssertStatus(http.StatusNotFound)
}
