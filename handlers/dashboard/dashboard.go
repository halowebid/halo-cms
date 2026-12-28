package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	section := "overview"
	switch r.URL.Path {
	case "/dashboard/settings":
		section = "settings"
	case "/dashboard/users":
		section = "users"
	}
	return inertia.Render("dashboard", inertia.Props{"section": section}).WithHeader("Cache-Control", "no-store")
}
