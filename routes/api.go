package routes

import (
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func API(route *routing.Router, _ *config.Config) {
	route.Get("/version", version).Middleware(middleware.ThrottlePerMinute(60).WithBucket("api-version"))
	route.Fallback(notFound)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}

func notFound(*web.Request) *web.Response {
	return web.Abort(http.StatusNotFound)
}
