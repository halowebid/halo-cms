package posttypeexports

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	pkg, err := posttypes.Export(r, r.PathValue("type"))
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	encoded, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		return web.Fail(err)
	}
	filename := pkg.PostType.Key + ".schema.json"
	return web.Text(string(encoded)).
		WithHeader("Content-Type", "application/json; charset=utf-8").
		WithHeader("Content-Disposition", `attachment; filename="`+filename+`"`).
		WithHeader("Cache-Control", "no-store")
}
