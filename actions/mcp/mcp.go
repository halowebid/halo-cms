package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/db"
)

type RPCRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      any            `json:"id,omitempty"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type RPCResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *RPCError `json:"error,omitempty"`
}

type ToolDescriptor struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func tokenCanRead(tok models.APIToken) bool {
	return slices.Contains(tok.Scopes, "admin:read") || slices.Contains(tok.Scopes, "admin:write")
}

func tokenCanWrite(tok models.APIToken) bool {
	return slices.Contains(tok.Scopes, "admin:write")
}

func tokenCanPublish(tok models.APIToken) bool {
	return slices.Contains(tok.Scopes, "admin:write") && slices.Contains(tok.Scopes, "content:publish")
}

func ListTools(tok models.APIToken) []ToolDescriptor {
	tools := []ToolDescriptor{}
	if tokenCanRead(tok) {
		tools = append(tools,
			ToolDescriptor{Name: "types_list", Description: "List active post types"},
			ToolDescriptor{Name: "content_list", Description: "List entries for a post type"},
			ToolDescriptor{Name: "content_get", Description: "Read a single entry by documentId and locale"},
			ToolDescriptor{Name: "media_list", Description: "Browse media library assets"},
		)
	}
	if tokenCanWrite(tok) {
		tools = append(tools,
			ToolDescriptor{Name: "content_create", Description: "Create a private draft entry"},
			ToolDescriptor{Name: "content_update", Description: "Update an entry draft or create a locale variant"},
		)
	}
	if tokenCanPublish(tok) {
		tools = append(tools,
			ToolDescriptor{Name: "content_publish", Description: "Publish an approved draft entry"},
			ToolDescriptor{Name: "content_unpublish", Description: "Unpublish a live entry"},
		)
	}
	return tools
}

func HandleRPC(ctx context.Context, tok models.APIToken, req RPCRequest) RPCResponse {
	if tok.Audience != models.TokenAudienceAdmin {
		return RPCResponse{
			JSONRPC: "2.0", ID: req.ID,
			Error: &RPCError{Code: -32001, Message: "Admin token audience required for CMS MCP server."},
		}
	}
	switch req.Method {
	case "initialize":
		return RPCResponse{
			JSONRPC: "2.0", ID: req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]string{"name": "halo-cms-mcp", "version": "1.0.0"},
				"capabilities":    map[string]any{"tools": map[string]bool{"listChanged": false}},
			},
		}
	case "tools/list":
		return RPCResponse{
			JSONRPC: "2.0", ID: req.ID,
			Result: map[string]any{"tools": ListTools(tok)},
		}
	case "tools/call":
		name, _ := req.Params["name"].(string)
		args, _ := req.Params["arguments"].(map[string]any)
		if args == nil {
			args = map[string]any{}
		}
		res, rpcErr := callTool(ctx, tok, name, args)
		if rpcErr != nil {
			return RPCResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}
		}
		return RPCResponse{JSONRPC: "2.0", ID: req.ID, Result: res}
	default:
		return RPCResponse{
			JSONRPC: "2.0", ID: req.ID,
			Error: &RPCError{Code: -32601, Message: "Unknown MCP method: " + req.Method},
		}
	}
}

func adminScopeFor(tok models.APIToken) models.AccessScope {
	return models.AccessScope{
		Actor:             "mcp:" + tok.ID,
		FullAdmin:         tokenCanWrite(tok) && tokenCanPublish(tok),
		CanManageContent:  tokenCanRead(tok) || tokenCanWrite(tok),
		CanPublishContent: tokenCanPublish(tok),
	}
}

func resolveType(ctx context.Context, typeKey string) (models.PostType, error) {
	row, err := db.Table("post_types").WhereEq("type_key", typeKey).First[struct {
		ID string `db:"id"`
	}](ctx)
	if db.IsNotFound(err) {
		return models.PostType{}, models.ErrNotFound
	}
	if err != nil {
		return models.PostType{}, err
	}
	return posttypes.Get(ctx, row.ID, true)
}

func callTool(ctx context.Context, tok models.APIToken, name string, args map[string]any) (any, *RPCError) {
	scope := adminScopeFor(tok)
	switch name {
	case "types_list":
		if !tokenCanRead(tok) {
			return nil, &RPCError{Code: -32003, Message: "Forbidden: token lacks read access."}
		}
		all, err := posttypes.List(ctx)
		if err != nil {
			return nil, &RPCError{Code: -32603, Message: "Failed to list post types."}
		}
		return map[string]any{"types": all}, nil

	case "media_list":
		if !tokenCanRead(tok) {
			return nil, &RPCError{Code: -32003, Message: "Forbidden: token lacks read access."}
		}
		assets, err := media.ListAssets(ctx, "", "", "")
		if err != nil {
			return nil, &RPCError{Code: -32603, Message: "Failed to list media assets."}
		}
		return map[string]any{"assets": assets}, nil

	case "content_list":
		if !tokenCanRead(tok) {
			return nil, &RPCError{Code: -32003, Message: "Forbidden: token lacks read access."}
		}
		typeKey, _ := args["typeKey"].(string)
		pt, err := resolveType(ctx, typeKey)
		if err != nil {
			return nil, mapErr(err)
		}
		items, hasMore, err := entries.List(ctx, scope, pt.ID, "", "", 1)
		if err != nil {
			return nil, mapErr(err)
		}
		return map[string]any{"entries": items, "hasMore": hasMore}, nil

	case "content_get":
		if !tokenCanRead(tok) {
			return nil, &RPCError{Code: -32003, Message: "Forbidden: token lacks read access."}
		}
		typeKey, _ := args["typeKey"].(string)
		docID, _ := args["documentId"].(string)
		locale, _ := args["locale"].(string)
		pt, err := resolveType(ctx, typeKey)
		if err != nil {
			return nil, mapErr(err)
		}
		entry, err := entries.Get(ctx, scope, pt.ID, docID, locale)
		if err != nil {
			return nil, mapErr(err)
		}
		return map[string]any{"entry": entry}, nil

	case "content_create":
		if !tokenCanWrite(tok) {
			return nil, &RPCError{Code: -32003, Message: "Forbidden: token lacks write access."}
		}
		typeKey, _ := args["typeKey"].(string)
		locale, _ := args["locale"].(string)
		data, _ := args["data"].(map[string]any)
		pt, err := resolveType(ctx, typeKey)
		if err != nil {
			return nil, mapErr(err)
		}
		changes, err := mapFieldsByKey(pt, data)
		if err != nil {
			return nil, mapErr(err)
		}
		rawChanges, _ := json.Marshal(changes)
		opID, _ := nanoid.New()
		docID, err := entries.Write(ctx, scope, pt.ID, "", "create", entries.Input{
			SchemaRevision: pt.ActiveID,
			OperationID:    "mcp-" + opID,
			Locale:         locale,
			ChangesJSON:    string(rawChanges),
			ClearJSON:      "[]",
		})
		if err != nil {
			return nil, mapErr(err)
		}
		return map[string]any{"documentId": docID}, nil

	case "content_update":
		if !tokenCanWrite(tok) {
			return nil, &RPCError{Code: -32003, Message: "Forbidden: token lacks write access."}
		}
		typeKey, _ := args["typeKey"].(string)
		docID, _ := args["documentId"].(string)
		locale, _ := args["locale"].(string)
		data, _ := args["data"].(map[string]any)
		pt, err := resolveType(ctx, typeKey)
		if err != nil {
			return nil, mapErr(err)
		}
		entry, err := entries.Get(ctx, scope, pt.ID, docID, locale)
		if err != nil {
			return nil, mapErr(err)
		}
		// X09: When creating a new locale variant (entry.DraftID == ""), reject nested component row IDs copied from another locale/version!
		if entry.DraftID == "" {
			if err := rejectForeignRowIDsForNewLocale(ctx, pt, docID, locale, data); err != nil {
				return nil, &RPCError{Code: -32602, Message: err.Error()}
			}
		}
		changes, err := mapFieldsByKey(pt, data)
		if err != nil {
			return nil, mapErr(err)
		}
		rawChanges, _ := json.Marshal(changes)
		opID, _ := nanoid.New()
		_, err = entries.Write(ctx, scope, pt.ID, docID, "update", entries.Input{
			SchemaRevision: pt.ActiveID,
			ExpectedDraft:  entry.DraftID,
			OperationID:    "mcp-" + opID,
			Locale:         locale,
			ChangesJSON:    string(rawChanges),
			ClearJSON:      "[]",
		})
		if err != nil {
			return nil, mapErr(err)
		}
		return map[string]any{"documentId": docID, "locale": locale}, nil

	case "content_publish":
		if !tokenCanPublish(tok) {
			return nil, &RPCError{Code: -32003, Message: "Forbidden: token lacks publish access."}
		}
		typeKey, _ := args["typeKey"].(string)
		docID, _ := args["documentId"].(string)
		locale, _ := args["locale"].(string)
		pt, err := resolveType(ctx, typeKey)
		if err != nil {
			return nil, mapErr(err)
		}
		entry, err := entries.Get(ctx, scope, pt.ID, docID, locale)
		if err != nil {
			return nil, mapErr(err)
		}
		if err := entries.Publish(ctx, scope, pt.ID, docID, entries.PublicationInput{
			ExpectedPublished: entry.PublishedID,
			Input: entries.Input{
				SchemaRevision: pt.ActiveID,
				ExpectedDraft:  entry.DraftID,
				Locale:         locale,
			},
		}); err != nil {
			return nil, mapErr(err)
		}
		return map[string]any{"published": true, "documentId": docID}, nil

	default:
		return nil, &RPCError{Code: -32601, Message: "Unknown MCP tool: " + name}
	}
}

func mapFieldsByKey(pt models.PostType, data map[string]any) (map[string]any, error) {
	if len(data) == 0 {
		return nil, &models.ValidationError{Message: "Data object is required."}
	}
	byKey := map[string]models.Field{}
	for _, f := range pt.Fields {
		byKey[f.Key] = f
	}
	out := map[string]any{}
	for k, v := range data {
		f, ok := byKey[k]
		if !ok {
			return nil, &models.ValidationError{Message: "Unknown field: " + k}
		}
		out[f.ID] = v
	}
	return out, nil
}

func rejectForeignRowIDsForNewLocale(ctx context.Context, pt models.PostType, docID, targetLocale string, data map[string]any) error {
	variants, err := db.Table("document_variants").
		Select("id", "locale", "draft_id").
		WhereEq("document_id", docID).
		Get[struct {
		ID      string `db:"id"`
		Locale  string `db:"locale"`
		DraftID string `db:"draft_id"`
	}](ctx)
	if err != nil {
		return err
	}
	foreignIDs := map[string]bool{}
	for _, v := range variants {
		if v.Locale == targetLocale || v.DraftID == "" {
			continue
		}
		rev, rErr := db.Table("content_revisions").Select("payload").WhereEq("id", v.DraftID).First[struct {
			Payload string `db:"payload"`
		}](ctx)
		if rErr != nil {
			continue
		}
		var vals map[string]any
		if json.Unmarshal([]byte(rev.Payload), &vals) == nil {
			collectRowIDs(vals, foreignIDs)
		}
	}
	if len(foreignIDs) == 0 {
		return nil
	}
	submitted := map[string]bool{}
	for _, f := range pt.Fields {
		if f.Kind == "repeater" || f.Kind == "flexible" {
			if raw, ok := data[f.Key]; ok {
				collectRowIDs(raw, submitted)
			}
		}
	}
	for id := range submitted {
		if foreignIDs[id] {
			return fmt.Errorf("cannot reuse nested component row ID %q from another locale or revision when creating a new locale", id)
		}
	}
	return nil
}

func collectRowIDs(v any, dst map[string]bool) {
	switch cur := v.(type) {
	case []any:
		for _, item := range cur {
			if m, ok := item.(map[string]any); ok {
				if id, ok := m["id"].(string); ok && strings.TrimSpace(id) != "" {
					dst[id] = true
				}
			}
			collectRowIDs(item, dst)
		}
	case map[string]any:
		for _, child := range cur {
			collectRowIDs(child, dst)
		}
	}
}

func mapErr(err error) *RPCError {
	if errors.Is(err, models.ErrForbidden) {
		return &RPCError{Code: -32003, Message: "Forbidden."}
	}
	if errors.Is(err, models.ErrNotFound) {
		return &RPCError{Code: -32004, Message: "Resource not found."}
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		return &RPCError{Code: -32602, Message: ve.Message}
	}
	return &RPCError{Code: -32603, Message: "Tool execution failed."}
}
