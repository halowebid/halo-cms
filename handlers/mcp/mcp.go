package mcp

import (
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/integrations"
	mcpactions "github.com/halowebid/halo-cms/actions/mcp"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/web"
)

func Handle(r *web.Request) *web.Response {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return web.JSON(mcpactions.RPCResponse{
			JSONRPC: "2.0",
			Error:   &mcpactions.RPCError{Code: -32001, Message: "Missing Bearer admin token."},
		}).WithStatus(http.StatusUnauthorized).WithHeader("Cache-Control", "no-store")
	}
	rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	tok, err := integrations.AuthenticateTokenForAudience(r, rawToken, models.TokenAudienceAdmin, "")
	if errors.Is(err, models.ErrForbidden) {
		return web.JSON(mcpactions.RPCResponse{
			JSONRPC: "2.0",
			Error:   &mcpactions.RPCError{Code: -32003, Message: "Token audience must be admin for MCP access."},
		}).WithStatus(http.StatusForbidden).WithHeader("Cache-Control", "no-store")
	}
	if err != nil {
		return web.JSON(mcpactions.RPCResponse{
			JSONRPC: "2.0",
			Error:   &mcpactions.RPCError{Code: -32001, Message: "Invalid, expired, or revoked admin token."},
		}).WithStatus(http.StatusUnauthorized).WithHeader("Cache-Control", "no-store")
	}
	req, err := r.JSON[mcpactions.RPCRequest]()
	if err != nil || req.Method == "" {
		return web.JSON(mcpactions.RPCResponse{
			JSONRPC: "2.0",
			Error:   &mcpactions.RPCError{Code: -32700, Message: "Invalid JSON-RPC request."},
		}).WithStatus(http.StatusBadRequest).WithHeader("Cache-Control", "no-store")
	}
	resp := mcpactions.HandleRPC(r, tok, req)
	return web.JSON(resp).WithHeader("Cache-Control", "no-store")
}
