package siteindex_test

import (
	"github.com/halowebid/halo-cms/handlers/siteindex"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"testing"
)

func TestSiteIndex(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
		router.Get("/robots.txt", siteindex.Robots)
		router.Get("/sitemap.xml", siteindex.Sitemap)
	}}}, laraveltest.Env(map[string]string{"APP_URL": "https://example.org"}))
	client.Get("/robots.txt").AssertStatus(200).AssertHeader("Content-Type", "text/plain; charset=utf-8").AssertSee("Sitemap: https://example.org/sitemap.xml")
	client.Get("/sitemap.xml").AssertStatus(200).AssertHeader("Content-Type", "application/xml; charset=utf-8").AssertSee("<loc>https://example.org/</loc>")
}
