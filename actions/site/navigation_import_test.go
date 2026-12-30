package site

import (
	"errors"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestConvertWordPressClassicNavigation(t *testing.T) {
	items, err := ConvertWordPressClassicNavigation([]WordPressClassicMenuItem{
		{ID: "12", Type: "custom", Title: " Home ", URL: "/", Target: "_blank"},
		{ID: "13", Type: "post_type", ObjectID: "45", Title: "About", URL: "https://old.example/about"},
	}, map[string]string{"45": "/about"})
	if err != nil || len(items) != 2 {
		t.Fatalf("items=%#v err=%v", items, err)
	}
	if items[0].Label != "Home" || items[0].URL != "/" || !items[0].OpenInNewTab || items[1].URL != "/about" || items[0].ID == "" || items[0].ID == items[1].ID {
		t.Fatalf("unexpected items: %#v", items)
	}
	cases := []WordPressClassicMenuItem{
		{ParentID: "1", Type: "custom", Title: "Nested", URL: "/"},
		{Type: "taxonomy", Title: "Category", ObjectID: "45"},
		{Type: "post_type", Title: "Missing", ObjectID: "46"},
		{Type: "custom", Title: "Unsafe", URL: "javascript:alert(1)"},
		{Type: "custom", Title: " ", URL: "/"},
		{Type: "custom", Title: "Bad target", URL: "/", Target: "frame"},
	}
	for _, item := range cases {
		if got, err := ConvertWordPressClassicNavigation([]WordPressClassicMenuItem{item}, map[string]string{"45": "/about"}); err == nil || got != nil || !errors.Is(err, models.ErrInvalid) {
			t.Errorf("item=%#v got=%#v err=%v", item, got, err)
		}
	}
	if got, err := ConvertWordPressClassicNavigation([]WordPressClassicMenuItem{{Type: "post_type", ObjectID: "45", Title: "Bad"}}, map[string]string{"45": "//evil.example"}); err == nil || got != nil {
		t.Fatalf("unsafe mapped URL accepted: %#v %v", got, err)
	}
}

func TestConvertWordPressBlockNavigation(t *testing.T) {
	content := `<!-- wp:navigation --><!-- wp:navigation-link {"label":"Home","url":"/","kind":"custom","opensInNewTab":true} /--><!-- wp:navigation-link {"label":"About","type":"page","kind":"post-type","id":45,"url":"https://old.example/about"} --><a href="https://old.example/about">About</a><!-- /wp:navigation-link --><!-- /wp:navigation -->`
	items, err := ConvertWordPressBlockNavigation(content, map[string]string{"45": "/about"})
	if err != nil || len(items) != 2 {
		t.Fatalf("items=%#v err=%v", items, err)
	}
	if items[0].URL != "/" || !items[0].OpenInNewTab || items[1].URL != "/about" || items[0].ID == "" || items[0].ID == items[1].ID {
		t.Fatalf("unexpected items: %#v", items)
	}
	cases := []string{
		`<!-- wp:navigation-link {"label":"A","url":"/","kind":"custom"} --><!-- wp:navigation-link {"label":"B","url":"/","kind":"custom"} /--><!-- /wp:navigation-link -->`,
		`<!-- wp:navigation-submenu {"label":"A"} /-->`,
		`<!-- wp:navigation-link {"label":"A","kind":"post-type","id":46} /-->`,
		`<!-- wp:navigation-link {"label":"A","kind":"taxonomy","id":45} /-->`,
		`<!-- wp:navigation-link {"label":"A","kind":"custom","url":"//evil.example"} /-->`,
		`<!-- wp:navigation-link {"label":"A","kind":"custom","url":"/"} -->`,
		`<!-- wp:navigation-link {bad} /-->`,
		`<!-- wp:navigation-link {"label":"A","kind":"custom","url":"/"} /--><!-- /wp:navigation -->`,
	}
	for _, input := range cases {
		if got, err := ConvertWordPressBlockNavigation(input, map[string]string{"45": "/about"}); err == nil || got != nil || !errors.Is(err, models.ErrInvalid) {
			t.Errorf("input=%s got=%#v err=%v", input, got, err)
		}
	}
}
