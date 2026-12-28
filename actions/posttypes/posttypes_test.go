package posttypes

import (
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestActivationCompatibility(t *testing.T) {
	base := models.PostType{Key: "properties", Kind: "collection", Fields: []models.Field{{ID: "field1", Key: "title", Label: "Title", Kind: "text"}}}
	tests := []struct {
		name  string
		next  models.PostType
		valid bool
	}{
		{"unchanged", base, true},
		{"presentation", models.PostType{Key: "properties", Kind: "collection", Fields: []models.Field{{ID: "field1", Key: "title", Label: "Name", Kind: "text"}}}, true},
		{"optional addition", models.PostType{Key: "properties", Kind: "collection", Fields: []models.Field{{ID: "field1", Key: "title", Kind: "text"}, {ID: "field2", Key: "area", Kind: "integer"}}}, true},
		{"removed field", models.PostType{Key: "properties", Kind: "collection"}, false},
		{"changed field kind", models.PostType{Key: "properties", Kind: "collection", Fields: []models.Field{{ID: "field1", Key: "title", Kind: "integer"}}}, false},
		{"required addition", models.PostType{Key: "properties", Kind: "collection", Fields: []models.Field{{ID: "field1", Key: "title", Kind: "text"}, {ID: "field2", Key: "area", Kind: "integer", Required: true}}}, false},
		{"new requirement", models.PostType{Key: "properties", Kind: "collection", Fields: []models.Field{{ID: "field1", Key: "title", Kind: "text", Required: true}}}, false},
		{"changed type kind", models.PostType{Key: "properties", Kind: "singleton", Fields: base.Fields}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := compatible(base, tt.next); (err == nil) != tt.valid {
				t.Fatalf("compatible() error = %v, want valid %v", err, tt.valid)
			}
		})
	}
}
