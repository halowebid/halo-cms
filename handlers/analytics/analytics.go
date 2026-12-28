package analytics

import (
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	gonanoid "github.com/matoous/go-nanoid/v2"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type Settings struct {
	enabled        bool
	privacyURL     string
	measurementID  string
	secret         string
	umamiScriptURL string
	websiteID      string
}

func New(env *config.Env, _ *laravel.App) *Settings {
	return &Settings{
		enabled:        env.String("PUBLIC_ANALYTICS_ENABLED") == "true",
		privacyURL:     env.String("PUBLIC_ANALYTICS_PRIVACY_URL"),
		measurementID:  env.String("PUBLIC_GA_MEASUREMENT_ID"),
		secret:         env.String("GA_MEASUREMENT_PROTOCOL_SECRET"),
		umamiScriptURL: env.String("PUBLIC_UMAMI_SCRIPT_URL"),
		websiteID:      env.String("PUBLIC_UMAMI_WEBSITE_ID"),
	}
}

type event struct {
	Event  string `json:"event"`
	Screen string `json:"screen"`
}

func (e *event) Rules() validation.Rules {
	return validation.For(e, rule.Field(&e.Event, rule.Required), rule.Field(&e.Screen, rule.Required))
}

func Store(r *web.Request) *web.Response {
	return store(r).WithHeader("Cache-Control", "no-store")
}

func store(r *web.Request) *web.Response {
	fields, err := r.JSON[map[string]json.RawMessage]()
	if err != nil {
		return web.Invalid("event", "Invalid event.")
	}
	for key := range fields {
		if key != "event" && key != "screen" {
			return web.Invalid("event", "This input contains an unsupported field.")
		}
	}
	input, err := r.Validate[event]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Event != "page_view" {
		return web.Invalid("event", "Select a supported event.")
	}
	if input.Screen != "welcome" {
		return web.Invalid("screen", "Select a supported screen.")
	}
	settings := laravel.ServicesOf[*Settings](r)
	privacy, err := url.Parse(settings.privacyURL)
	if !settings.enabled || err != nil || privacy.Scheme != "https" || privacy.Hostname() == "" || privacy.User != nil {
		return web.NoContent()
	}
	noRedirect := func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	if settings.measurementID != "" && settings.secret != "" {
		id, _ := r.Session().Get("analytics.client_id").(string)
		if id == "" {
			var err error
			id, err = gonanoid.New(43)
			if err != nil {
				return web.NoContent()
			}
			r.Session().Put("analytics.client_id", id)
		}
		payload := struct {
			ClientID string            `json:"client_id"`
			Consent  map[string]string `json:"consent"`
			Events   []struct {
				Name   string            `json:"name"`
				Params map[string]string `json:"params"`
			} `json:"events"`
		}{ClientID: id, Consent: map[string]string{"ad_user_data": "DENIED", "ad_personalization": "DENIED"}}
		payload.Events = append(payload.Events, struct {
			Name   string            `json:"name"`
			Params map[string]string `json:"params"`
		}{Name: "page_view", Params: map[string]string{"screen": "welcome"}})
		_, _ = httpclient.CheckRedirect(noRedirect).Timeout(2*time.Second).
			QueryParam("measurement_id", settings.measurementID).QueryParam("api_secret", settings.secret).
			JSON(payload).Post(r, "https://www.google-analytics.com/mp/collect")
	}
	if settings.umamiScriptURL == "https://cloud.umami.is/script.js" && settings.websiteID != "" {
		payload := struct {
			Type    string            `json:"type"`
			Payload map[string]string `json:"payload"`
		}{Type: "event", Payload: map[string]string{"hostname": "halo-cms", "url": "/", "website": settings.websiteID}}
		_, _ = httpclient.CheckRedirect(noRedirect).Timeout(2*time.Second).
			Header("User-Agent", "halo-cms/1.0").JSON(payload).Post(r, "https://gateway.umami.is/api/send")
	}
	return web.NoContent()
}
