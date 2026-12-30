package site

import (
	"testing"
)

func TestMenuURLSafety(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"/about", true}, {"/about?lang=en#team", true}, {"#section", true},
		{"https://example.com/path", true}, {"http://example.com", true}, {"mailto:hello@example.com", true},
		{"", false}, {"javascript:alert(1)", false}, {"//evil.example", false},
		{"/\\evil.example", false}, {"/\tevil", false}, {"https://", false},
		{"https://user:pass@example.com", false}, {"mailto:", false}, {"https://example.com\n.evil", false},
	}
	for _, tc := range cases {
		t.Run(tc.url, func(t *testing.T) {
			if got := isSafeMenuURL(tc.url); got != tc.want {
				t.Errorf("isSafeMenuURL(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func TestPublicMenuDropsInvalidItems(t *testing.T) {
	row := menuRow{ItemsJSON: `[{"id":"1","label":"Safe","url":"/about"},{"id":"2","label":"Secret","url":"javascript:alert(1)"},{"id":"3","label":"Blank","url":"//evil.example"}]`}
	menu, err := decodePublicMenu(row)
	if err != nil {
		t.Fatal(err)
	}
	if len(menu.Items) != 1 || menu.Items[0].Label != "Safe" {
		t.Fatalf("public items = %#v", menu.Items)
	}
	if _, err := decodePublicMenu(menuRow{ItemsJSON: `[invalid`}); err == nil {
		t.Fatal("invalid JSON must not be silently delivered")
	}
}
