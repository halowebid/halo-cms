package posttypes

import (
	"encoding/json"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func inverseType(key string, fields ...models.Field) models.PostType {
	return models.PostType{ID: key, Key: key, Label: key, Plural: key, Kind: "collection", Fields: fields}
}

func inverseField(id, key, target, inverse, cardinality string) models.Field {
	var c models.Constraints
	_ = json.Unmarshal([]byte(`{"targetTypeKey":"`+target+`","cardinality":"one","inverseKey":"`+inverse+`","inverseCardinality":"`+cardinality+`"}`), &c)
	return models.Field{ID: id, Key: key, Label: key, Kind: "relation", Constraints: &c}
}

func TestInverseRelationValidation(t *testing.T) {
	relation := inverseField("f", "author", "authors", "articles", "many")
	tests := []struct {
		name  string
		field models.Field
		valid bool
	}{
		{"valid", relation, true},
		{"missing cardinality", inverseField("f", "author", "authors", "articles", ""), false},
		{"missing key", inverseField("f", "author", "authors", "", "one"), false},
		{"invalid key", inverseField("f", "author", "authors", "Bad-key", "one"), false},
		{"invalid cardinality", inverseField("f", "author", "authors", "articles", "several"), false},
		{"wrong kind", func() models.Field { f := relation; f.Kind = "text"; return f }(), false},
		{"localized", func() models.Field { f := relation; f.Localized = true; return f }(), false},
		{"nested", models.Field{ID: "group", Key: "group", Label: "Group", Kind: "group", Fields: []models.Field{relation}}, false},
		{"legacy", inverseField("f", "author", "authors", "", ""), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pt := inverseType("articles", tt.field)
			pt.Locales = []string{"en"}
			pt.DefaultLocale = "en"
			if err := validate(pt); (err == nil) != tt.valid {
				t.Fatalf("validate: %v, valid=%v", err, tt.valid)
			}
		})
	}
}

func TestInverseRelationGraph(t *testing.T) {
	source := inverseType("articles", inverseField("f", "author", "authors", "articles", "many"))
	target := inverseType("authors")
	other := inverseType("news", inverseField("n", "writer", "authors", "articles", "one"))
	tests := []struct {
		name      string
		candidate models.PostType
		active    []models.PostType
		valid     bool
	}{
		{"valid", source, []models.PostType{target}, true},
		{"missing target", source, nil, false},
		{"target field collision", source, []models.PostType{inverseType("authors", models.Field{ID: "a", Key: "articles", Label: "Articles", Kind: "text"})}, false},
		{"inverse collision", source, []models.PostType{target, other}, false},
		{"candidate duplicate", inverseType("articles", source.Fields[0], inverseField("f2", "editor", "authors", "articles", "one")), []models.PostType{target}, false},
		{"target adds field", inverseType("authors", models.Field{ID: "a", Key: "articles", Label: "Articles", Kind: "text"}), []models.PostType{source, target}, false},
		{"new self relation", inverseType("articles", inverseField("f", "parent", "articles", "children", "many")), nil, true},
		{"new self collision", inverseType("articles", inverseField("f", "parent", "articles", "parent", "many")), nil, false},
		{"self valid", inverseType("articles", inverseField("f", "parent", "articles", "children", "many")), []models.PostType{inverseType("articles")}, true},
		{"self collision", inverseType("articles", inverseField("f", "parent", "articles", "parent", "many")), []models.PostType{inverseType("articles")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateRelationGraph(tt.candidate, tt.active); (err == nil) != tt.valid {
				t.Fatalf("graph: %v, valid=%v", err, tt.valid)
			}
		})
	}
}

func TestInverseRelationCompatibility(t *testing.T) {
	base := inverseType("articles", inverseField("f", "author", "authors", "articles", "many"))
	for _, tc := range []struct {
		name  string
		field models.Field
		valid bool
	}{
		{"unchanged", inverseField("f", "author", "authors", "articles", "many"), true},
		{"renamed inverse", inverseField("f", "author", "authors", "posts", "many"), false},
		{"changed inverse cardinality", inverseField("f", "author", "authors", "articles", "one"), false},
		{"removed inverse", inverseField("f", "author", "authors", "", ""), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := compatible(base, inverseType("articles", tc.field)); (err == nil) != tc.valid {
				t.Fatalf("compatible: %v", err)
			}
		})
	}
	legacy := inverseType("articles", inverseField("f", "author", "authors", "", ""))
	if err := compatible(legacy, base); err == nil {
		t.Fatal("adding inverse to active relation must fail")
	}
}
