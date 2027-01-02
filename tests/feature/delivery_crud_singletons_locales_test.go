package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestDeliveryA01A02A03A08A09A10CollectionSingletonLocaleAndErrorContract(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()

	authorPT := createAndActivateType(t, auth, "Writer", "Writers", "writers", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "summary", Label: "Summary", Kind: "text", Localized: true},
		{Key: "internal_flag", Label: "Internal Flag", Kind: "text"},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "writers"}},
	})
	homePT := createAndActivateType(t, auth, "Home", "Home", "homepage", "singleton", "", "", []models.Field{
		{Key: "headline", Label: "Headline", Kind: "text", Required: true},
		{Key: "tagline", Label: "Tagline", Kind: "text"},
	})

	for _, pol := range []delivery.PolicyInput{
		{TypeID: authorPT.ID, PublicRead: true, AllowedFields: []string{"name"}, APIVersion: 1},
		{TypeID: articlePT.ID, PublicRead: true, AllowedFields: []string{"title", "summary", "author"}, PrivateFields: []string{"internal_flag"}, APIVersion: 1},
		{TypeID: homePT.ID, PublicRead: true, AllowedFields: []string{"headline", "tagline"}, APIVersion: 1},
	} {
		if _, err := delivery.SavePolicy(ctx, pol); err != nil {
			t.Fatalf("save policy %s: %v", pol.TypeID, err)
		}
	}

	// Create full write/publish/delete content token + read-only content token.
	_, rwRaw, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name: "RW Token", Audience: models.TokenAudienceContent,
		Scopes:  []string{"content:read", "content:draft", "content:write", "content:publish"},
		Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create rw token: %v", err)
	}
	_, roRaw, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name: "RO Token", Audience: models.TokenAudienceContent,
		Scopes:  []string{"content:read"},
		Creator: admin.ID,
	})
	if err != nil {
		t.Fatalf("create ro token: %v", err)
	}
	rwClient := client.WithHeader("Authorization", "Bearer "+rwRaw)
	roClient := client.WithHeader("Authorization", "Bearer "+roRaw)

	// A01 & A09: Unauthenticated / read-only token cannot mutate; missing "data" wrapper returns 400 error contract.
	client.PostJSON("/api/v2/articles", map[string]any{"data": map[string]any{"title": "Blocked"}}).AssertStatus(http.StatusForbidden)
	roClient.PostJSON("/api/v2/articles", map[string]any{"data": map[string]any{"title": "Blocked"}}).AssertStatus(http.StatusForbidden)

	badEnv := rwClient.PostJSON("/api/v2/articles", map[string]any{"title": "Missing Wrapper"}).AssertStatus(http.StatusBadRequest)
	var errShape struct {
		Error struct {
			Status  int            `json:"status"`
			Name    string         `json:"name"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(badEnv.Body), &errShape); err != nil {
		t.Fatalf("A09 decode error envelope: %v", err)
	}
	if errShape.Error.Status != 400 || errShape.Error.Name != "ValidationError" || errShape.Error.Message == "" || errShape.Error.Details == nil {
		t.Fatalf("A09 unexpected error envelope: %+v", errShape.Error)
	}
	// Invalid status / publicationFilter rejected with 400 (no SQL or stack trace).
	rwClient.PostJSON("/api/v2/articles?status=bogus", map[string]any{"data": map[string]any{"title": "Bad"}}).AssertStatus(http.StatusBadRequest)
	client.Get("/api/v2/articles?publicationFilter=bogus").AssertStatus(http.StatusBadRequest)

	// A03: POST {"data":{"title":"First","summary":"Brief"}} returns 201 with flat data.documentId & data.title (no attributes wrapper).
	created := rwClient.PostJSON("/api/v2/articles", map[string]any{
		"data": map[string]any{"title": "First", "summary": "Brief"},
	}).AssertStatus(http.StatusCreated)
	var single struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(created.Body), &single); err != nil {
		t.Fatalf("A03 decode create: %v", err)
	}
	docID, _ := single.Data["documentId"].(string)
	if docID == "" || single.Data["title"] != "First" || single.Data["summary"] != "Brief" {
		t.Fatalf("A03 unexpected response shape: %+v", single.Data)
	}
	if _, hasAttrs := single.Data["attributes"]; hasAttrs {
		t.Fatalf("A03 must not wrap fields in attributes: %+v", single.Data)
	}

	// A03: PUT {"data":{"summary":null}} clears nullable summary while preserving omitted title.
	updated := rwClient.PutJSON("/api/v2/articles/"+docID, map[string]any{
		"data": map[string]any{"summary": nil},
	}).AssertOK()
	if err := json.Unmarshal([]byte(updated.Body), &single); err != nil {
		t.Fatalf("A03 decode update: %v", err)
	}
	if single.Data["title"] != "First" || single.Data["summary"] != nil {
		t.Fatalf("A03 expected summary cleared and title preserved, got %+v", single.Data)
	}

	// A03: Unknown and private fields rejected cleanly without mutating stored data.
	rwClient.PutJSON("/api/v2/articles/"+docID, map[string]any{
		"data": map[string]any{"internal_flag": "injected"},
	}).AssertStatus(http.StatusBadRequest)
	rwClient.PutJSON("/api/v2/articles/"+docID, map[string]any{
		"data": map[string]any{"nonexistent_field": "x"},
	}).AssertStatus(http.StatusBadRequest)

	// A08: Draft write in French stays hidden from anonymous readers; published English stays readable.
	rwClient.PutJSON("/api/v2/articles/"+docID+"?locale=fr&status=draft", map[string]any{
		"data": map[string]any{"title": "Brouillon FR"},
	}).AssertOK()
	// Anonymous reader sees published English, gets 404 on unpublished French, and 403 on status=draft.
	client.Get("/api/v2/articles/" + docID + "?locale=en").AssertOK().AssertSee("First")
	client.Get("/api/v2/articles/" + docID + "?locale=fr").AssertStatus(http.StatusNotFound)
	client.Get("/api/v2/articles/" + docID + "?locale=fr&status=draft").AssertStatus(http.StatusForbidden).AssertDontSee("Brouillon FR")
	// Authorized draft reader sees French draft and publicationFilter=draft_only.
	rwClient.Get("/api/v2/articles/" + docID + "?locale=fr&status=draft").AssertOK().AssertSee("Brouillon FR")
	rwClient.Get("/api/v2/articles?locale=fr&status=draft&publicationFilter=draft_only").AssertOK().AssertSee("Brouillon FR")

	// A08: Draft-only author cannot leak via anonymous relation population!
	draftAuthorResp := rwClient.PostJSON("/api/v2/writers?status=draft", map[string]any{
		"data": map[string]any{"name": "Hidden Draft Author"},
	}).AssertStatus(http.StatusCreated)
	var authorSingle struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(draftAuthorResp.Body), &authorSingle)
	draftAuthorID, _ := authorSingle.Data["documentId"].(string)
	rwClient.PutJSON("/api/v2/articles/"+docID+"?locale=en", map[string]any{
		"data": map[string]any{"author": draftAuthorID},
	}).AssertOK()
	client.Get("/api/v2/articles/" + docID + "?locale=en&populate[author][fields][0]=name").
		AssertOK().AssertDontSee("Hidden Draft Author")

	// A10: DELETE returns 204 with empty body; subsequent GET returns 404; forbidden delete returns 403.
	roClient.Delete("/api/v2/articles/" + docID).AssertStatus(http.StatusForbidden)
	delResp := rwClient.Delete("/api/v2/articles/" + docID).AssertStatus(http.StatusNoContent)
	if strings.TrimSpace(delResp.Body) != "" {
		t.Fatalf("A10: expected empty body on 204 delete, got %q", delResp.Body)
	}
	client.Get("/api/v2/articles/" + docID).AssertStatus(http.StatusNotFound)
	rwClient.Delete("/api/v2/articles/" + docID).AssertStatus(http.StatusNotFound)

	// A02: Singleton PUT without ID creates, second PUT updates same documentId, DELETE returns 204, subsequent PUT recreates/restores cleanly.
	h1 := rwClient.PutJSON("/api/v2/homepage", map[string]any{
		"data": map[string]any{"headline": "Welcome v1", "tagline": "Initial"},
	}).AssertOK()
	var home1, home2 struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(h1.Body), &home1)
	h2 := rwClient.PutJSON("/api/v2/homepage", map[string]any{
		"data": map[string]any{"headline": "Welcome v2"},
	}).AssertOK()
	_ = json.Unmarshal([]byte(h2.Body), &home2)
	if home1.Data["documentId"] == "" || home1.Data["documentId"] != home2.Data["documentId"] {
		t.Fatalf("A02: expected second singleton PUT to update same documentId, got %v vs %v", home1.Data["documentId"], home2.Data["documentId"])
	}
	if home2.Data["headline"] != "Welcome v2" || home2.Data["tagline"] != "Initial" {
		t.Fatalf("A02: unexpected updated singleton data: %+v", home2.Data)
	}
	client.Get("/api/v2/homepage").AssertOK().AssertSee("Welcome v2")

	hDel := rwClient.Delete("/api/v2/homepage").AssertStatus(http.StatusNoContent)
	if strings.TrimSpace(hDel.Body) != "" {
		t.Fatalf("A02: expected empty 204 body on singleton delete, got %q", hDel.Body)
	}
	client.Get("/api/v2/homepage").AssertStatus(http.StatusNotFound)

	// Putting again after singleton delete restores cleanly without failing!
	rwClient.PutJSON("/api/v2/homepage", map[string]any{
		"data": map[string]any{"headline": "Welcome v3"},
	}).AssertOK().AssertSee("Welcome v3")
	client.Get("/api/v2/homepage").AssertOK().AssertSee("Welcome v3")
}
