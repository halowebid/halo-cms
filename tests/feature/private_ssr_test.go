package feature_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
)

func TestDashboardDoesNotSendPropsToSSR(t *testing.T) {
	var requests atomic.Int32
	renderer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"head":[],"body":"<p>Fixture renderer</p>"}`))
	}))
	defer renderer.Close()
	client := tests.New(t, laraveltest.Env(map[string]string{"INERTIA_SSR": "true", "INERTIA_SSR_URL": renderer.URL}))
	client.Get("/").AssertOK().AssertSee("Fixture renderer")
	before := requests.Load()
	for path, status := range map[string]int{"/dashboard": 200, "/dashboard/menus": 200, "/dashboard/taxonomies": 200, "/dashboard/forms/contact": 403} {
		client.Get(path).AssertStatus(status).AssertHeader("Cache-Control", "no-store").AssertDontSee("Fixture renderer")
		if requests.Load() != before {
			t.Fatalf("%s sent private props to SSR", path)
		}
	}
}
