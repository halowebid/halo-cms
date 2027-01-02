package feature_test

import (
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
)

func TestFrenchListingRESTGraphQLParityB50(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess(admin.ID)
	region := createAndActivateType(t, auth, "Region", "Regions", "regions", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "label", Label: "Label", Kind: "text", Required: true, Localized: true},
		{Key: "secret", Label: "Secret", Kind: "text"},
	})
	property := createAndActivateType(t, auth, "Property", "Properties", "properties", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "price", Label: "Price", Kind: "money", Constraints: &models.Constraints{Currencies: []string{"EUR"}}},
		{Key: "category", Label: "Category", Kind: "text"},
		{Key: "owner", Label: "Owner", Kind: "text"},
		{Key: "region", Label: "Region", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "regions"}},
	})
	fieldIDs := func(pt models.PostType) map[string]string {
		ids := map[string]string{}
		for _, field := range pt.Fields {
			ids[field.Key] = field.ID
		}
		return ids
	}
	rf, pf := fieldIDs(region), fieldIDs(property)
	if _, err := delivery.SaveSettings(ctx, delivery.SettingsInput{GraphQLEnabled: true, MaxPageSize: 25, MaxDepth: 5, MaxQueryCost: 100}); err != nil {
		t.Fatal(err)
	}
	for _, policy := range []delivery.PolicyInput{
		{TypeID: region.ID, PublicRead: true, AllowedFields: []string{"label"}, PrivateFields: []string{"secret"}, GraphQLEnabled: true, APIVersion: 1},
		{TypeID: property.ID, PublicRead: true, AllowedFields: []string{"title", "price", "category", "region"}, PrivateFields: []string{"owner"}, GraphQLEnabled: true, APIVersion: 1},
	} {
		if _, err := delivery.SavePolicy(ctx, policy); err != nil {
			t.Fatal(err)
		}
	}
	write := func(pt models.PostType, doc, operation, locale string, values map[string]interface{}, publish bool) string {
		t.Helper()
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		kind := "update"
		if doc == "" {
			kind = "create"
		}
		id, err := entries.Write(ctx, scope, pt.ID, doc, kind, entries.Input{SchemaRevision: pt.CandidateID, OperationID: operation, Locale: locale, ChangesJSON: string(raw), ClearJSON: "[]"})
		if err != nil {
			t.Fatalf("write %s: %v", operation, err)
		}
		if publish {
			entry, err := entries.Get(ctx, scope, pt.ID, id, locale)
			if err != nil {
				t.Fatal(err)
			}
			if err := entries.Publish(ctx, scope, pt.ID, id, entries.PublicationInput{Input: entries.Input{SchemaRevision: pt.CandidateID, ExpectedDraft: entry.DraftID, Locale: locale}}); err != nil {
				t.Fatalf("publish %s: %v", operation, err)
			}
		}
		return id
	}
	regionID := write(region, "", "region-en", "en", map[string]interface{}{rf["label"]: "Coast", rf["secret"]: "hidden-region"}, true)
	write(region, regionID, "region-fr", "fr", map[string]interface{}{rf["label"]: "Côte"}, true)
	unpublishedRegionID := write(region, "", "draft-region-en", "en", map[string]interface{}{rf["label"]: "Draft region"}, true)
	write(region, unpublishedRegionID, "draft-region-fr", "fr", map[string]interface{}{rf["label"]: "Région privée"}, false)

	type listing struct {
		DocumentID string `json:"documentId"`
		Locale     string `json:"locale"`
		Title      string `json:"title"`
		Price      struct {
			Amount   string `json:"amount"`
			Currency string `json:"currency"`
		} `json:"price"`
		Region *struct {
			Label string `json:"label"`
		} `json:"region"`
	}
	var expected []listing
	for i := 0; i < 12; i++ {
		amount := fmt.Sprintf("%d.50", 100+i/2)
		if i == 0 {
			amount = "9.50"
		} else if i == 1 {
			amount = "10.50"
		}
		category := "sale"
		if i == 11 {
			category = "rental"
		}
		target := regionID
		if i == 2 {
			target = unpublishedRegionID
		}
		title := fmt.Sprintf("Maison %02d", i)
		id := write(property, "", fmt.Sprintf("property-%d-en", i), "en", map[string]interface{}{pf["title"]: "House", pf["price"]: map[string]string{"amount": amount, "currency": "EUR"}, pf["category"]: category, pf["owner"]: "hidden-owner", pf["region"]: target}, true)
		write(property, id, fmt.Sprintf("property-%d-fr", i), "fr", map[string]interface{}{pf["title"]: title}, true)
		if category == "sale" {
			var item listing
			item.DocumentID, item.Locale, item.Title = id, "fr", title
			item.Price.Amount, item.Price.Currency = amount, "EUR"
			if i != 2 {
				item.Region = &struct {
					Label string `json:"label"`
				}{Label: "Côte"}
			}
			expected = append(expected, item)
		}
	}
	draftID := write(property, "", "draft-property-en", "en", map[string]interface{}{pf["title"]: "Draft house", pf["price"]: map[string]string{"amount": "1.00", "currency": "EUR"}, pf["category"]: "sale", pf["region"]: regionID}, true)
	write(property, draftID, "draft-property-fr", "fr", map[string]interface{}{pf["title"]: "Maison privée"}, false)
	sort.Slice(expected, func(i, j int) bool {
		left, _ := new(big.Rat).SetString(expected[i].Price.Amount)
		right, _ := new(big.Rat).SetString(expected[j].Price.Amount)
		if comparison := left.Cmp(right); comparison != 0 {
			return comparison < 0
		}
		return expected[i].DocumentID < expected[j].DocumentID
	})
	expected = expected[:10]
	query := url.Values{"locale": {"fr"}, "filters[category][$eq]": {"sale"}, "sort[0]": {"price:asc"}, "pagination[pageSize]": {"10"}, "fields[0]": {"title"}, "fields[1]": {"price"}, "populate[region][fields][0]": {"label"}}
	rest := client.Get("/api/v2/properties?" + query.Encode()).AssertOK()
	var restBody struct {
		Data []listing `json:"data"`
	}
	if err := json.Unmarshal([]byte(rest.Body), &restBody); err != nil {
		t.Fatal(err)
	}
	graphql := client.PostJSON("/api/graphql", map[string]string{"query": `query { properties(locale: "fr", filters: {category: {$eq: "sale"}}, sort: ["price:asc"], pagination: {pageSize: 10}) { nodes { documentId locale title price { amount currency } region { label } } } }`}).AssertOK()
	var graphBody struct {
		Data struct {
			Properties struct {
				Nodes []listing `json:"nodes"`
			} `json:"properties"`
		} `json:"data"`
		Errors []delivery.GraphQLError `json:"errors"`
	}
	if err := json.Unmarshal([]byte(graphql.Body), &graphBody); err != nil {
		t.Fatal(err)
	}
	if len(graphBody.Errors) != 0 {
		t.Fatalf("GraphQL errors: %+v", graphBody.Errors)
	}
	if !reflect.DeepEqual(restBody.Data, expected) {
		t.Fatalf("REST mismatch: got %+v, want %+v", restBody.Data, expected)
	}
	if !reflect.DeepEqual(graphBody.Data.Properties.Nodes, expected) {
		t.Fatalf("GraphQL mismatch: got %+v, want %+v", graphBody.Data.Properties.Nodes, expected)
	}
	rest.AssertDontSee("hidden-owner").AssertDontSee("hidden-region").AssertDontSee("Région privée")
	graphql.AssertDontSee("hidden-owner").AssertDontSee("hidden-region").AssertDontSee("Région privée")
	client.Get("/api/v2/properties?filters[owner][$eq]=hidden-owner").AssertStatus(http.StatusBadRequest).AssertDontSee("hidden-owner")
	client.PostJSON("/api/graphql", map[string]string{"query": `query { properties(locale: "fr", filters: {owner: {$eq: "hidden-owner"}}) { nodes { documentId } } }`}).AssertOK().AssertSee("VALIDATION_ERROR").AssertDontSee("hidden-owner")
}
