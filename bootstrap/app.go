package bootstrap

import (
	"crypto/rand"
	"maps"
	"strings"

	"github.com/yopem/halo-cms/commands"
	"github.com/yopem/halo-cms/database/migrations"
	"github.com/yopem/halo-cms/database/schema"
	"github.com/yopem/halo-cms/database/seeders"
	"github.com/yopem/halo-cms/handlers/accounts"
	"github.com/yopem/halo-cms/handlers/analytics"
	"github.com/yopem/halo-cms/resources"
	"github.com/yopem/halo-cms/routes"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/vite"
	"go.laravel.com/web"
)

func Options() laravel.Options {
	return laravel.Options{
		Configure: accounts.Configure,
		Services:  laravel.BuildServices(accounts.New),
		Register: func(app *laravel.Registrar) error {
			app.Services(analytics.New(app.Env(), nil))
			return accounts.Validate(app.Env())
		},
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Bare:     routes.Bare,
			Health:   "/up",
			Channels: routes.Channels,
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Remove(middleware.HandleCORS{})
			m.Global.Prepend(web.MiddlewareFunc(protectResponse))
			m.Web.Append(inertia.Middleware{
				Share:          share,
				ErrorPage:      "error",
				EncryptHistory: true,
			})
		},
		Views:      resources.Views,
		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,
		Commands:   commands.All,
		Schedule:   commands.Schedule,
	}
}

func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{"name": config.From(r).App.Name, "status": r.Session().Get("status")}
	maps.Copy(props, accounts.Share(r))
	return props, nil
}

func protectResponse(r *web.Request, next web.Next) *web.Response {
	nonce := rand.Text()
	res := next(r.WithContext(vite.WithCSPNonce(r.Context(), nonce)))
	res.WithHeader("X-Frame-Options", "DENY").
		WithHeader("Referrer-Policy", "strict-origin-when-cross-origin").
		WithHeader("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
	if strings.HasPrefix(r.URL.Path, "/auth/") {
		res.WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "no-referrer")
	}
	if config.From(r).App.Env != "local" {
		res.WithHeader("Content-Security-Policy", "default-src 'none'; script-src 'self' 'nonce-"+nonce+"'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; worker-src 'self'; manifest-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	}
	return res
}
