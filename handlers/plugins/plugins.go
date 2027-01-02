package plugins

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	pluginactions "github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type registerPluginForm struct {
	ManifestJSON string `json:"manifestJson"`
}

func (f *registerPluginForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ManifestJSON, rule.Required, rule.Max(65536)))
}

type approveCapabilitiesForm struct {
	CapabilitiesCSV string `json:"capabilitiesCsv"`
}

func (f *approveCapabilitiesForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CapabilitiesCSV, rule.Max(2048)))
}

type togglePluginForm struct {
	Enabled             bool `json:"enabled"`
	ServerWorkerEnabled bool `json:"serverWorkerEnabled"`
	EmergencyDisable    bool `json:"emergencyDisable"`
}

func (f *togglePluginForm) Rules() validation.Rules {
	return validation.For(f)
}

func Index(r *web.Request) *web.Response {
	items, err := pluginactions.List(r)
	if err != nil {
		return web.Fail(err)
	}
	if r.IsJSON() || (r.Header.Get("X-Inertia") == "" && strings.Contains(r.Header.Get("Accept"), "application/json")) {
		return web.JSON(map[string]any{"plugins": items}).WithHeader("Cache-Control", "no-store")
	}
	return inertia.Render("plugins/index", inertia.Props{
		"plugins": items,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[registerPluginForm]()
	if err != nil {
		return web.Fail(err)
	}
	var manifest models.PluginManifest
	if err := json.Unmarshal([]byte(form.ManifestJSON), &manifest); err != nil {
		return web.Invalid("manifestJson", "Submit a valid plugin manifest JSON object.")
	}
	plugin, err := pluginactions.Register(r, manifest, "", accounts.Actor(r))
	if err != nil {
		return failure(err)
	}
	if r.IsJSON() {
		return web.JSON(plugin).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect("/dashboard/plugins").WithStatus(http.StatusSeeOther)
}

func Approve(r *web.Request) *web.Response {
	form, err := r.Validate[approveCapabilitiesForm]()
	if err != nil {
		return web.Fail(err)
	}
	parts := strings.Split(form.CapabilitiesCSV, ",")
	caps := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			caps = append(caps, trimmed)
		}
	}
	plugin, err := pluginactions.ApproveCapabilities(r, r.PathValue("plugin"), caps)
	if err != nil {
		return failure(err)
	}
	if r.IsJSON() {
		return web.JSON(plugin).WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect("/dashboard/plugins").WithStatus(http.StatusSeeOther)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[togglePluginForm]()
	if err != nil {
		return web.Fail(err)
	}
	update := func(r *web.Request) *web.Response {
		plugin, err := pluginactions.SetEnabled(r, r.PathValue("plugin"), form.Enabled, form.ServerWorkerEnabled, form.EmergencyDisable)
		if err != nil {
			return failure(err)
		}
		if r.IsJSON() {
			return web.JSON(plugin).WithHeader("Cache-Control", "no-store")
		}
		return web.Redirect("/dashboard/plugins").WithStatus(http.StatusSeeOther)
	}
	if form.Enabled && form.ServerWorkerEnabled {
		return accounts.RequireAdmin(r, update)
	}
	return update(r)
}

func Extensions(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	locale := strings.TrimSpace(r.URL.Query().Get("locale"))
	ext, err := pluginactions.ActiveAdminExtensions(r, scope, locale)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(ext).WithHeader("Cache-Control", "no-store")
}

func InvokeAction(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	plugin, action, err := pluginactions.AuthorizeDocumentAction(r, r.PathValue("plugin"), r.PathValue("action"), scope)
	if err != nil {
		return failure(err)
	}
	return web.JSON(map[string]any{
		"ok":       true,
		"pluginId": plugin.ID,
		"actionId": action.ID,
		"handler":  action.Handler,
	}).WithHeader("Cache-Control", "no-store")
}

func Destroy(r *web.Request) *web.Response {
	if err := pluginactions.Uninstall(r, r.PathValue("plugin")); err != nil {
		return failure(err)
	}
	if r.IsJSON() {
		return web.NoContent().WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect("/dashboard/plugins").WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		var invalid validation.Errors
		invalid.Add("form", ve.Message)
		for field, messages := range ve.Fields {
			for _, message := range messages {
				invalid.Add(field, message)
			}
		}
		return web.InvalidErrors(invalid)
	}
	return web.Fail(err)
}
