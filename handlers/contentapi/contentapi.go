package contentapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/posttypes"
	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/web"
)

func requireScope(r *web.Request, scope string) *web.Response {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return web.JSON(map[string]string{"error": "Missing Bearer API token."}).WithStatus(http.StatusUnauthorized)
	}
	rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	_, err := integrations.AuthenticateToken(r, rawToken, scope)
	if errors.Is(err, models.ErrForbidden) {
		return web.JSON(map[string]string{"error": "API token lacks required scope: " + scope}).WithStatus(http.StatusForbidden)
	}
	if err != nil {
		return web.JSON(map[string]string{"error": "Invalid or revoked API token."}).WithStatus(http.StatusUnauthorized)
	}
	return nil
}

func Types(r *web.Request) *web.Response {
	if denied := requireScope(r, "content:read"); denied != nil {
		return denied
	}
	list, err := posttypes.List(r)
	if err != nil {
		return web.Fail(err)
	}
	active := make([]map[string]any, 0, len(list))
	for _, pt := range list {
		if pt.ActiveID == "" {
			continue
		}
		active = append(active, map[string]any{
			"id":     pt.ID,
			"key":    pt.Key,
			"label":  pt.Label,
			"plural": pt.Plural,
			"kind":   pt.Kind,
		})
	}
	return web.JSON(map[string]any{"types": active})
}

func Collection(r *web.Request) *web.Response {
	if denied := requireScope(r, "content:read"); denied != nil {
		return denied
	}
	typeKey := r.PathValue("type")
	locale := strings.TrimSpace(r.URL.Query().Get("locale"))
	pt, items, err := entries.ListPublishedByType(r, typeKey, locale)
	if errors.Is(err, models.ErrNotFound) {
		return web.JSON(map[string]string{"error": "Post type not found."}).WithStatus(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"type":  pt.Key,
		"items": items,
	})
}

func Entry(r *web.Request) *web.Response {
	if denied := requireScope(r, "content:read"); denied != nil {
		return denied
	}
	typeKey := r.PathValue("type")
	slug := r.PathValue("slug")
	locale := strings.TrimSpace(r.URL.Query().Get("locale"))
	doc, err := entries.GetPublishedBySlug(r, typeKey, slug, locale)
	if errors.Is(err, models.ErrNotFound) {
		return web.JSON(map[string]string{"error": "Published entry not found."}).WithStatus(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	termIDs, _ := taxonomies.DocumentTermIDs(r, doc.DocumentID)
	return web.JSON(map[string]any{
		"document": doc,
		"termIds":  termIDs,
	})
}

func Taxonomies(r *web.Request) *web.Response {
	if denied := requireScope(r, "taxonomies:read"); denied != nil {
		return denied
	}
	items, err := taxonomies.List(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"taxonomies": items})
}

func Menus(r *web.Request) *web.Response {
	if denied := requireScope(r, "menus:read"); denied != nil {
		return denied
	}
	items, err := siteactions.ListMenus(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"menus": items})
}
