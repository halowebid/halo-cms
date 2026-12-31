package dashboard

import (
	"errors"
	"net/http"
	"strings"

	dashactions "github.com/halowebid/halo-cms/actions/dashboard"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

func dashboardSubject(r *web.Request) string {
	actor := strings.TrimSpace(accounts.Actor(r))
	if strings.HasPrefix(actor, "staff:") {
		return strings.TrimPrefix(actor, "staff:")
	}
	return actor
}

func Show(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if !scope.CanManageContent {
		return inertia.Render("dashboard", inertia.Props{"section": "overview"}).WithHeader("Cache-Control", "no-store")
	}
	overview, err := dashactions.BuildOverview(r, scope, dashboardSubject(r))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("dashboard", inertia.Props{
		"section":  "overview",
		"overview": overview,
	}).WithHeader("Cache-Control", "no-store")
}

type dashboardLayoutForm struct {
	WidgetOrderCSV   string `json:"widgetOrderCsv"`
	HiddenWidgetsCSV string `json:"hiddenWidgetsCsv"`
}

func (f *dashboardLayoutForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.WidgetOrderCSV, rule.Max(512)),
		rule.Field(&f.HiddenWidgetsCSV, rule.Max(512)),
	)
}

func SaveLayout(r *web.Request) *web.Response {
	form, err := r.Validate[dashboardLayoutForm]()
	if err != nil {
		return web.Fail(err)
	}
	var order, hidden []string
	if strings.TrimSpace(form.WidgetOrderCSV) != "" {
		for _, p := range strings.Split(form.WidgetOrderCSV, ",") {
			if v := strings.TrimSpace(p); v != "" {
				order = append(order, v)
			}
		}
	}
	if strings.TrimSpace(form.HiddenWidgetsCSV) != "" {
		for _, p := range strings.Split(form.HiddenWidgetsCSV, ",") {
			if v := strings.TrimSpace(p); v != "" {
				hidden = append(hidden, v)
			}
		}
	}
	layout, err := dashactions.SavePersonalLayout(r, dashboardSubject(r), order, hidden)
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		var invalid validation.Errors
		invalid.Add("form", ve.Message)
		for field, msgs := range ve.Fields {
			for _, m := range msgs {
				invalid.Add(field, m)
			}
		}
		return web.InvalidErrors(invalid)
	}
	if err != nil {
		return web.Fail(err)
	}
	if r.Header.Get("X-Inertia") == "true" {
		return web.Redirect("/dashboard").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(layout).WithHeader("Cache-Control", "no-store")
}
