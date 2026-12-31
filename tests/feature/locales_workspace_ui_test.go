package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/webtest"
)

func TestLocalesWorkspaceInertiaUIAndDeliveryHistoryProp(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)

	// Unauthenticated user cannot access locales workspace.
	client.Get("/dashboard/settings/locales").AssertRedirect("/auth/login")

	// Admin creates locales via Inertia header and receives redirect back to workspace.
	auth.WithHeader("X-Inertia", "true").Post("/dashboard/locales", url.Values{
		"code": {"en"},
		"name": {"English"},
	}).AssertRedirect("/dashboard/settings/locales")
	auth.WithHeader("X-Inertia", "true").Post("/dashboard/locales", url.Values{
		"code": {"fr"},
		"name": {"French"},
	}).AssertRedirect("/dashboard/settings/locales")

	// Workspace renders Inertia page with locales + defaultLocale.
	auth.Get("/dashboard/settings/locales").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("defaultLocale", func(v string) bool { return v == "en" }).
			Where("locales.0.code", func(v string) bool { return v == "en" }).
			Where("locales.1.code", func(v string) bool { return v == "fr" }).Etc()
	})

	// Integrations workspace exposes deliverySettings.recordApiHistory prop.
	auth.Get("/dashboard/integrations").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("deliverySettings.recordApiHistory", func(v bool) bool { return v }).Etc()
	})

	// Switch default via Inertia and delete old locale via Inertia.
	auth.WithHeader("X-Inertia", "true").Post("/dashboard/locales/fr/default", nil).
		AssertRedirect("/dashboard/settings/locales")
	auth.WithHeader("X-Inertia", "true").Delete("/dashboard/locales/en?confirm=true").
		AssertRedirect("/dashboard/settings/locales")

	// Attempting to delete active default locale via JSON still returns 422.
	auth.Delete("/dashboard/locales/fr?confirm=true").AssertStatus(http.StatusUnprocessableEntity)
}
