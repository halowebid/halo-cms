package accounts

import (
	"net/http"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func RequireContentAdmin(r *web.Request, next web.Next) *web.Response {
	if installation(r).AuthMode == models.AuthOff {
		inertia.WithoutSSR(r)
		return private(next(r))
	}
	return RequireAdmin(r, next)
}

func RequireAdmin(r *web.Request, next web.Next) *web.Response {
	if installation(r).AuthMode == models.AuthOff {
		return private(web.Abort(http.StatusForbidden))
	}
	return Require(r, func(r *web.Request) *web.Response {
		subject, _, _ := currentIdentity(r)
		if isInstallationAdmin(installation(r), subject) {
			return private(next(r))
		}
		return private(web.Abort(http.StatusForbidden))
	})
}

func isInstallationAdmin(installed models.Installation, subject string) bool {
	switch installed.AuthMode {
	case models.AuthLaravel:
		return installed.AdminUserID != nil && subject == *installed.AdminUserID
	case models.AuthOIDC:
		return installed.OIDCSubject != nil && subject == *installed.OIDCSubject
	default:
		return false
	}
}

func ShowSiteSettings(r *web.Request) *web.Response {
	if installation(r).AuthMode == models.AuthOff {
		return private(inertia.Render("dashboard", inertia.Props{"section": "settings"}))
	}
	return RequirePermission("settings.read")(r, renderSiteSettings)
}

func renderSiteSettings(r *web.Request) *web.Response {
	site := installation(r).Settings()
	if site.Name == "" {
		site = models.SiteSettings{Name: config.From(r).App.Name, Language: "en", Timezone: "UTC"}
	}
	status, _ := r.Session().Value[string]("site_settings_status")
	return private(inertia.Render("dashboard", inertia.Props{
		"section": "settings", "site": site, "appURL": laravel.ServicesOf[*Settings](r).appURL, "siteStatus": status,
	}))
}

func UpdateSiteSettings(r *web.Request) *web.Response {
	const path = "/dashboard/settings"
	input, err := r.Validate[siteForm]()
	if err != nil {
		return installationFormError(r, path, err)
	}
	if err := (models.SiteSettings(input)).Update(r); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("site_settings_status", "Site settings saved.")
	return private(web.Redirect(path).WithStatus(http.StatusSeeOther))
}
