package readiness_test

import (
	"github.com/halowebid/halo-cms/handlers/readiness"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"testing"
)

func TestUnavailableDatabase(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) { router.Get("/ready", readiness.Show) }}}, laraveltest.Env(map[string]string{"DATABASE_URL": ""}))
	client.Get("/ready").AssertStatus(503).AssertHeader("Cache-Control", "no-store").AssertHeader("X-Robots-Tag", "noindex").AssertSee("Database unavailable")
}
