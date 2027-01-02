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
	registerDeliveryRoutes(route.Prefix("/v2"))
	registerDeliveryRoutes(route.Where("type", deliveryType))
	route.Fallback(notFound)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}

func notFound(*web.Request) *web.Response {
	return web.Abort(http.StatusNotFound)
}

var validDeliveryType = routing.Matches(`[a-z][a-z0-9_]{0,63}`)

func deliveryType(key string) bool {
	switch key {
	case "v1", "v2", "version", "upload", "graphql", "transfer", "mcp":
		return false
	}
	return validDeliveryType(key)
}

func registerDeliveryRoutes(route *routing.Router) {
	route.Get("/{type}", contentapi.DeliveryList).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Post("/{type}", contentapi.DeliveryStore).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Put("/{type}", contentapi.DeliveryUpdate).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Delete("/{type}", contentapi.DeliveryDestroy).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Get("/{type}/{documentId}", contentapi.DeliveryShow).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Put("/{type}/{documentId}", contentapi.DeliveryUpdate).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
	route.Delete("/{type}/{documentId}", contentapi.DeliveryDestroy).Middleware(middleware.ThrottlePerMinute(120).WithBucket("content-api"))
}
