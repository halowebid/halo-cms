package accounts

import "testing"

func TestValidSubject(t *testing.T) {
	for _, subject := range []string{"a", "abc-123"} {
		if !validSubject(subject) {
			t.Fatalf("valid subject rejected: %q", subject)
		}
	}
	for _, subject := range []string{"", "has space", "\n", string(make([]byte, 256))} {
		if validSubject(subject) {
			t.Fatalf("invalid subject accepted: %q", subject)
		}
	}
}

func TestCallbackURL(t *testing.T) {
	for _, tc := range []struct {
		base, override, environment string
		valid                       bool
	}{
		{"https://app.example", "", "production", true},
		{"http://localhost:3000", "", "local", true},
		{"http://localhost:3000", "", "production", false},
		{"https://app.example", "https://evil.example/auth/callback", "production", false},
		{"https://app.example", "https://app.example/auth/callback?x=1", "production", false},
		{"https://user@app.example", "", "production", false},
	} {
		_, ok := callbackURL(tc.base, tc.override, tc.environment)
		if ok != tc.valid {
			t.Errorf("callback %q %q %q: got %t", tc.base, tc.override, tc.environment, ok)
		}
	}
}
