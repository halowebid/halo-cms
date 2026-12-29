package entries

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestPublicSEOMetadataAndBodyFields(t *testing.T) {
	fields := []models.Field{
		{ID: "title", Key: "title", Kind: "text"},
		{ID: "summary", Key: "summary", Kind: "richtext"},
		{ID: "seo-title", Key: "seo_title", Kind: "text"},
		{ID: "seo-description", Key: "seo_description", Kind: "textarea"},
	}
	values := map[string]json.RawMessage{
		"title":           json.RawMessage(`"Visible title"`),
		"summary":         json.RawMessage(`{"root":{"type":"root","children":[{"type":"paragraph","children":[{"type":"text","text":"Rich "},{"type":"text","text":"summary"}]},{"type":"paragraph","children":[{"type":"text","text":"Next line"}]}]}}`),
		"seo-title":       json.RawMessage(`" Search title "`),
		"seo-description": json.RawMessage(`" Search description "`),
	}
	if got := seoTextFor(fields, values, "seo_title"); got != "Search title" {
		t.Fatalf("SEO title = %q", got)
	}
	if got := seoTextFor(fields, values, "seo_description"); got != "Search description" {
		t.Fatalf("SEO description = %q", got)
	}
	body := publicBodyFields(fields)
	if got := descriptionFor(body, values); got != "Rich summary Next line" {
		t.Fatalf("rich text description = %q", got)
	}
	for _, field := range renderFields(body, values) {
		if strings.HasPrefix(field.Key, "seo_") {
			t.Fatalf("SEO field in body: %s", field.Key)
		}
	}
	if got := seoTextFor(body, values, "seo_title"); got != "" {
		t.Fatalf("inaccessible SEO title = %q", got)
	}
}

func TestPublicSEOMetadataFallbacks(t *testing.T) {
	fields := []models.Field{
		{ID: "summary", Key: "summary", Kind: "richtext"},
		{ID: "excerpt", Key: "excerpt", Kind: "text"},
		{ID: "seo", Key: "seo_description", Kind: "text"},
	}
	values := map[string]json.RawMessage{
		"summary": json.RawMessage(`{"root":{"type":"root","children":[{"type":"paragraph","children":[{"type":"text","text":" "}]}]}}`),
		"excerpt": json.RawMessage(`"  Fallback excerpt  "`),
		"seo":     json.RawMessage(`"   "`),
	}
	if got := seoTextFor(fields, values, "seo_description"); got != "" {
		t.Fatalf("blank SEO description = %q", got)
	}
	if got := descriptionFor(publicBodyFields(fields), values); got != "Fallback excerpt" {
		t.Fatalf("fallback = %q", got)
	}
	values["summary"] = json.RawMessage(`"{\"root\":{\"type\":\"root\"}}"`)
	delete(values, "excerpt")
	if got := descriptionFor(publicBodyFields(fields), values); got != "" {
		t.Fatalf("invalid rich text leaked as description: %q", got)
	}
	fields[2].Kind = "json"
	values["seo"] = json.RawMessage(`"not plain text"`)
	if got := seoTextFor(fields, values, "seo_description"); got != "" {
		t.Fatalf("non-text SEO field = %q", got)
	}
}
