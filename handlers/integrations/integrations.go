package integrations

import (
	"errors"
	"net/http"
	"strings"

	intactions "github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type createTokenForm struct {
	Name      string `json:"name"`
	ScopesCSV string `json:"scopesCsv"`
}

func (f *createTokenForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.ScopesCSV, rule.Max(255)),
	)
}

type createWebhookForm struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	EventsCSV string `json:"eventsCsv"`
	Secret    string `json:"secret"`
}

func (f *createWebhookForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.URL, rule.Required, rule.Max(512)),
		rule.Field(&f.EventsCSV, rule.Max(255)),
		rule.Field(&f.Secret, rule.Max(128)),
	)
}

type toggleWebhookForm struct {
	Enabled bool `json:"enabled"`
}

func (f *toggleWebhookForm) Rules() validation.Rules {
	return validation.For(f)
}

func Index(r *web.Request) *web.Response {
	tokens, err := intactions.ListTokens(r)
	if err != nil {
		return web.Fail(err)
	}
	webhooks, err := intactions.ListWebhooks(r)
	if err != nil {
		return web.Fail(err)
	}
	createdToken, _ := r.Session().Get("created_api_token").(string)
	r.Session().Forget("created_api_token")
	return inertia.Render("integrations/index", inertia.Props{
		"tokens":       tokens,
		"webhooks":     webhooks,
		"createdToken": createdToken,
	})
}

func StoreToken(r *web.Request) *web.Response {
	form, err := r.Validate[createTokenForm]()
	if err != nil {
		return web.Fail(err)
	}
	scopes := strings.Split(form.ScopesCSV, ",")
	_, rawToken, err := intactions.CreateToken(r, form.Name, scopes, accounts.Actor(r))
	if err != nil {
		return failure(err)
	}
	r.Session().Put("created_api_token", rawToken)
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func RevokeToken(r *web.Request) *web.Response {
	if err := intactions.RevokeToken(r, r.PathValue("token")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func StoreWebhook(r *web.Request) *web.Response {
	form, err := r.Validate[createWebhookForm]()
	if err != nil {
		return web.Fail(err)
	}
	events := strings.Split(form.EventsCSV, ",")
	if _, _, err := intactions.CreateWebhook(r, form.Name, form.URL, events, form.Secret, false); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func UpdateWebhook(r *web.Request) *web.Response {
	form, err := r.Validate[toggleWebhookForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := intactions.ToggleWebhook(r, r.PathValue("webhook"), form.Enabled); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func DestroyWebhook(r *web.Request) *web.Response {
	if err := intactions.DeleteWebhook(r, r.PathValue("webhook")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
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
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
