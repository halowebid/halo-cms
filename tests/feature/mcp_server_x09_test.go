package feature_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
)

func TestMCPDiscoveryAuthNestedComponentIDRejectionAndRevocationX09(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess(admin.Email)

	// Localized type with a repeatable nested component.
	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{
			Key:       "sections",
			Label:     "Sections",
			Kind:      "repeater",
			Localized: true,
			Fields: []models.Field{
				{Key: "heading", Label: "Heading", Kind: "text", Required: true},
			},
		},
	})
	headingID := articlePT.Fields[1].Fields[0].ID
	_ = createAndActivateType(t, auth, "SecretNote", "SecretNotes", "secret_notes", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})

	// Mint a read-only admin token and a publisher admin token.
	_, readRaw, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name:         "MCP Read Only",
		Audience:     models.TokenAudienceAdmin,
		Scopes:       []string{"admin:read"},
		AllowedTypes: []string{"articles"},
		Creator:      admin.ID,
	})
	if err != nil {
		t.Fatalf("create read token: %v", err)
	}
	pubTok, pubRaw, err := integrations.CreateTokenWithOptions(ctx, integrations.TokenOptions{
		Name:     "MCP Publisher",
		Audience: models.TokenAudienceAdmin,
		Scopes:   []string{"admin:read", "admin:write", "content:publish"},
		Creator:  admin.ID,
	})
	if err != nil {
		t.Fatalf("create pub token: %v", err)
	}

	readClient := client.WithHeader("Authorization", "Bearer "+readRaw)
	pubClient := client.WithHeader("Authorization", "Bearer "+pubRaw)

	// 1. Compare tool discovery: read-only token sees only read tools; publisher sees write + publish + unpublish tools.
	listToolNames := func(resBody string) []string {
		var env struct {
			Result struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(resBody), &env); err != nil {
			t.Fatalf("decode tools/list: %v body=%s", err, resBody)
		}
		names := make([]string, 0, len(env.Result.Tools))
		for _, tool := range env.Result.Tools {
			names = append(names, tool.Name)
		}
		return names
	}

	readToolsRes := readClient.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}).AssertOK()
	readTools := listToolNames(readToolsRes.Body)
	if slices.Contains(readTools, "content_create") || slices.Contains(readTools, "content_publish") {
		t.Fatalf("read-only MCP token must not discover write/publish tools: %v", readTools)
	}
	if !slices.Contains(readTools, "content_list") || !slices.Contains(readTools, "types_list") {
		t.Fatalf("read-only MCP token missing read tools: %v", readTools)
	}

	pubToolsRes := pubClient.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}).AssertOK()
	pubTools := listToolNames(pubToolsRes.Body)
	for _, want := range []string{"content_create", "content_update", "content_publish", "content_unpublish"} {
		if !slices.Contains(pubTools, want) {
			t.Fatalf("publisher MCP token missing tool %q: %v", want, pubTools)
		}
	}

	// Read-only token's types_list respects AllowedTypes scope (does not expose secret_notes).
	typesRes := readClient.PostJSON("/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "types_list", "arguments": map[string]any{}},
	}).AssertOK()
	typesRes.AssertSee(`"articles"`).AssertDontSee(`"secret_notes"`)

	// 2. Direct unauthorized write attempt by read-only token is rejected (-32003).
	unauthWrite := readClient.PostJSON("/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name": "content_create",
			"arguments": map[string]any{
				"typeKey": "articles",
				"locale":  "en",
				"data":    map[string]any{"title": "Unauthorized"},
			},
		},
	}).AssertOK()
	unauthWrite.AssertSee("-32003").AssertSee("Forbidden")

	// 3. Publisher creates English entry with nested component row ID "row-en-v1", then updates to "row-en-v2"
	//    so "row-en-v1" lives ONLY in an older revision!
	createRes := pubClient.PostJSON("/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{
			"name": "content_create",
			"arguments": map[string]any{
				"typeKey": "articles",
				"locale":  "en",
				"data": map[string]any{
					"title": "English V1",
					"sections": []map[string]any{
						{"id": "row-en-v1", "values": map[string]any{headingID: "Intro V1"}},
					},
				},
			},
		},
	}).AssertOK()
	var created struct {
		Result struct {
			DocumentID string `json:"documentId"`
		} `json:"result"`
		Error any `json:"error"`
	}
	if err := json.Unmarshal([]byte(createRes.Body), &created); err != nil || created.Error != nil || created.Result.DocumentID == "" {
		t.Fatalf("mcp content_create failed: err=%v body=%s", err, createRes.Body)
	}
	docID := created.Result.DocumentID

	pubClient.PostJSON("/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{
			"name": "content_update",
			"arguments": map[string]any{
				"typeKey":    "articles",
				"documentId": docID,
				"locale":     "en",
				"data": map[string]any{
					"title": "English V2",
					"sections": []map[string]any{
						{"id": "row-en-v2", "values": map[string]any{headingID: "Intro V2"}},
					},
				},
			},
		},
	}).AssertOK().AssertDontSee(`"error"`)

	// 4. X09: Attempt to create new French locale reusing nested component ID from an OLDER English version ("row-en-v1")!
	//    Must be rejected (-32602) rather than creating empty components or persisting the French draft.
	foreignOldRes := pubClient.PostJSON("/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{
			"name": "content_update",
			"arguments": map[string]any{
				"typeKey":    "articles",
				"documentId": docID,
				"locale":     "fr",
				"data": map[string]any{
					"title": "Francais Bad",
					"sections": []map[string]any{
						{"id": "row-en-v1", "values": map[string]any{headingID: "Intro FR"}},
					},
				},
			},
		},
	}).AssertOK()
	foreignOldRes.AssertSee("-32602").AssertSee("row-en-v1")

	// Confirm French locale was NOT created!
	frAfterReject, err := entries.Get(ctx, scope, articlePT.ID, docID, "fr")
	if err != nil {
		t.Fatalf("get fr after reject: %v", err)
	}
	if frAfterReject.DraftID != "" {
		t.Fatalf("expected French draft NOT to be created on rejected foreign row ID, got draftId=%q", frAfterReject.DraftID)
	}

	// 5. Creating French locale with a fresh component row ID succeeds.
	pubClient.PostJSON("/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 8, "method": "tools/call",
		"params": map[string]any{
			"name": "content_update",
			"arguments": map[string]any{
				"typeKey":    "articles",
				"documentId": docID,
				"locale":     "fr",
				"data": map[string]any{
					"title": "Francais Bon",
					"sections": []map[string]any{
						{"id": "row-fr-fresh", "values": map[string]any{headingID: "Introduction FR"}},
					},
				},
			},
		},
	}).AssertOK().AssertDontSee(`"error"`)

	// 6. Publisher can publish and unpublish via MCP.
	pubClient.PostJSON("/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 9, "method": "tools/call",
		"params": map[string]any{
			"name":      "content_publish",
			"arguments": map[string]any{"typeKey": "articles", "documentId": docID, "locale": "en"},
		},
	}).AssertOK().AssertSee(`"published":true`)

	pubClient.PostJSON("/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "tools/call",
		"params": map[string]any{
			"name":      "content_unpublish",
			"arguments": map[string]any{"typeKey": "articles", "documentId": docID, "locale": "en"},
		},
	}).AssertOK().AssertSee(`"unpublished":true`)

	enAfterUnpub, err := entries.Get(ctx, scope, articlePT.ID, docID, "en")
	if err != nil || enAfterUnpub.PublicationState != "draft" {
		t.Fatalf("expected unpublished draft state after MCP content_unpublish, got err=%v state=%q", err, enAfterUnpub.PublicationState)
	}

	// 7. X09: Live token revocation immediately blocks subsequent MCP calls with 401.
	if err := integrations.RevokeToken(ctx, pubTok.ID); err != nil {
		t.Fatalf("revoke token: %v", err)
	}
	revokedRes := pubClient.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 11, "method": "tools/list"})
	revokedRes.AssertStatus(http.StatusUnauthorized)
	if !strings.Contains(revokedRes.Body, "revoked") {
		t.Fatalf("expected revoked token error message, got: %s", revokedRes.Body)
	}
}
