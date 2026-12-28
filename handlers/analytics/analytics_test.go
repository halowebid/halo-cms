package analytics_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/handlers/analytics"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
)

func TestAnalytics(t *testing.T) {
	options := laravel.Options{Services: laravel.BuildServices(analytics.New), Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) { router.Post("/analytics/events", analytics.Store) }}}
	client := laraveltest.New(t, options, laraveltest.Env(map[string]string{"PUBLIC_ANALYTICS_ENABLED": "true", "PUBLIC_ANALYTICS_PRIVACY_URL": "https://example.org/privacy", "PUBLIC_GA_MEASUREMENT_ID": "G-TEST", "GA_MEASUREMENT_PROTOCOL_SECRET": "test-secret", "PUBLIC_UMAMI_SCRIPT_URL": "https://cloud.umami.is/script.js", "PUBLIC_UMAMI_WEBSITE_ID": "test-id"}))
	fake := httpclienttest.New(client)
	for _, body := range []map[string]string{{"event": "other", "screen": "welcome"}, {"event": "page_view"}, {"event": "page_view", "screen": "account"}, {"event": "page_view", "screen": "welcome", "url": "/private"}} {
		client.PostJSON("/analytics/events", body).AssertStatus(422)
	}
	fake.AssertNothingSent()
	client.PostJSON("/analytics/events", map[string]string{"event": "page_view", "screen": "welcome"}).AssertNoContent()
	fake.AssertSentCount(2)
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		u, err := url.Parse(req.URL)
		if err != nil || u.Scheme != "https" || u.Host != "www.google-analytics.com" || u.Path != "/mp/collect" || u.Query().Get("measurement_id") != "G-TEST" || u.Query().Get("api_secret") != "test-secret" {
			return false
		}
		var payload struct {
			ClientID string            `json:"client_id"`
			Consent  map[string]string `json:"consent"`
			Events   []struct {
				Name   string            `json:"name"`
				Params map[string]string `json:"params"`
			} `json:"events"`
		}
		return json.Unmarshal(req.Body, &payload) == nil && payload.ClientID != "" && payload.Consent["ad_user_data"] == "DENIED" && payload.Consent["ad_personalization"] == "DENIED" && len(payload.Events) == 1 && payload.Events[0].Name == "page_view" && payload.Events[0].Params["screen"] == "welcome"
	})
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://gateway.umami.is/api/send" && strings.Contains(string(req.Body), `"hostname":"halo-cms"`) && strings.Contains(string(req.Body), `"url":"/"`) && !strings.Contains(string(req.Body), "/private")
	})
}

func TestDisabledAnalytics(t *testing.T) {
	options := laravel.Options{Services: laravel.BuildServices(analytics.New), Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) { router.Post("/analytics/events", analytics.Store) }}}
	client := laraveltest.New(t, options, laraveltest.Env(map[string]string{"PUBLIC_ANALYTICS_ENABLED": "true", "PUBLIC_ANALYTICS_PRIVACY_URL": "https://user@example.org/privacy", "PUBLIC_GA_MEASUREMENT_ID": "G-TEST", "GA_MEASUREMENT_PROTOCOL_SECRET": "test-secret"}))
	fake := httpclienttest.New(client)
	client.PostJSON("/analytics/events", map[string]string{"event": "page_view", "screen": "welcome"}).AssertNoContent()
	fake.AssertNothingSent()
}
