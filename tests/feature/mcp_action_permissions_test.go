package feature_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestMCPWriteTokenCannotPublishOrUnpublish(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	article := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	_, writerToken, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name: "Writer", Audience: models.TokenAudienceAdmin, Scopes: []string{"admin:write"}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, publisherToken, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name: "Publisher", Audience: models.TokenAudienceAdmin, Scopes: []string{"admin:write", "content:publish"}, Creator: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	writer := client.WithHeader("Authorization", "Bearer "+writerToken)
	publisher := client.WithHeader("Authorization", "Bearer "+publisherToken)

	type arguments struct {
		TypeKey    string            `json:"typeKey"`
		DocumentID string            `json:"documentId,omitempty"`
		Data       map[string]string `json:"data,omitempty"`
	}
	type params struct {
		Name      string    `json:"name"`
		Arguments arguments `json:"arguments"`
	}
	type request struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Method  string `json:"method"`
		Params  params `json:"params"`
	}
	type response struct {
		Result struct {
			DocumentID string `json:"documentId"`
			Tools      []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
		Error *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	list := writer.PostJSON("/api/mcp", request{JSONRPC: "2.0", ID: 1, Method: "tools/list"}).AssertOK()
	var listed response
	if err := json.Unmarshal([]byte(list.Body), &listed); err != nil || listed.Error != nil {
		t.Fatalf("decode tool list: %v: %s", err, list.Body)
	}
	var names []string
	for _, tool := range listed.Result.Tools {
		names = append(names, tool.Name)
	}
	if !slices.Contains(names, "content_create") || slices.Contains(names, "content_publish") || slices.Contains(names, "content_unpublish") {
		t.Fatalf("unexpected writer tools: %v", names)
	}
	call := func(name, documentID string) request {
		return request{JSONRPC: "2.0", ID: 2, Method: "tools/call", Params: params{
			Name: name, Arguments: arguments{TypeKey: "articles", DocumentID: documentID, Data: map[string]string{"title": "Draft"}},
		}}
	}
	created := writer.PostJSON("/api/mcp", call("content_create", "")).AssertOK()
	var result response
	if err := json.Unmarshal([]byte(created.Body), &result); err != nil || result.Error != nil || result.Result.DocumentID == "" {
		t.Fatalf("create draft: %v: %s", err, created.Body)
	}
	docID := result.Result.DocumentID
	assertState := func(published bool) {
		t.Helper()
		entry, err := entries.Get(ctx, models.FullAccess(admin.Email), article.ID, docID, "")
		if err != nil || (entry.PublishedID != "") != published {
			t.Fatalf("published=%v: entry=%+v err=%v", published, entry, err)
		}
	}
	denied := writer.PostJSON("/api/mcp", call("content_publish", docID)).AssertOK()
	result = response{}
	if err := json.Unmarshal([]byte(denied.Body), &result); err != nil || result.Error == nil || result.Error.Code != -32003 {
		t.Fatalf("writer publish must be forbidden: %v: %s", err, denied.Body)
	}
	assertState(false)
	publisher.PostJSON("/api/mcp", call("content_publish", docID)).AssertOK().AssertSee(`"published":true`)
	assertState(true)
	denied = writer.PostJSON("/api/mcp", call("content_unpublish", docID)).AssertOK()
	result = response{}
	if err := json.Unmarshal([]byte(denied.Body), &result); err != nil || result.Error == nil || result.Error.Code != -32003 {
		t.Fatalf("writer unpublish must be forbidden: %v: %s", err, denied.Body)
	}
	assertState(true)
	publisher.PostJSON("/api/mcp", call("content_unpublish", docID)).AssertOK().AssertSee(`"unpublished":true`)
	assertState(false)
}
