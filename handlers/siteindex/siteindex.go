package siteindex

import (
	"encoding/xml"
	"strings"

	siteactions "github.com/halowebid/halo-cms/actions/site"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"
)

func Robots(r *web.Request) *web.Response {
	base := strings.TrimRight(config.From(r).App.URL, "/")
	return web.Text("User-agent: *\nDisallow: /api/\nDisallow: /auth/\nDisallow: /dashboard\nSitemap: " + base + "/sitemap.xml\n")
}

func Sitemap(r *web.Request) *web.Response {
	base := strings.TrimRight(config.From(r).App.URL, "/")
	urls := []string{base + "/"}
	if db.From(r) != nil {
		if ready, err := schema.HasTable(r, "post_types"); err == nil && ready {
			published, err := siteactions.ListPublishedPaths(r)
			if err != nil {
				return web.Abort(500)
			}
			for _, path := range published {
				urls = append(urls, base+path)
			}
		}
	}
	var builder strings.Builder
	builder.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	for _, item := range urls {
		builder.WriteString("<url><loc>")
		_ = xml.EscapeText(&builder, []byte(item))
		builder.WriteString("</loc></url>\n")
	}
	builder.WriteString("</urlset>\n")
	return web.Text(builder.String()).WithHeader("Content-Type", "application/xml; charset=utf-8")
}
