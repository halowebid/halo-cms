package feature_test

import (
	"testing"

	"github.com/halowebid/halo-cms/tests"
	laravel "go.laravel.com"
)

func TestWelcomeInertiaPage(t *testing.T) {
	client := tests.New(t)
	client.Get("/").AssertOK().
		AssertHeader("X-Frame-Options", "DENY").
		AssertHeader("Referrer-Policy", "strict-origin-when-cross-origin").
		AssertHeader("Cache-Control", "no-store").
		AssertInertia("welcome")
	client.Get("/missing").AssertStatus(404).AssertInertia("error")
}

func TestStatusPages(t *testing.T) {
	client := tests.New(t)
	client.Get("/signed-out").AssertOK().AssertSee("Signed out").
		AssertSee("Open halo-cms").AssertSee("noindex, nofollow")
	client.Get("/offline.html").AssertOK().AssertSee("You are offline").
		AssertSee("Reconnect to open halo-cms.").AssertSee("noindex, nofollow").AssertHeaderMissing("Set-Cookie")
	client.Get("/up").AssertOK()
}

func TestVersionAPI(t *testing.T) {
	client := tests.New(t)
	client.WithHeader("Origin", "https://other.example").Get("/api/version").AssertOK().
		AssertJSON(map[string]any{"laravel": laravel.Version}).
		AssertHeaderMissing("Access-Control-Allow-Origin").
		AssertHeaderMissing("Access-Control-Allow-Credentials")
	client.Get("/api/missing").AssertStatus(404).AssertHeader("Content-Type", "application/json")
}

func TestVersionAPIRateLimit(t *testing.T) {
	client := tests.New(t)
	for range 60 {
		client.Get("/api/version").AssertOK()
	}
	client.Get("/api/version").AssertStatus(429)
	client.WithIP("203.0.113.7").Get("/api/version").AssertOK()
}
