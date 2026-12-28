package siteindex

import (
	"encoding/xml"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

func Robots(r *web.Request) *web.Response {
	base := strings.TrimRight(config.From(r).App.URL, "/")
	return web.Text("User-agent: *\nDisallow: /api/\nSitemap: " + base + "/sitemap.xml\n")
}

func Sitemap(r *web.Request) *web.Response {
	base := strings.TrimRight(config.From(r).App.URL, "/")
	var escaped strings.Builder
	_ = xml.EscapeText(&escaped, []byte(base+"/"))
	return web.Text("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n<url><loc>"+escaped.String()+"</loc></url>\n</urlset>\n").WithHeader("Content-Type", "application/xml; charset=utf-8")
}
