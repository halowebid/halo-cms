package routes

import (
	"net/http"

	"github.com/yopem/halo-cms/handlers/accounts"
	"github.com/yopem/halo-cms/handlers/analytics"
	"github.com/yopem/halo-cms/handlers/readiness"
	"github.com/yopem/halo-cms/handlers/serviceworker"
	"github.com/yopem/halo-cms/handlers/siteindex"
	"github.com/yopem/halo-cms/handlers/welcome"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Web(route *routing.Router, _ *config.Config) {
	route.Get("/", welcome.Show).Middleware(
		middleware.ThrottlePerMinute(60).WithBucket("welcome"), web.MiddlewareFunc(accounts.Check),
	)
	route.Get("/account", accounts.Show).Middleware(web.MiddlewareFunc(accounts.Require))
	route.Get("/auth/login", accounts.Login).Middleware(middleware.ThrottlePerMinute(12).WithBucket("oidc-login"))
	route.Get("/auth/callback", accounts.Callback).Middleware(middleware.ThrottlePerMinute(12).WithBucket("oidc-callback"))
	route.Post("/auth/logout", accounts.Logout)
	route.Post("/analytics/events", analytics.Store).Middleware(middleware.ThrottlePerMinute(60).WithBucket("analytics"))
	route.View("/signed-out", "signed-out", nil)
	route.Fallback(notFound)
}

func Bare(route *routing.Router, _ *config.Config) {
	route.Get("/ready", readiness.Show)
	route.Get("/sw.js", serviceworker.Show)
	route.Get("/robots.txt", siteindex.Robots)
	route.Get("/sitemap.xml", siteindex.Sitemap)
	route.View("/offline.html", "offline", nil)
}

func notFound(*web.Request) *web.Response {
	return web.Abort(http.StatusNotFound)
}
