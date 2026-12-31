package routes

import (
	"net/http"

	"github.com/halowebid/halo-cms/handlers/contentapi"
	"github.com/halowebid/halo-cms/handlers/mcp"
	"github.com/halowebid/halo-cms/handlers/transfer"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func API(route *routing.Router, _ *config.Config) {
	route.Get("/version", version).Middleware(middleware.ThrottlePerMinute(60).WithBucket("api-version"))
	route.Get("/v1/types", contentapi.Types).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/v1/content/{type}", contentapi.Collection).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/v1/content/{type}/{slug}", contentapi.Entry).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/v1/menus", contentapi.Menus).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/openapi.json", contentapi.OpenAPI).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Post("/graphql", contentapi.GraphQL).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Post("/mcp", mcp.Handle).Middleware(middleware.ThrottlePerMinute(120).WithBucket("mcp-api"))
	route.Post("/transfer/pull", transfer.Pull).Middleware(middleware.ThrottlePerMinute(30).WithBucket("transfer-api"))
	route.Post("/transfer/push", transfer.Push).Middleware(middleware.ThrottlePerMinute(30).WithBucket("transfer-api"))
	route.Post("/upload", contentapi.UploadStore).Middleware(middleware.ThrottlePerMinute(60).WithBucket("upload-api"))
	route.Get("/upload/files", contentapi.UploadList).Middleware(middleware.ThrottlePerMinute(120).WithBucket("upload-api"))
	route.Get("/upload/files/{id}", contentapi.UploadShow).Middleware(middleware.ThrottlePerMinute(120).WithBucket("upload-api"))
	route.Get("/upload/files/{id}/thumbnail", contentapi.UploadThumbnail).Middleware(middleware.ThrottlePerMinute(120).WithBucket("upload-api"))
	route.Post("/upload/files/{id}/attach", contentapi.UploadAttach).Middleware(middleware.ThrottlePerMinute(60).WithBucket("upload-api"))
	route.Delete("/upload/files/{id}", contentapi.UploadDestroy).Middleware(middleware.ThrottlePerMinute(60).WithBucket("upload-api"))
	route.Get("/v2/{type}", contentapi.DeliveryList).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Post("/v2/{type}", contentapi.DeliveryStore).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Put("/v2/{type}", contentapi.DeliveryUpdate).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Delete("/v2/{type}", contentapi.DeliveryDestroy).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/v2/{type}/{documentId}", contentapi.DeliveryShow).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Put("/v2/{type}/{documentId}", contentapi.DeliveryUpdate).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Delete("/v2/{type}/{documentId}", contentapi.DeliveryDestroy).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Fallback(notFound)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}

func notFound(*web.Request) *web.Response {
	return web.Abort(http.StatusNotFound)
}
