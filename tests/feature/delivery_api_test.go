package feature_test

import (
	"bytes"
	"encoding/json"
	"image/color"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func setupDeliveryEnv(t *testing.T) (*laraveltest.Client, *laraveltest.Client, models.User) {
	t.Helper()
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Delivery Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("load admin: %v", err)
	}
	return client, client.ActingAs(&admin), admin
}

func createAndActivateType(t *testing.T, auth *laraveltest.Client, label, plural, key, kind string, localesJSON, defaultLocale string, fields []models.Field) models.PostType {
	t.Helper()
	rawFields, _ := json.Marshal(fields)
	values := url.Values{
		"label":      {label},
		"plural":     {plural},
		"key":        {key},
		"kind":       {kind},
		"fieldsJson": {string(rawFields)},
	}
	if localesJSON != "" {
		values.Set("localesJson", localesJSON)
		values.Set("defaultLocale", defaultLocale)
	}
	auth.Post(postTypesPath, values).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		var list []models.PostType
		props.Where("types", func(v []models.PostType) bool { list = v; return len(v) > 0 }).Etc()
		for _, item := range list {
			if item.Key == key {
				pt = item
			}
		}
	})
	if pt.ID == "" {
		t.Fatalf("post type %q not found after creation", key)
	}
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()
	return pt
}

func TestDeliveryDenyByDefaultPublicProjectionAndTokenLifecycle(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	pt := createAndActivateType(t, auth, "Property", "Properties", "properties", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "owner_note", Label: "Owner note", Kind: "text"},
	})
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	vals, _ := json.Marshal(map[string]any{ids["title"]: "Garden House", ids["owner_note"]: "Secret alarm code"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"del-1"}, "changesJson": {string(vals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID, draftID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {draftID}, "expectedPublished": {""},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")

	// B49: Activation and an unauthorized policy change do not grant public access.
	client.Get("/api/v2/properties").AssertStatus(http.StatusForbidden).AssertDontSee("Garden House")
	client.Get("/api/v2/properties/" + docID).AssertStatus(http.StatusForbidden)
	client.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId": {pt.ID}, "publicRead": {"true"}, "allowedFieldsCsv": {"title"}, "apiVersion": {"1"},
	}).AssertRedirect("/auth/login")
	client.Get("/api/v2/properties").AssertStatus(http.StatusForbidden)

	// A public flag without declared fields does not grant access.
	auth.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId": {pt.ID}, "publicRead": {"true"}, "apiVersion": {"1"},
	}).AssertRedirect("/dashboard/integrations")
	client.Get("/api/v2/properties").AssertStatus(http.StatusForbidden)

	// Only the declared title is public; owner_note is not explicitly private.
	auth.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId":           {pt.ID},
		"publicRead":       {"true"},
		"allowedFieldsCsv": {"title"},
		"apiVersion":       {"1"},
	}).AssertRedirect("/dashboard/integrations")

	client.Get("/api/v2/properties").AssertOK().
		AssertSee(`"Garden House"`).
		AssertDontSee("Secret alarm code").
		AssertDontSee("owner_note")
	client.Get("/api/v2/properties/" + docID).AssertOK().
		AssertSee(`"Garden House"`).
		AssertDontSee("Secret alarm code").
		AssertDontSee("owner_note")
	client.Get("/api/v2/properties?status=draft").AssertStatus(http.StatusForbidden)
	client.PostJSON("/api/v2/properties", map[string]map[string]string{"data": {"title": "Unapproved"}}).
		AssertStatus(http.StatusForbidden)

	// B51: Filtering or sorting by a private field fails without leaking data.
	client.Get("/api/v2/properties?filters[owner_note][$contains]=Secret").AssertStatus(http.StatusBadRequest)
	client.Get("/api/v2/properties?sort[0]=owner_note:asc").AssertStatus(http.StatusBadRequest)

	// T08: Admin and transfer tokens are rejected on Content Delivery routes.
	_, adminRaw, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Admin Automation", Audience: models.TokenAudienceAdmin, Scopes: []string{"admin:read"}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create admin token: %v", err)
	}
	client.WithHeader("Authorization", "Bearer "+adminRaw).Get("/api/v2/properties").AssertStatus(http.StatusForbidden)

	_, transferRaw, _ := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Transfer Pull", Audience: models.TokenAudienceTransfer, Scopes: []string{"transfer:pull"}, Creator: admin.ID,
	})
	client.WithHeader("Authorization", "Bearer "+transferRaw).Get("/api/v2/properties").AssertStatus(http.StatusForbidden)

	// T07 & T08: Expiration and regeneration.
	exp := time.Now().UTC().Add(1 * time.Hour).Format(time.RFC3339)
	tok, rawTok, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Content Reader", Audience: models.TokenAudienceContent,
		Grants: map[string][]string{"properties": {"read"}}, ExpiresAt: exp, Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create content token: %v", err)
	}
	client.WithHeader("Authorization", "Bearer "+rawTok).Get("/api/v2/properties").AssertOK()

	// Regenerate -> old value fails, new value succeeds.
	_, rotatedRaw, err := integrations.RegenerateToken(client.Context(), tok.ID)
	if err != nil {
		t.Fatalf("regenerate token: %v", err)
	}
	client.WithHeader("Authorization", "Bearer "+rawTok).Get("/api/v2/properties").AssertStatus(http.StatusUnauthorized)
	client.WithHeader("Authorization", "Bearer "+rotatedRaw).Get("/api/v2/properties").AssertOK()

	// Advance past expiry -> server rejects with 401.
	client.Travel(2 * time.Hour)
	client.WithHeader("Authorization", "Bearer "+rotatedRaw).Get("/api/v2/properties").AssertStatus(http.StatusUnauthorized)
}

func TestDeliveryRESTContractSingletonsFiltersSortPaginationAndAliases(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "summary", Label: "Summary", Kind: "text"},
		{Key: "rank", Label: "Rank", Kind: "integer"},
	})
	createAndActivateType(t, auth, "Homepage", "Homepage", "homepage", "singleton", "", "", []models.Field{
		{Key: "headline", Label: "Headline", Kind: "text", Required: true},
	})

	// Configure key alias on articles (B52).
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID:     articlePT.ID,
		APIVersion: 2,
		KeyAliases: map[string]string{"old_title": "title"},
	}); err != nil {
		t.Fatalf("save article policy: %v", err)
	}

	// Token with write + publish rights vs draft-only write token.
	_, fullRaw, _ := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Full API", Audience: models.TokenAudienceContent,
		Grants: map[string][]string{
			"articles": {"read", "read_draft", "create", "update", "delete", "publish"},
			"homepage": {"read", "read_draft", "create", "update", "delete", "publish"},
		},
		Creator: admin.ID,
	})
	_, draftOnlyRaw, _ := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Draft Writer", Audience: models.TokenAudienceContent,
		Grants:  map[string][]string{"articles": {"read", "read_draft", "create", "update"}},
		Creator: admin.ID,
	})
	fullBearer := client.WithHeader("Authorization", "Bearer "+fullRaw)
	draftBearer := client.WithHeader("Authorization", "Bearer "+draftOnlyRaw)

	// A09: Missing data object returns 400 error contract.
	fullBearer.PostJSON("/api/v2/articles", map[string]any{"title": "Missing Wrapper"}).
		AssertStatus(http.StatusBadRequest).
		AssertSee(`"name":"ValidationError"`).
		AssertSee(`"status":400`)

	// A08: Draft-only token can stage draft, cannot publish immediately.
	draftBearer.PostJSON("/api/v2/articles", map[string]any{"data": map[string]any{"title": "Blocked Publish"}}).
		AssertStatus(http.StatusForbidden)
	draftResp := draftBearer.PostJSON("/api/v2/articles?status=draft", map[string]any{"data": map[string]any{"title": "Staged Draft"}})
	draftResp.AssertStatus(http.StatusCreated).AssertSee(`"Staged Draft"`)
	// Anonymous/published read does not expose the staged draft.
	fullBearer.Get("/api/v2/articles").AssertOK().AssertDontSee("Staged Draft")

	// B52: Conflicting alias and canonical key rejected.
	fullBearer.PostJSON("/api/v2/articles", map[string]any{
		"data": map[string]any{"title": "New", "old_title": "Old"},
	}).AssertStatus(http.StatusBadRequest).AssertSee("Conflicting input")

	// A03: Create and publish, then PUT {"data":{"summary":null}} clears summary while preserving title.
	createResp := fullBearer.PostJSON("/api/v2/articles", map[string]any{
		"data": map[string]any{"title": "First", "summary": "Intro", "rank": 20},
	})
	createResp.AssertStatus(http.StatusCreated).AssertSee(`"title":"First"`).AssertDontSee(`"attributes"`)
	var created struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(createResp.Body), &created)
	docID, _ := created.Data["documentId"].(string)
	if docID == "" {
		t.Fatalf("expected documentId in %s", createResp.Body)
	}

	fullBearer.PutJSON("/api/v2/articles/"+docID, map[string]any{
		"data": map[string]any{"summary": nil},
	}).AssertOK().AssertSee(`"title":"First"`).AssertSee(`"summary":null`)

	// Seed two more published articles for filters, sorting, and pagination (A04, A06, A07).
	fullBearer.PostJSON("/api/v2/articles", map[string]any{
		"data": map[string]any{"title": "Alpha News", "summary": "Launch", "rank": 5},
	}).AssertStatus(http.StatusCreated)
	fullBearer.PostJSON("/api/v2/articles", map[string]any{
		"data": map[string]any{"title": "Beta Guide", "summary": "Docs", "rank": 100},
	}).AssertStatus(http.StatusCreated)

	// Numeric sort (5 < 20 < 100, NOT lexicographic "100" < "20" < "5").
	sorted := fullBearer.Get("/api/v2/articles?sort[0]=rank:asc&pagination[page]=1&pagination[pageSize]=2")
	sorted.AssertOK().AssertSee(`"page":1`).AssertSee(`"pageSize":2`).AssertSee(`"pageCount":2`).AssertSee(`"total":3`)
	var page1 struct {
		Data []map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(sorted.Body), &page1)
	if len(page1.Data) != 2 || page1.Data[0]["title"] != "Alpha News" || page1.Data[1]["title"] != "First" {
		t.Fatalf("expected numeric sort [Alpha News, First], got %+v", page1.Data)
	}

	// Filter with $containsi, $between, $null.
	fullBearer.Get("/api/v2/articles?filters[title][$containsi]=alpha").AssertOK().
		AssertSee("Alpha News").AssertDontSee("Beta Guide")
	fullBearer.Get("/api/v2/articles?filters[rank][$between][0]=10&filters[rank][$between][1]=30").AssertOK().
		AssertSee("First").AssertDontSee("Alpha News").AssertDontSee("Beta Guide")
	fullBearer.Get("/api/v2/articles?filters[summary][$null]=true").AssertOK().
		AssertSee("First").AssertDontSee("Alpha News")

	// A07: Mixing page/pageSize with start/limit returns 400.
	fullBearer.Get("/api/v2/articles?pagination[page]=1&pagination[start]=0").AssertStatus(http.StatusBadRequest)

	// A02: Singleton PUT creates, second PUT updates same documentId, DELETE returns 204.
	hp1 := fullBearer.PutJSON("/api/v2/homepage", map[string]any{"data": map[string]any{"headline": "Welcome"}})
	hp1.AssertOK().AssertSee(`"Welcome"`)
	var h1, h2 struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(hp1.Body), &h1)
	hp2 := fullBearer.PutJSON("/api/v2/homepage", map[string]any{"data": map[string]any{"headline": "Updated Home"}})
	hp2.AssertOK().AssertSee(`"Updated Home"`)
	_ = json.Unmarshal([]byte(hp2.Body), &h2)
	if h1.Data["documentId"] != h2.Data["documentId"] {
		t.Fatalf("expected singleton PUT to reuse documentId, got %v vs %v", h1.Data["documentId"], h2.Data["documentId"])
	}
	delResp := fullBearer.Delete("/api/v2/homepage")
	delResp.AssertStatus(http.StatusNoContent)
	if delResp.Body != "" {
		t.Fatalf("expected empty 204 body, got %q", delResp.Body)
	}
	fullBearer.Get("/api/v2/homepage").AssertStatus(http.StatusNotFound)
}

func TestDeliveryGraphQLParityWithRESTBoundsAndDeterministicOpenAPI(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	// GraphQL is disabled by default (A11).
	client.PostJSON("/api/graphql", map[string]any{"query": "{ __schema { types { name } } }"}).
		AssertStatus(http.StatusNotFound)

	agentPT := createAndActivateType(t, auth, "Agent", "Agents", "agents", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
		{Key: "internal_phone", Label: "Internal phone", Kind: "text"},
	})
	propPT := createAndActivateType(t, auth, "Property", "Properties", "properties", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "price", Label: "Price", Kind: "money", Required: true, Constraints: &models.Constraints{Currencies: []string{"EUR"}}},
		{Key: "agent", Label: "Agent", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "agents", Cardinality: "one"}},
		{Key: "owner_note", Label: "Owner note", Kind: "text"},
	})

	// Configure policies (hide private fields, enable public read on properties and agents).
	_, _ = delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID: agentPT.ID, PublicRead: true, AllowedFields: []string{"name"}, PrivateFields: []string{"internal_phone"}, GraphQLEnabled: true,
	})
	_, _ = delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID: propPT.ID, PublicRead: true, AllowedFields: []string{"title", "price", "agent"}, PrivateFields: []string{"owner_note"}, GraphQLEnabled: true,
	})
	_, _ = delivery.SaveSettings(client.Context(), delivery.SettingsInput{
		GraphQLEnabled: true, OpenAPIPublic: false, MaxPageSize: 10, MaxDepth: 4, MaxQueryCost: 50,
	})

	_, writeRaw, _ := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Seeder", Audience: models.TokenAudienceContent,
		Grants: map[string][]string{
			"agents":     {"read", "create", "publish"},
			"properties": {"read", "create", "update", "publish"},
		},
		Creator: admin.ID,
	})
	// Restricted token can read properties, NOT agents (nested relation policy test).
	_, propOnlyRaw, _ := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Properties Only", Audience: models.TokenAudienceContent,
		Grants:  map[string][]string{"properties": {"read"}},
		Creator: admin.ID,
	})
	seeder := client.WithHeader("Authorization", "Bearer "+writeRaw)
	propOnly := client.WithHeader("Authorization", "Bearer "+propOnlyRaw)

	// Seed agent and two multilingual properties with exact money values.
	agentResp := seeder.PostJSON("/api/v2/agents", map[string]any{
		"data": map[string]any{"name": "Claire Laurent"},
	})
	agentResp.AssertStatus(http.StatusCreated)
	var agentOut struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(agentResp.Body), &agentOut)
	agentID := agentOut.Data["documentId"].(string)

	p1Resp := seeder.PostJSON("/api/v2/properties?locale=en", map[string]any{
		"data": map[string]any{
			"title": "Chateau",
			"price": map[string]any{"amount": "1200000.00", "currency": "EUR"},
			"agent": agentID,
		},
	})
	p1Resp.AssertStatus(http.StatusCreated)
	var p1Out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(p1Resp.Body), &p1Out)
	p1ID := p1Out.Data["documentId"].(string)
	seeder.PutJSON("/api/v2/properties/"+p1ID+"?locale=fr", map[string]any{
		"data": map[string]any{"title": "Château de Loire"},
	}).AssertOK()

	p2Resp := seeder.PostJSON("/api/v2/properties?locale=en", map[string]any{
		"data": map[string]any{
			"title": "Garden House",
			"price": map[string]any{"amount": "450000.00", "currency": "EUR"},
			"agent": agentID,
		},
	})
	p2Resp.AssertStatus(http.StatusCreated)
	var p2Out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(p2Resp.Body), &p2Out)
	p2ID := p2Out.Data["documentId"].(string)
	seeder.PutJSON("/api/v2/properties/"+p2ID+"?locale=fr", map[string]any{
		"data": map[string]any{"title": "Maison de Jardin"},
	}).AssertOK()

	// B50: Compare French property results across REST and GraphQL.
	restFR := client.Get("/api/v2/properties?locale=fr&sort[0]=price:asc&populate[agent][fields][0]=name")
	restFR.AssertOK().AssertDontSee("internal_phone").AssertDontSee("owner_note")
	var restBody struct {
		Data []map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(restFR.Body), &restBody)

	gqlFR := client.PostJSON("/api/graphql", map[string]any{
		"query": `query { properties(locale: "fr", sort: ["price:asc"]) { nodes { documentId title price agent { documentId name } } pageInfo { total page pageSize } } }`,
	})
	gqlFR.AssertOK().AssertDontSee("internal_phone").AssertDontSee("owner_note")
	var gqlBody struct {
		Data struct {
			Properties struct {
				Nodes    []map[string]any `json:"nodes"`
				PageInfo map[string]any   `json:"pageInfo"`
			} `json:"properties"`
		} `json:"data"`
		Errors []delivery.GraphQLError `json:"errors"`
	}
	_ = json.Unmarshal([]byte(gqlFR.Body), &gqlBody)
	if len(gqlBody.Errors) > 0 {
		t.Fatalf("unexpected GraphQL errors: %+v", gqlBody.Errors)
	}
	if len(restBody.Data) != 2 || len(gqlBody.Data.Properties.Nodes) != 2 {
		t.Fatalf("expected 2 French properties in both transports, rest=%d gql=%d", len(restBody.Data), len(gqlBody.Data.Properties.Nodes))
	}
	for i := range 2 {
		if restBody.Data[i]["documentId"] != gqlBody.Data.Properties.Nodes[i]["documentId"] {
			t.Fatalf("mismatch at index %d: rest=%v gql=%v", i, restBody.Data[i]["documentId"], gqlBody.Data.Properties.Nodes[i]["documentId"])
		}
		restPrice, _ := json.Marshal(restBody.Data[i]["price"])
		gqlPrice, _ := json.Marshal(gqlBody.Data.Properties.Nodes[i]["price"])
		if !bytes.Equal(restPrice, gqlPrice) {
			t.Fatalf("exact money mismatch at index %d: rest=%s gql=%s", i, restPrice, gqlPrice)
		}
	}
	if restBody.Data[0]["title"] != "Maison de Jardin" {
		t.Fatalf("expected 450000.00 EUR property first, got %+v", restBody.Data[0])
	}

	// Nested policy check: token lacking read access on agents cannot expand agent relation.
	propOnly.Get("/api/v2/properties?locale=fr&populate[agent][fields][0]=name").AssertOK().AssertDontSee("Claire Laurent")

	// B51 / A13: Excessive GraphQL nesting rejected by depth limit without partial disclosure.
	deep := client.PostJSON("/api/graphql", map[string]any{
		"query": `{ properties { nodes { agent { properties { nodes { title } } } } } }`,
	})
	deep.AssertOK().AssertSee("QUERY_DEPTH_LIMIT").AssertDontSee("Claire Laurent")

	// A17: OpenAPI requires auth when private, is deterministic, and excludes private/admin surfaces.
	client.Get("/api/openapi.json").AssertStatus(http.StatusUnauthorized)
	spec1 := seeder.Get("/api/openapi.json")
	spec2 := seeder.Get("/api/openapi.json")
	spec1.AssertOK().AssertSee(`"openapi":"3.1.0"`).AssertSee(`"/api/v2/properties"`).
		AssertDontSee("owner_note").AssertDontSee("/dashboard/")
	if spec1.Body != spec2.Body {
		t.Fatalf("expected deterministic OpenAPI output across consecutive requests")
	}
}

func TestDeliveryUploadAPI(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Delivery Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	readTok, readRaw, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Media Reader", Audience: models.TokenAudienceContent, Scopes: []string{"media:read"}, Creator: "admin",
	})
	if err != nil || readTok.ID == "" {
		t.Fatalf("create read token: %v", err)
	}
	writeTok, writeRaw, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Media Writer", Audience: models.TokenAudienceContent, Scopes: []string{"media:read", "media:write"}, Creator: "admin",
	})
	if err != nil || writeTok.ID == "" {
		t.Fatalf("create write token: %v", err)
	}

	readClient := client.WithHeader("Authorization", "Bearer "+readRaw)
	writeClient := client.WithHeader("Authorization", "Bearer "+writeRaw)

	pngBytes := tinyPNG(t, 4, 4, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	pngReplacement := tinyPNG(t, 8, 8, color.RGBA{R: 200, G: 60, B: 40, A: 255})

	// Anonymous upload rejected (401) and read-only token upload rejected (403) with zero orphaned rows.
	client.Upload("/api/upload", url.Values{"name": {"Anon"}}, webtest.File{Field: "files", Name: "anon.png", Content: pngBytes}).
		AssertStatus(http.StatusUnauthorized)
	readClient.Upload("/api/upload", url.Values{"name": {"ReadOnly"}}, webtest.File{Field: "files", Name: "ro.png", Content: pngBytes}).
		AssertStatus(http.StatusForbidden)
	client.AssertDatabaseCount("media_assets", 0)

	// Corrupt image and disallowed HTML/script payloads rejected (400) with zero orphaned rows.
	writeClient.Upload("/api/upload", url.Values{"name": {"BadPNG"}}, webtest.File{Field: "files", Name: "bad.png", Content: []byte("\x89PNG\r\n\x1a\nnot-a-valid-ihdr")}).
		AssertStatus(http.StatusBadRequest)
	writeClient.Upload("/api/upload", url.Values{"name": {"BadHTML"}}, webtest.File{Field: "files", Name: "evil.html", Content: []byte("<!doctype html><script>alert(1)</script>")}).
		AssertStatus(http.StatusBadRequest)
	client.AssertDatabaseCount("media_assets", 0)

	// Authorized upload returns 201 and metadata.
	created := writeClient.Upload("/api/upload", url.Values{"name": {"Cover Photo"}, "altText": {"Garden view"}}, webtest.File{
		Field: "files", Name: "cover.png", Content: pngBytes,
	}).AssertStatus(http.StatusCreated)
	var createRes struct {
		Data models.MediaAsset `json:"data"`
	}
	if err := json.Unmarshal([]byte(created.Body), &createRes); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if createRes.Data.ID == "" || createRes.Data.Width != 4 || createRes.Data.AltText != "Garden view" {
		t.Fatalf("unexpected upload response: %+v", createRes.Data)
	}

	// List and show permitted files with read-only token.
	readClient.Get("/api/upload/files").AssertOK().AssertSee(createRes.Data.ID).AssertSee("Cover Photo")
	readClient.Get("/api/upload/files/" + createRes.Data.ID).AssertOK().AssertSee(createRes.Data.SHA256)

	// Replace via POST /api/upload?id={id}.
	replaced := writeClient.Upload("/api/upload?id="+createRes.Data.ID, url.Values{}, webtest.File{
		Field: "files", Name: "cover-v2.png", Content: pngReplacement,
	}).AssertOK()
	var replaceRes struct {
		Data models.MediaAsset `json:"data"`
	}
	if err := json.Unmarshal([]byte(replaced.Body), &replaceRes); err != nil {
		t.Fatalf("decode replace response: %v", err)
	}
	if replaceRes.Data.Width != 8 || replaceRes.Data.SHA256 == createRes.Data.SHA256 {
		t.Fatalf("expected replaced dimensions and digest, got %+v", replaceRes.Data)
	}

	// Delete returns 204 and subsequent read returns 404.
	readClient.Delete("/api/upload/files/" + createRes.Data.ID).AssertStatus(http.StatusForbidden)
	writeClient.Delete("/api/upload/files/" + createRes.Data.ID).AssertStatus(http.StatusNoContent)
	readClient.Get("/api/upload/files/" + createRes.Data.ID).AssertStatus(http.StatusNotFound)
}
