package serviceworker_test

import (
	"github.com/halowebid/halo-cms/handlers/serviceworker"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"os"
	"path/filepath"
	"testing"
)

func TestServiceWorker(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "public/build"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "public/build/sw.js"), []byte("worker"), 0644); err != nil {
		t.Fatal(err)
	}
	client := laraveltest.New(t, laravel.Options{Configure: func(cfg *config.Config, _ *config.Env) { cfg.App.BasePath = root }, Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) { router.Get("/sw.js", serviceworker.Show) }}})
	client.Get("/sw.js").AssertStatus(200).AssertHeader("Content-Type", "text/javascript; charset=utf-8").AssertHeader("Cache-Control", "no-cache").AssertHeader("Service-Worker-Allowed", "/").AssertSee("worker")
}
