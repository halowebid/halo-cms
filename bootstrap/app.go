package bootstrap

import (
	"context"
	"crypto/rand"
	"maps"
	"strings"

	"github.com/halowebid/halo-cms/actions/forms"
	"github.com/halowebid/halo-cms/actions/observability"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/commands"
	"github.com/halowebid/halo-cms/database/migrations"
	"github.com/halowebid/halo-cms/database/schema"
	"github.com/halowebid/halo-cms/database/seeders"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/handlers/analytics"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/resources"
	"github.com/halowebid/halo-cms/routes"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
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
			notifications, err := forms.ConfigureNotifications(app.Env())
			if err != nil {
				return err
			}
			app.Services(notifications)
			app.Services(analytics.New(app.Env(), nil))
			app.Services(observability.NewFromEnv(app.Env()))
			return accounts.Validate(app.Env())
		},
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Bare:     routes.Bare,
			Health:   "/up",
			Channels: routes.Channels,
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Keep the proxy marker so local setup can reject forwarded requests.
			if cfg.App.Env == "local" {
				m.TrustedProxies = []string{"127.0.0.1", "::1"}
				m.TrustedHeaders = []string{"X-Forwarded-For"}
			}
			m.Remove(middleware.HandleCORS{})
			m.Global.Prepend(web.MiddlewareFunc(protectResponse))
			m.Web.Prepend(web.MiddlewareFunc(accounts.LoadInstallation))
			m.Web.Append(auth.Session[models.User]{}, inertia.Middleware{
				Share:          share,
				ErrorPage:      "error",
				EncryptHistory: true,
			}, web.MiddlewareFunc(dashboardRendering))
		},
		Views:      resources.Views,
		Drivers:    []db.Driver{postgres.Driver, mysql.Driver, sqlite.Driver},
		Errors:     web.Errors{DontFlash: []string{"setup_token", "password_confirmation"}},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,
		Commands:   commands.All,
		Schedule:   commands.Schedule,
	}
}

func dashboardRendering(r *web.Request, next web.Next) *web.Response {
	if r.URL.Path == "/dashboard" || strings.HasPrefix(r.URL.Path, "/dashboard/") {
		inertia.WithoutSSR(r)
	}
	return next(r)
}

func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{"name": config.From(r).App.Name, "status": r.Session().Get("status")}
	maps.Copy(props, accounts.Share(r))
	if props["menuManageContent"] == true && (r.URL.Path == "/dashboard" || strings.HasPrefix(r.URL.Path, "/dashboard/")) {
		scope, err := accounts.AccessScope(r)
		if err != nil {
			return nil, err
		}
		props["contentNavigation"] = inertia.Lazy(func(ctx context.Context) ([]posttypes.NavigationItem, error) {
			return posttypes.NavigationForScope(ctx, scope)
		})
	}
	return props, nil
}

func protectResponse(r *web.Request, next web.Next) *web.Response {
	nonce := rand.Text()
	reqID := observability.SanitizeRequestID(r.Header.Get("X-Request-ID"))
	traceParent := observability.SanitizeTraceParent(r.Header.Get("traceparent"))
	ctx := vite.WithCSPNonce(r.Context(), nonce)
	ctx = observability.WithRequestID(ctx, reqID)
	ctx = observability.WithTraceParent(ctx, traceParent)
	if rep := laravel.ServicesOf[*observability.Reporter](r); rep != nil {
		ctx = observability.WithReporter(ctx, rep)
	}
	res := next(r.WithContext(ctx))
	res.WithHeader("X-Request-ID", reqID).
		WithHeader("X-Frame-Options", "DENY").
		WithHeader("Referrer-Policy", "strict-origin-when-cross-origin").
		WithHeader("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
	if r.URL.Path == "/dashboard" || strings.HasPrefix(r.URL.Path, "/dashboard/") || strings.HasPrefix(r.URL.Path, "/api/") {
		res.WithHeader("Cache-Control", "no-store")
	}
	if strings.HasPrefix(r.URL.Path, "/auth/") || r.URL.Path == "/setup" || strings.HasPrefix(r.URL.Path, "/setup/") {
		res.WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "no-referrer")
	}
	if config.From(r).App.Env != "local" {
		res.WithHeader("Content-Security-Policy", "default-src 'none'; script-src 'self' 'nonce-"+nonce+"'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; worker-src 'self'; manifest-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	}
	return res
}
