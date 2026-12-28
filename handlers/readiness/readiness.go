package readiness

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	ctx, cancel := context.WithTimeout(r, 2*time.Second)
	defer cancel()
	database := db.From(r)
	var result int
	if database == nil || database.QueryRowContext(ctx, "SELECT 1").Scan(&result) != nil {
		return web.Text("Database unavailable").WithStatus(http.StatusServiceUnavailable).WithHeader("Cache-Control", "no-store").WithHeader("X-Robots-Tag", "noindex")
	}
	return web.Text("Ready").WithHeader("Cache-Control", "no-store").WithHeader("X-Robots-Tag", "noindex")
}
