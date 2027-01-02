package feature_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestDeliveryA06A10QueryAndDeleteRegressions(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "category", Label: "Category", Kind: "text"},
		{Key: "rank", Label: "Rank", Kind: "integer"},
		{Key: "secret", Label: "Secret", Kind: "text"},
	})
	if _, err := delivery.SavePolicy(ctx, delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"title", "category", "rank"}, PrivateFields: []string{"secret"}, APIVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := delivery.SaveSettings(ctx, delivery.SettingsInput{MaxPageSize: 2, MaxDepth: 4, MaxQueryCost: 100}); err != nil {
		t.Fatal(err)
	}
	_, raw, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{Name: "Writer", Audience: models.TokenAudienceContent, Scopes: []string{"content:read", "content:draft", "content:write", "content:publish"}, Creator: admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	writer := client.WithHeader("Authorization", "Bearer "+raw)
	type article struct {
		Title    string `json:"title"`
		Category string `json:"category,omitempty"`
		Rank     int    `json:"rank"`
	}
	type envelope struct {
		Data struct {
			DocumentID string `json:"documentId"`
		} `json:"data"`
	}
	ids := make([]string, 0, 4)
	for _, item := range []article{{"Alpha", "news", 1}, {"BETA", "news", 2}, {"Gamma", "guide", 3}, {"Delta", "", 4}} {
		response := writer.PostJSON("/api/v2/articles", struct {
			Data article `json:"data"`
		}{item}).AssertStatus(http.StatusCreated)
		var result envelope
		if err := json.Unmarshal([]byte(response.Body), &result); err != nil || result.Data.DocumentID == "" {
			t.Fatalf("create %s: body=%s error=%v", item.Title, response.Body, err)
		}
		ids = append(ids, result.Data.DocumentID)
	}
	checkIDs := func(query string, want []string) {
		t.Helper()
		response := client.Get("/api/v2/articles?" + query).AssertOK()
		var result struct {
			Data []struct {
				DocumentID string `json:"documentId"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(response.Body), &result); err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(result.Data))
		for _, item := range result.Data {
			got = append(got, item.DocumentID)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("query %s: IDs got %v, want %v; body=%s", query, got, want, response.Body)
		}
	}
	checkIDs("filters[$or][0][category][$eqi]=NEWS&filters[$or][1][$and][0][rank][$between][0]=3&filters[$or][1][$and][0][rank][$between][1]=4&filters[$or][1][$and][1][$not][title][$containsi]=delta&sort[0]=rank:desc&pagination[limit]=2", []string{ids[2], ids[1]})
	checkIDs("filters[category][$null]=true", []string{ids[3]})
	checkIDs("filters[category][$in][0]=news&filters[category][$in][1]=guide&sort[0]=category:asc&sort[1]=rank:desc&pagination[limit]=50", []string{ids[2], ids[1]})
	bad := client.Get("/api/v2/articles?pagination[page]=1&pagination[start]=0").AssertStatus(http.StatusBadRequest)
	var failure struct {
		Error struct {
			Status  int    `json:"status"`
			Name    string `json:"name"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(bad.Body), &failure); err != nil || failure.Error.Status != 400 || failure.Error.Name != "ValidationError" || failure.Error.Message == "" {
		t.Errorf("mixed pagination error: body=%s error=%v", bad.Body, err)
	}
	client.Get("/api/v2/articles?filters[secret][$eq]=private-value").AssertStatus(http.StatusBadRequest).AssertDontSee("private-value")
	client.WithHeader("Authorization", "Bearer invalid-secret-token").Get("/api/v2/articles").AssertStatus(http.StatusUnauthorized).AssertDontSee("invalid-secret-token")

	writer.PutJSON("/api/v2/articles/"+ids[0]+"?locale=fr", struct {
		Data struct {
			Title string `json:"title"`
		} `json:"data"`
	}{Data: struct {
		Title string `json:"title"`
	}{Title: "Bonjour"}}).AssertOK()
	writer.PutJSON("/api/v2/articles/"+ids[0]+"?locale=fr&status=draft", struct {
		Data struct {
			Title string `json:"title"`
		} `json:"data"`
	}{Data: struct {
		Title string `json:"title"`
	}{Title: "Brouillon"}}).AssertOK()
	client.Delete("/api/v2/articles/" + ids[0] + "?locale=fr").AssertStatus(http.StatusForbidden)
	client.Get("/api/v2/articles/" + ids[0] + "?locale=fr").AssertOK().AssertSee("Bonjour")
	deleted := writer.Delete("/api/v2/articles/" + ids[0] + "?locale=fr").AssertStatus(http.StatusNoContent)
	if deleted.Body != "" {
		t.Errorf("delete body = %q, want empty", deleted.Body)
	}
	for _, locale := range []string{"en", "fr"} {
		client.Get("/api/v2/articles/" + ids[0] + "?locale=" + locale).AssertStatus(http.StatusNotFound)
		writer.Get("/api/v2/articles/" + ids[0] + "?locale=" + locale + "&status=draft").AssertStatus(http.StatusNotFound)
	}
	stored, err := entries.Get(ctx, models.FullAccess(admin.ID), pt.ID, ids[0], "")
	if err != nil || stored.Status != "in_trash" {
		t.Errorf("stored delete state: status=%q error=%v", stored.Status, err)
	}
	missing := writer.Delete("/api/v2/articles/" + ids[0]).AssertStatus(http.StatusNotFound)
	if strings.Contains(strings.ToLower(missing.Body), "select ") || strings.Contains(strings.ToLower(missing.Body), "stack trace") {
		t.Errorf("delete error exposes internals: %s", missing.Body)
	}
}
