package accounts

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/database/migrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

const setupDatabaseCheckTimeout = 3 * time.Second

type setupDatabasePage struct {
	LocalSetup bool
	Message    string
	CanPrepare bool
	Upgrade    bool
}

type setupDatabaseForm struct {
	Token           string `json:"setup_token"`
	BackupConfirmed bool   `json:"backup_confirmed"`
}

func ShowSetupDatabase(r *web.Request) *web.Response {
	ctx, cancel := context.WithTimeout(r, setupDatabaseCheckTimeout)
	defer cancel()
	page, response := inspectSetupDatabase(ctx)
	if response != nil {
		return response
	}
	if laravel.ServicesOf[*Settings](r).setupProof(r) == "" {
		return setupDatabaseFailure("Set SETUP_TOKEN on the server to unlock setup.", http.StatusServiceUnavailable)
	}
	page.LocalSetup = laravel.ServicesOf[*Settings](r).localSetup(r)
	return renderSetupDatabase(page)
}

func PrepareSetupDatabase(r *web.Request) *web.Response {
	settings := laravel.ServicesOf[*Settings](r)
	if !sameSetupOrigin(r, settings.appURL) {
		return setupDatabaseFailure("Open the setup page at the configured APP_URL and try again.", http.StatusForbidden)
	}
	if res := throttleDatabaseSetup(r); res != nil {
		return res
	}
	ctx, cancel := context.WithTimeout(r, 30*time.Second)
	defer cancel()
	page, response := inspectSetupDatabase(ctx)
	if response != nil {
		return response
	}
	if settings.setupProof(r) == "" {
		return setupDatabaseFailure("Set SETUP_TOKEN on the server to unlock setup.", http.StatusServiceUnavailable)
	}
	page.LocalSetup = settings.localSetup(r)
	input, err := r.Bind[setupDatabaseForm]()
	if err != nil {
		return setupDatabaseFailure("Enter the setup token and try again.", http.StatusUnprocessableEntity)
	}
	if !page.LocalSetup && !settings.matchesSetupToken(input.Token) {
		page.Message = "The setup token is not valid."
		return renderSetupDatabase(page).WithStatus(http.StatusForbidden)
	}
	if page.Upgrade && !input.BackupConfirmed {
		page.Message = "Confirm the backup before you continue."
		return renderSetupDatabase(page).WithStatus(http.StatusUnprocessableEntity)
	}
	migrator := db.Migrator{DB: db.From(ctx), Migrations: migrations.All}
	if _, err := migrator.Migrate(ctx); err != nil {
		return setupDatabaseFailure("Could not prepare the database. Check database permissions and migration status on the server, then open setup again.", http.StatusServiceUnavailable)
	}
	return web.Redirect("/setup").WithStatus(http.StatusSeeOther)
}

func inspectSetupDatabase(ctx context.Context) (setupDatabasePage, *web.Response) {
	var page setupDatabasePage
	conn := db.From(ctx)
	if conn == nil {
		return page, setupDatabaseUnavailable()
	}
	conn = conn.Writer()
	installed := false
	ready, err := conn.Schema().HasTable(ctx, "cms_installation")
	if err != nil {
		return page, setupDatabaseUnavailable()
	}
	if ready {
		_, err = models.InstalledCMS(ctx)
		switch {
		case err == nil:
			installed = true
		case db.IsNotFound(err):
			siteReady, checkErr := conn.Schema().HasColumn(ctx, "cms_installation", "site_settings")
			if checkErr != nil {
				return page, setupDatabaseUnavailable()
			}
			if siteReady {
				return page, web.Redirect("/setup").WithStatus(http.StatusSeeOther)
			}
		default:
			return page, setupDatabaseUnavailable()
		}
	}

	tables, err := conn.Schema().Tables(ctx)
	if err != nil {
		return page, setupDatabaseUnavailable()
	}
	if len(tables) > 0 {
		statuses, err := (db.Migrator{DB: conn, Migrations: migrations.All}).Status(ctx)
		if err != nil {
			return page, setupDatabaseUnavailable()
		}
		pending := false
		for _, status := range statuses {
			page.Upgrade = page.Upgrade || status.Registered && status.Batch > 0
			pending = pending || status.Registered && status.Batch == 0
		}
		if installed && !pending {
			return page, web.Abort(http.StatusNotFound)
		}
		if !page.Upgrade && (len(tables) != 1 || tables[0].Name != "migrations") {
			return page, setupDatabaseFailure("This is not a recognized Halo CMS database. Set DATABASE_URL to an empty database or an existing Halo CMS database.", http.StatusConflict)
		}
	}
	page.CanPrepare = true
	return page, nil
}

func (s *Settings) localSetup(r *web.Request) bool {
	if s.environment != "local" {
		return false
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	app, err := url.Parse(s.appURL)
	if err != nil || !strings.EqualFold(r.Host, app.Host) || (!strings.EqualFold(app.Hostname(), "localhost") && !net.ParseIP(app.Hostname()).IsLoopback()) {
		return false
	}
	for header := range r.Header {
		if header == "Forwarded" || header == "X-Real-Ip" || strings.HasPrefix(header, "X-Forwarded-") {
			return false
		}
	}
	return r.Method == http.MethodGet || sameSetupOrigin(r, s.appURL)
}

func sameSetupOrigin(r *web.Request, appURL string) bool {
	app, err := url.Parse(appURL)
	if err != nil || app.Host == "" || (app.Scheme != "http" && app.Scheme != "https") {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" || origin == "null" {
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	}
	return origin == app.Scheme+"://"+app.Host
}

func throttleDatabaseSetup(r *web.Request) *web.Response {
	// The database cache cannot limit requests before its table exists.
	store := cache.Use("memory")
	key := "cms-database-setup:" + r.IPNetwork()
	if _, err := store.Add(r, key, int64(0), time.Minute); err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	count, found, err := store.Increment(r, key, 1)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if !found || count > 8 {
		return web.Abort(http.StatusTooManyRequests).WithHeader("Retry-After", "60")
	}
	return nil
}

func setupDatabaseUnavailable() *web.Response {
	return setupDatabaseFailure("Cannot check the database. Check DATABASE_URL, database access, and the database server. For SQLite, check that the directory exists and is writable.", http.StatusServiceUnavailable)
}

func setupDatabaseFailure(message string, status int) *web.Response {
	return renderSetupDatabase(setupDatabasePage{Message: message}).WithStatus(status)
}

func renderSetupDatabase(page setupDatabasePage) *web.Response {
	return inertia.Render("setup", inertia.Props{
		"step": "database", "localSetup": page.LocalSetup, "message": page.Message, "canPrepare": page.CanPrepare, "upgrade": page.Upgrade,
	})
}
