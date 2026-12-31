package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestDeliveryA04A05A06A07PaginationFiltersFieldsAndSortValidation(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	scope := models.FullAccess(admin.ID)

	authorPT := createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
		{Key: "internal_email", Label: "Internal Email", Kind: "text"},
	})
	authorFields := map[string]string{}
	for _, f := range authorPT.Fields {
		authorFields[f.Key] = f.ID
	}

	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "category", Label: "Category", Kind: "text"},
		{Key: "rank", Label: "Rank", Kind: "integer"},
		{Key: "secret_note", Label: "Secret Note", Kind: "text"},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors"}},
	})
	articleFields := map[string]string{}
	for _, f := range articlePT.Fields {
		articleFields[f.Key] = f.ID
	}

	// Publish two authors.
	createAuthor := func(op, name, email string) string {
		vals, _ := json.Marshal(map[string]any{authorFields["name"]: name, authorFields["internal_email"]: email})
		docID, err := entries.Write(client.Context(), scope, authorPT.ID, "", "create", entries.Input{
			SchemaRevision: authorPT.CandidateID, OperationID: op, ChangesJSON: string(vals), ClearJSON: "[]",
		})
		if err != nil {
			t.Fatalf("create author %s: %v", name, err)
		}
		entry, err := entries.Get(client.Context(), scope, authorPT.ID, docID, "")
		if err != nil {
			t.Fatalf("load author %s: %v", name, err)
		}
		if err := entries.Publish(client.Context(), scope, authorPT.ID, docID, entries.PublicationInput{
			Input: entries.Input{SchemaRevision: authorPT.CandidateID, ExpectedDraft: entry.DraftID},
		}); err != nil {
			t.Fatalf("publish author %s: %v", name, err)
		}
		return docID
	}
	aliceID := createAuthor("op-a1", "Alice", "alice@private.internal")
	bobID := createAuthor("op-a2", "Bob", "bob@private.internal")

	// Seed 12 published articles with mixed-case titles, null categories, numeric ranks, and relations.
	type seedArticle struct {
		title    string
		category *string
		rank     int
		authorID string
	}
	strPtr := func(s string) *string { return &s }
	seeds := []seedArticle{
		{"Alpha News", strPtr("news"), 1, aliceID},
		{"Beta Guide", strPtr("guide"), 2, bobID},
		{"Gamma News", strPtr("news"), 3, aliceID},
		{"Delta Report", nil, 4, bobID},
		{"Epsilon Guide", strPtr("guide"), 5, aliceID},
		{"Zeta Brief", strPtr("brief"), 6, bobID},
		{"Eta News", strPtr("news"), 7, aliceID},
		{"Theta Report", nil, 8, bobID},
		{"Iota Guide", strPtr("guide"), 9, aliceID},
		{"Kappa News", strPtr("news"), 10, bobID},
		{"Lambda Brief", strPtr("brief"), 11, aliceID},
		{"Mu News", strPtr("news"), 12, bobID},
	}
	for i, s := range seeds {
		m := map[string]any{
			articleFields["title"]:       s.title,
			articleFields["rank"]:        s.rank,
			articleFields["secret_note"]: fmt.Sprintf("top-secret-%d", i+1),
			articleFields["author"]:      s.authorID,
		}
		if s.category != nil {
			m[articleFields["category"]] = *s.category
		}
		vals, _ := json.Marshal(m)
		docID, err := entries.Write(client.Context(), scope, articlePT.ID, "", "create", entries.Input{
			SchemaRevision: articlePT.CandidateID, OperationID: fmt.Sprintf("op-art-%d", i+1), ChangesJSON: string(vals), ClearJSON: "[]",
		})
		if err != nil {
			t.Fatalf("create article %d: %v", i, err)
		}
		entry, err := entries.Get(client.Context(), scope, articlePT.ID, docID, "")
		if err != nil {
			t.Fatalf("load article %d: %v", i, err)
		}
		if err := entries.Publish(client.Context(), scope, articlePT.ID, docID, entries.PublicationInput{
			Input: entries.Input{SchemaRevision: articlePT.CandidateID, ExpectedDraft: entry.DraftID},
		}); err != nil {
			t.Fatalf("publish article %d: %v", i, err)
		}
	}

	// Enable public delivery policies exposing only non-private fields.
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID:        authorPT.ID,
		PublicRead:    true,
		AllowedFields: []string{"name"},
		PrivateFields: []string{"internal_email"},
		APIVersion:    1,
	}); err != nil {
		t.Fatalf("save author policy: %v", err)
	}
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID:        articlePT.ID,
		PublicRead:    true,
		AllowedFields: []string{"title", "category", "rank", "author"},
		PrivateFields: []string{"secret_note"},
		APIVersion:    1,
	}); err != nil {
		t.Fatalf("save article policy: %v", err)
	}
	if _, err := delivery.SaveSettings(client.Context(), delivery.SettingsInput{
		GraphQLEnabled: true,
		OpenAPIPublic:  false,
		MaxPageSize:    10,
		MaxDepth:       4,
		MaxQueryCost:   100,
	}); err != nil {
		t.Fatalf("save delivery settings: %v", err)
	}

	// A04: Page 2 at pageSize 10 out of 12 published articles returns 2 items and exact pagination envelope.
	page2Resp := client.Get("/api/v2/articles?sort[0]=rank:asc&pagination[page]=2&pagination[pageSize]=10").AssertOK()
	var listEnvelope struct {
		Data []map[string]any `json:"data"`
		Meta struct {
			Pagination struct {
				Page      int  `json:"page"`
				PageSize  int  `json:"pageSize"`
				PageCount int  `json:"pageCount"`
				Start     *int `json:"start"`
				Limit     int  `json:"limit"`
				Total     *int `json:"total"`
			} `json:"pagination"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(page2Resp.Body), &listEnvelope); err != nil {
		t.Fatalf("decode page 2: %v", err)
	}
	if len(listEnvelope.Data) != 2 {
		t.Fatalf("A04: expected 2 items on page 2, got %d", len(listEnvelope.Data))
	}
	pg := listEnvelope.Meta.Pagination
	if pg.Page != 2 || pg.PageSize != 10 || pg.PageCount != 2 || pg.Total == nil || *pg.Total != 12 {
		t.Fatalf("A04: unexpected pagination envelope: %+v", pg)
	}
	if listEnvelope.Data[0]["title"] != "Lambda Brief" || listEnvelope.Data[1]["title"] != "Mu News" {
		t.Fatalf("A04: unexpected page 2 order: %v, %v", listEnvelope.Data[0]["title"], listEnvelope.Data[1]["title"])
	}

	// A05: Field selection without populate omits private fields & relations; populate expands permitted author.name only.
	fieldsOnly := client.Get("/api/v2/articles?fields[0]=title&sort[0]=rank:asc&pagination[pageSize]=1").AssertOK()
	fieldsOnly.AssertSee("Alpha News").AssertDontSee("top-secret").AssertDontSee("alice@private.internal").AssertDontSee(`"author"`)

	populated := client.Get("/api/v2/articles?fields[0]=title&populate[author][fields][0]=name&sort[0]=rank:asc&pagination[pageSize]=1").AssertOK()
	populated.AssertSee("Alpha News").AssertSee(`"Alice"`).AssertDontSee("alice@private.internal").AssertDontSee("top-secret")

	// A06: $and/$or, $not, $eqi, $containsi, $in, $between, $null, and relation filter.
	// Match (category $eqi "NEWS" AND rank $between [1,7] AND title $containsi "gamma") -> only Gamma News (rank 3).
	q1 := "/api/v2/articles?filters[$and][0][category][$eqi]=NEWS&filters[$and][1][rank][$between][0]=1&filters[$and][1][rank][$between][1]=7&filters[$and][2][title][$containsi]=gamma"
	r1 := client.Get(q1).AssertOK()
	r1.AssertSee("Gamma News").AssertDontSee("Alpha News").AssertDontSee("Eta News")

	// $null=true matches Delta Report (4) and Theta Report (8).
	rNull := client.Get("/api/v2/articles?filters[category][$null]=true&sort[0]=rank:asc").AssertOK()
	rNull.AssertSee("Delta Report").AssertSee("Theta Report").AssertDontSee("Alpha News")

	// $or + $in + $not + relation filter (author.name == "Alice" AND category $in [brief, guide] AND $not rank=5).
	q2 := "/api/v2/articles?filters[$and][0][author][name][$eq]=Alice&filters[$and][1][category][$in][0]=brief&filters[$and][1][category][$in][1]=guide&filters[$and][2][$not][rank][$eq]=5&sort[0]=rank:asc"
	r2 := client.Get(q2).AssertOK()
	r2.AssertSee("Iota Guide").AssertSee("Lambda Brief").AssertDontSee("Epsilon Guide").AssertDontSee("Beta Guide")

	// A06 negative: unknown operator, malformed $between, and private field filter all return 400 without leaking values.
	client.Get("/api/v2/articles?filters[title][$regex]=.*").AssertStatus(http.StatusBadRequest)
	client.Get("/api/v2/articles?filters[rank][$between][0]=1").AssertStatus(http.StatusBadRequest)
	client.Get("/api/v2/articles?filters[secret_note][$contains]=top-secret").AssertStatus(http.StatusBadRequest).AssertDontSee("top-secret")

	// A07: Multi-field sort (category:asc, rank:desc), offset pagination with withCount=false, maxPageSize clamp, and rejecting mixed pagination styles.
	rSort := client.Get("/api/v2/articles?filters[category][$in][0]=brief&filters[category][$in][1]=guide&sort[0]=category:asc&sort[1]=rank:desc").AssertOK()
	var sortRes struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(rSort.Body), &sortRes); err != nil {
		t.Fatalf("decode sortRes: %v", err)
	}
	if len(sortRes.Data) != 5 || sortRes.Data[0]["title"] != "Lambda Brief" || sortRes.Data[1]["title"] != "Zeta Brief" || sortRes.Data[2]["title"] != "Iota Guide" {
		t.Fatalf("A07 multi-field sort order unexpected: %+v", sortRes.Data)
	}

	// Offset pagination with withCount=false omits total and clamps limit to MaxPageSize (10).
	rOff := client.Get("/api/v2/articles?pagination[start]=2&pagination[limit]=50&pagination[withCount]=false").AssertOK()
	var offRes struct {
		Data []map[string]any `json:"data"`
		Meta struct {
			Pagination map[string]any `json:"pagination"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(rOff.Body), &offRes); err != nil {
		t.Fatalf("decode offRes: %v", err)
	}
	if len(offRes.Data) != 10 {
		t.Fatalf("A07: expected limit clamped to MaxPageSize 10, got %d", len(offRes.Data))
	}
	if _, hasTotal := offRes.Meta.Pagination["total"]; hasTotal {
		t.Fatalf("A07: expected total omitted when withCount=false, got %+v", offRes.Meta.Pagination)
	}

	// Page pagination with withCount=false omits total & pageCount too.
	rPageNoCount := client.Get("/api/v2/articles?pagination[page]=1&pagination[pageSize]=5&pagination[withCount]=false").AssertOK()
	var pncRes struct {
		Meta struct {
			Pagination map[string]any `json:"pagination"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(rPageNoCount.Body), &pncRes); err != nil {
		t.Fatalf("decode pncRes: %v", err)
	}
	if _, hasTotal := pncRes.Meta.Pagination["total"]; hasTotal {
		t.Fatalf("A07: expected total omitted in page mode when withCount=false, got %+v", pncRes.Meta.Pagination)
	}

	// A07 negative: sending BOTH page/pageSize and start/limit together must fail with 400.
	client.Get("/api/v2/articles?pagination[page]=1&pagination[start]=0").AssertStatus(http.StatusBadRequest)
	client.Get("/api/v2/articles?pagination[pageSize]=5&pagination[limit]=5").AssertStatus(http.StatusBadRequest)
	// Invalid sort direction and unknown pagination key must fail with 400.
	client.Get("/api/v2/articles?sort[0]=title:sideways").AssertStatus(http.StatusBadRequest)
	client.Get("/api/v2/articles?pagination[cursor]=abc").AssertStatus(http.StatusBadRequest)
}

func TestDeliveryA17DeterministicOpenAPIAndVisibilityGuard(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	pt := createAndActivateType(t, auth, "Guide", "Guides", "guides", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "internal_budget", Label: "Internal Budget", Kind: "text"},
	})
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID:        pt.ID,
		PublicRead:    true,
		AllowedFields: []string{"title"},
		PrivateFields: []string{"internal_budget"},
		APIVersion:    1,
	}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	// Default OpenAPIPublic=false -> anonymous denied (401).
	client.Get("/api/openapi.json").AssertStatus(http.StatusUnauthorized)

	// Content token succeeds even when OpenAPIPublic=false.
	_, rawToken, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "OpenAPI Reader", Audience: models.TokenAudienceContent, Scopes: []string{"content:read"}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	authed := client.WithHeader("Authorization", "Bearer "+rawToken)
	specA := authed.Get("/api/openapi.json").AssertOK().Body
	specB := authed.Get("/api/openapi.json").AssertOK().Body
	if specA != specB {
		t.Fatalf("A17: expected deterministic identical OpenAPI output across repeated requests")
	}

	// Enable OpenAPIPublic=true -> anonymous succeeds, excludes private fields & admin routes.
	auth.Post("/dashboard/integrations/delivery-settings", url.Values{
		"graphqlEnabled": {"true"},
		"openapiPublic":  {"true"},
		"maxPageSize":    {"50"},
		"maxDepth":       {"4"},
		"maxQueryCost":   {"100"},
	}).AssertRedirect("/dashboard/integrations")

	publicSpec1 := client.Get("/api/openapi.json").AssertOK().Body
	publicSpec2 := client.Get("/api/openapi.json").AssertOK().Body
	if publicSpec1 != publicSpec2 {
		t.Fatalf("A17: expected deterministic public OpenAPI spec")
	}
	if !strings.Contains(publicSpec1, `"/api/v2/guides"`) || !strings.Contains(publicSpec1, `"title"`) {
		t.Fatalf("A17: expected public guides endpoint and title schema in OpenAPI spec")
	}
	if strings.Contains(publicSpec1, "internal_budget") || strings.Contains(publicSpec1, "/dashboard/") {
		t.Fatalf("A17: OpenAPI spec leaked private field or administrative route")
	}
}
