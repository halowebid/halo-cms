package routes

import (
	"net/http"

	"github.com/halowebid/halo-cms/handlers/contentapi"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func API(route *routing.Router, _ *config.Config) {
	route.Get("/version", version).Middleware(middleware.ThrottlePerMinute(60).WithBucket("api-version"))
	route.Get("/v1/types", contentapi.Types).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/v1/content/{type}", contentapi.Collection).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/v1/content/{type}/{slug}", contentapi.Entry).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/v1/taxonomies", contentapi.Taxonomies).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/v1/menus", contentapi.Menus).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Fallback(notFound)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}

func notFound(*web.Request) *web.Response {
	return web.Abort(http.StatusNotFound)
}
