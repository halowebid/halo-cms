package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	return inertia.Render("dashboard", inertia.Props{"section": "overview"}).WithHeader("Cache-Control", "no-store")
}
