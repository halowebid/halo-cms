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
		{"new uniqueness", models.PostType{Key: "properties", Kind: "collection", Fields: []models.Field{{ID: "field1", Key: "title", Kind: "text", Unique: true}}}, false},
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

func TestValidateScalarConstraints(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	int64Ptr := func(v int64) *int64 { return &v }
	base := func(fields ...models.Field) models.PostType {
		return models.PostType{Label: "Item", Plural: "Items", Key: "items", Kind: "collection", Fields: fields}
	}
	valid := []models.PostType{
		base(
			models.Field{ID: "f1", Key: "title", Label: "Title", Kind: "text", Constraints: &models.Constraints{MinLength: intPtr(2), MaxLength: intPtr(100), Pattern: `^[A-Za-z0-9 ]+$`}},
			models.Field{ID: "f2", Key: "slug", Label: "Slug", Kind: "slug", Constraints: &models.Constraints{SourceKey: "title"}},
			models.Field{ID: "f3", Key: "rating", Label: "Rating", Kind: "integer", Constraints: &models.Constraints{Min: int64Ptr(1), Max: int64Ptr(5), Step: int64Ptr(1)}},
			models.Field{ID: "f4", Key: "price", Label: "Price", Kind: "money", Constraints: &models.Constraints{MinDecimal: "0", MaxDecimal: "999999.99", Scale: intPtr(2), Currencies: []string{"USD", "EUR"}}},
			models.Field{ID: "f5", Key: "weight", Label: "Weight", Kind: "decimal", Constraints: &models.Constraints{MinDecimal: "0.001", Scale: intPtr(3)}},
			models.Field{ID: "f6", Key: "contact", Label: "Contact", Kind: "email", Unique: true},
			models.Field{ID: "f7", Key: "website", Label: "Website", Kind: "url", Constraints: &models.Constraints{AllowedSchemes: []string{"https"}}},
		),
	}
	for i, pt := range valid {
		if err := validate(pt); err != nil {
			t.Fatalf("valid case %d failed: %v", i, err)
		}
	}
	invalid := []models.PostType{
		base(models.Field{ID: "f1", Key: "title", Label: "Title", Kind: "text", Constraints: &models.Constraints{Pattern: `[invalid`}}),
		base(models.Field{ID: "f1", Key: "title", Label: "Title", Kind: "text", Constraints: &models.Constraints{MinLength: intPtr(10), MaxLength: intPtr(5)}}),
		base(models.Field{ID: "f1", Key: "rating", Label: "Rating", Kind: "integer", Constraints: &models.Constraints{Min: int64Ptr(5), Max: int64Ptr(1)}}),
		base(models.Field{ID: "f1", Key: "rating", Label: "Rating", Kind: "integer", Constraints: &models.Constraints{Step: int64Ptr(0)}}),
		base(models.Field{ID: "f1", Key: "price", Label: "Price", Kind: "money", Constraints: &models.Constraints{MinDecimal: "bad"}}),
		base(models.Field{ID: "f1", Key: "price", Label: "Price", Kind: "money", Constraints: &models.Constraints{Currencies: []string{"usd"}}}),
		base(models.Field{ID: "f1", Key: "price", Label: "Price", Kind: "money", Constraints: &models.Constraints{Scale: intPtr(7)}}),
		base(models.Field{ID: "f1", Key: "website", Label: "Website", Kind: "url", Constraints: &models.Constraints{AllowedSchemes: []string{"javascript"}}}),
		base(models.Field{ID: "f1", Key: "slug", Label: "Slug", Kind: "slug", Constraints: &models.Constraints{SourceKey: "missing"}}),
		base(models.Field{ID: "f1", Key: "active", Label: "Active", Kind: "boolean", Unique: true}),
	}
	for i, pt := range invalid {
		if err := validate(pt); err == nil {
			t.Errorf("invalid case %d unexpectedly passed", i)
		}
	}

	// Choice options cannot be removed after activation.
	choiceBase := models.PostType{
		Key: "articles", Kind: "collection",
		Fields: []models.Field{{
			ID: "f1", Key: "category", Label: "Category", Kind: "select",
			Constraints: &models.Constraints{Options: []models.FieldOption{{Key: "news", Label: "News"}, {Key: "guides", Label: "Guides"}}},
		}},
	}
	choiceAdd := models.PostType{
		Key: "articles", Kind: "collection",
		Fields: []models.Field{{
			ID: "f1", Key: "category", Label: "Category", Kind: "select",
			Constraints: &models.Constraints{Options: []models.FieldOption{{Key: "news", Label: "Latest News"}, {Key: "guides", Label: "Guides"}, {Key: "updates", Label: "Updates"}}},
		}},
	}
	choiceRemove := models.PostType{
		Key: "articles", Kind: "collection",
		Fields: []models.Field{{
			ID: "f1", Key: "category", Label: "Category", Kind: "select",
			Constraints: &models.Constraints{Options: []models.FieldOption{{Key: "news", Label: "News"}}},
		}},
	}
	if err := compatible(choiceBase, choiceAdd); err != nil {
		t.Fatalf("adding/renaming choice option should be compatible, got %v", err)
	}
	if err := compatible(choiceBase, choiceRemove); err == nil {
		t.Fatal("removing active choice option key should fail compatibility")
	}
}
