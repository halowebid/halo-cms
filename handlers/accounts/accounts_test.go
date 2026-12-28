package accounts

import (
	"net/http/httptest"
	"testing"
	"time"

	"go.laravel.com/web"
)

func TestDocumentDestination(t *testing.T) {
	for _, tc := range []struct{ target, mode, dest, inertia, want string }{
		{"/page?q=1", "navigate", "document", "", "/page?q=1"},
		{"/page", "navigate", "empty", "", "/page"},
		{"/page", "cors", "document", "", ""},
		{"/page", "navigate", "document", "true", ""},
		{"//evil.test/path", "navigate", "document", "", ""},
	} {
		r := httptest.NewRequest("GET", tc.target, nil)
		r.Header.Set("Sec-Fetch-Mode", tc.mode)
		r.Header.Set("Sec-Fetch-Dest", tc.dest)
		if tc.inertia != "" {
			r.Header.Set("X-Inertia", tc.inertia)
		}
		if got := documentDestination(web.NewRequest(r)); got != tc.want {
			t.Errorf("target %q: got %q, want %q", tc.target, got, tc.want)
		}
	}
}

func TestCallbackStateAndExpiry(t *testing.T) {
	login := pendingLogin{State: "expected", ExpiresAt: time.Now().Add(time.Minute)}
	if !login.valid("expected") || login.valid("wrong") || login.valid("") {
		t.Fatal("state check failed")
	}
	login.ExpiresAt = time.Now().Add(-time.Second)
	if login.valid("expected") {
		t.Fatal("expired login accepted")
	}
}
