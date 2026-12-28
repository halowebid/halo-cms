package serviceworker

import "go.laravel.com/web"

func Show(*web.Request) *web.Response {
	return web.File("public/build/sw.js").WithHeader("Content-Type", "text/javascript; charset=utf-8").WithHeader("Cache-Control", "no-cache").WithHeader("Service-Worker-Allowed", "/")
}
