package welcome

import (
	"strings"

	"github.com/halowebid/halo-cms/handlers/accounts"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	base := strings.TrimRight(config.From(r).App.URL, "/")
	return inertia.Render("welcome", inertia.Props{
		"laravelVersion": laravel.Version,
		"canonicalUrl":   base + "/",
		"socialImageUrl": base + "/og.png",
		"signInEnabled":  accounts.Enabled(r),
	}).WithHeader("Cache-Control", "no-store")
}
