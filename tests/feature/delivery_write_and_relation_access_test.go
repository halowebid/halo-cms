package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestDeliveryA01A05DeniedWritesEmptyPagesAndRelationAccess(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	author := createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
		{Key: "email", Label: "Email", Kind: "text"},
	})
	article := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "secret", Label: "Secret", Kind: "text"},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors"}},
	})
	for _, policy := range []delivery.PolicyInput{
		{TypeID: author.ID, PublicRead: true, AllowedFields: []string{"name"}, PrivateFields: []string{"email"}, APIVersion: 1},
		{TypeID: article.ID, PublicRead: true, AllowedFields: []string{"title", "author"}, PrivateFields: []string{"secret"}, APIVersion: 1},
	} {
		if _, err := delivery.SavePolicy(client.Context(), policy); err != nil {
			t.Fatal(err)
		}
	}
	_, raw, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{
		Name: "Writer", Audience: models.TokenAudienceContent,
		Scopes: []string{"content:read", "content:write", "content:publish"}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	writer := client.WithHeader("Authorization", "Bearer "+raw)
	createdAuthor := writer.PostJSON("/api/v2/authors", map[string]map[string]string{"data": {"name": "Alice"}}).AssertStatus(http.StatusCreated)
	var authorResponse struct {
		Data struct {
			DocumentID string `json:"documentId"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(createdAuthor.Body), &authorResponse); err != nil || authorResponse.Data.DocumentID == "" {
		t.Fatalf("author response %q: %v", createdAuthor.Body, err)
	}
	createdArticle := writer.PostJSON("/api/v2/articles", map[string]map[string]string{"data": {"title": "First", "author": authorResponse.Data.DocumentID}}).AssertStatus(http.StatusCreated)
	var articleResponse struct {
		Data struct {
			DocumentID string `json:"documentId"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(createdArticle.Body), &articleResponse); err != nil || articleResponse.Data.DocumentID == "" {
		t.Fatalf("article response %q: %v", createdArticle.Body, err)
	}
	path := "/api/v2/articles/" + articleResponse.Data.DocumentID
	client.PutJSON(path, map[string]map[string]string{"data": {"title": "Blocked"}}).AssertStatus(http.StatusForbidden)
	client.Delete(path).AssertStatus(http.StatusForbidden)
	writer.PutJSON(path, map[string]map[string]string{"data": {"title": "Changed", "secret": "hidden"}}).AssertStatus(http.StatusBadRequest)
	writer.PutJSON(path, map[string]map[string]string{"data": {"title": "Changed", "unknown": "value"}}).AssertStatus(http.StatusBadRequest)
	client.Get(path).AssertOK().AssertSee("First").AssertDontSee("Changed").AssertDontSee("Blocked")

	emptyQuery := url.Values{"filters[title][$eq]": {"No match"}, "pagination[page]": {"2"}, "pagination[pageSize]": {"10"}}
	empty := client.Get("/api/v2/articles?" + emptyQuery.Encode()).AssertOK()
	var page struct {
		Data []json.RawMessage `json:"data"`
		Meta struct {
			Pagination struct {
				Page      int `json:"page"`
				PageSize  int `json:"pageSize"`
				PageCount int `json:"pageCount"`
				Total     int `json:"total"`
			} `json:"pagination"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(empty.Body), &page); err != nil {
		t.Fatal(err)
	}
	if page.Data == nil || len(page.Data) != 0 || page.Meta.Pagination.Page != 2 || page.Meta.Pagination.PageSize != 10 || page.Meta.Pagination.PageCount != 0 || page.Meta.Pagination.Total != 0 {
		t.Fatalf("empty page: %s", empty.Body)
	}

	query := url.Values{"fields[0]": {"title"}, "populate[author][fields][0]": {"name"}}
	populated := client.Get(path + "?" + query.Encode()).AssertOK()
	var result struct {
		Data struct {
			Title  string                     `json:"title"`
			Author map[string]json.RawMessage `json:"author"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(populated.Body), &result); err != nil {
		t.Fatal(err)
	}
	if result.Data.Title != "First" || string(result.Data.Author["name"]) != `"Alice"` {
		t.Fatalf("populated response: %s", populated.Body)
	}
	if len(result.Data.Author) != 2 || string(result.Data.Author["documentId"]) != `"`+authorResponse.Data.DocumentID+`"` {
		t.Fatalf("unexpected author fields: %s", populated.Body)
	}
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: author.ID, PublicRead: false, AllowedFields: []string{"name"}, PrivateFields: []string{"email"}, APIVersion: 1}); err != nil {
		t.Fatal(err)
	}
	client.Get("/api/v2/authors/" + authorResponse.Data.DocumentID).AssertStatus(http.StatusForbidden)
	client.Get(path + "?" + query.Encode()).AssertOK().AssertSee("First").AssertDontSee(`"author"`).AssertDontSee("Alice").AssertDontSee("email")
}
