package posttypes

import (
	"fmt"

	"github.com/halowebid/halo-cms/models"
)

type Starter struct {
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Definition  models.PostType `json:"definition"`
	Companions  []Companion     `json:"companions"`
}

type Companion struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Plural string `json:"plural"`
}

func Starters() ([]Starter, error) {
	intPtr := func(v int) *int { return &v }
	int64Ptr := func(v int64) *int64 { return &v }
	starters := []Starter{
		{Key: "blog_post", Name: "Blog post", Description: "Write posts with a title, body, and optional summary.", Companions: []Companion{{Key: "tags", Label: "Tag", Plural: "Tags"}, {Key: "categories", Label: "Category", Plural: "Categories"}}, Definition: models.PostType{
			Label: "Blog post", Plural: "Blog posts", Key: "blog_posts", Kind: "collection", Fields: []models.Field{
				{Key: "title", Label: "Title", Kind: "text", Required: true},
				{Key: "body", Label: "Body", Kind: "richtext", Constraints: &models.Constraints{EditorPreset: "article"}, Required: true},
				{Key: "summary", Label: "Summary", Kind: "richtext", Help: "Add a short introduction for listings.", Constraints: &models.Constraints{EditorPreset: "compact"}},
				{Key: "published_at", Label: "Publication date", Kind: "datetime", Help: "Record when the post was published."},
				{Key: "tags", Label: "Tags", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "tags", Cardinality: "many", InverseKey: "blog_posts", InverseCardinality: "many"}},
				{Key: "categories", Label: "Categories", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "categories", Cardinality: "many", InverseKey: "blog_posts", InverseCardinality: "many"}},
				{Key: "related_posts", Label: "Related posts", Kind: "relation", Help: "Select related blog posts.", Constraints: &models.Constraints{TargetTypeKey: "blog_posts", Cardinality: "many", InverseKey: "linked_from", InverseCardinality: "many"}},
			},
		}},
		{Key: "shop_product", Name: "Shop product", Description: "Catalog items with an exact nonnegative price and optional SKU.", Companions: []Companion{{Key: "product_categories", Label: "Product category", Plural: "Product categories"}}, Definition: models.PostType{
			Label: "Shop product", Plural: "Shop products", Key: "shop_products", Kind: "collection", Fields: []models.Field{
				{Key: "name", Label: "Product name", Kind: "text", Required: true},
				{Key: "description", Label: "Description", Kind: "richtext", Constraints: &models.Constraints{EditorPreset: "article"}, Required: true},
				{Key: "price", Label: "Price", Kind: "money", Required: true, Constraints: &models.Constraints{MinDecimal: "0", Scale: intPtr(2)}},
				{Key: "sku", Label: "SKU", Kind: "text", Help: "Stored as text to keep leading zeros.", Constraints: &models.Constraints{MaxLength: intPtr(100)}},
				{Key: "product_url", Label: "Product URL", Kind: "url", Help: "Link to more product details.", Constraints: &models.Constraints{AllowedSchemes: []string{"https"}}},
				{Key: "product_categories", Label: "Product categories", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "product_categories", Cardinality: "many", InverseKey: "shop_products", InverseCardinality: "many"}},
				{Key: "related_products", Label: "Related products", Kind: "relation", Help: "Select related products.", Constraints: &models.Constraints{TargetTypeKey: "shop_products", Cardinality: "many", InverseKey: "linked_from", InverseCardinality: "many"}},
			},
		}},
		{Key: "review", Name: "Review", Description: "Staff-authored reviews with a 1 to 5 rating and optional item link.", Companions: []Companion{{Key: "review_categories", Label: "Review category", Plural: "Review categories"}}, Definition: models.PostType{
			Label: "Review", Plural: "Reviews", Key: "reviews", Kind: "collection", Fields: []models.Field{
				{Key: "title", Label: "Title", Kind: "text", Required: true},
				{Key: "reviewed_item_name", Label: "Reviewed item name", Kind: "text", Required: true},
				{Key: "reviewer_display_name", Label: "Reviewer display name", Kind: "text", Required: true},
				{Key: "rating", Label: "Rating", Kind: "integer", Required: true, Constraints: &models.Constraints{Min: int64Ptr(1), Max: int64Ptr(5), Step: int64Ptr(1)}},
				{Key: "review_text", Label: "Review text", Kind: "richtext", Constraints: &models.Constraints{EditorPreset: "article"}, Required: true},
				{Key: "reviewed_item_url", Label: "Reviewed item URL", Kind: "url", Help: "Link to the reviewed item."},
				{Key: "reviewed_at", Label: "Review date", Kind: "date", Help: "Record the date of the review."},
				{Key: "review_categories", Label: "Review categories", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "review_categories", Cardinality: "many", InverseKey: "reviews", InverseCardinality: "many"}},
				{Key: "related_reviews", Label: "Related reviews", Kind: "relation", Help: "Select reviews of related items.", Constraints: &models.Constraints{TargetTypeKey: "reviews", Cardinality: "many", InverseKey: "linked_from", InverseCardinality: "many"}},
			},
		}},
		{Key: "faq", Name: "FAQ", Description: "Answer common questions.", Companions: []Companion{{Key: "faq_categories", Label: "FAQ category", Plural: "FAQ categories"}}, Definition: models.PostType{
			Label: "FAQ", Plural: "FAQs", Key: "faqs", Kind: "collection", Fields: []models.Field{
				{Key: "question", Label: "Question", Kind: "text", Required: true},
				{Key: "answer", Label: "Answer", Kind: "richtext", Constraints: &models.Constraints{EditorPreset: "article"}, Required: true},
				{Key: "reference_url", Label: "Reference URL", Kind: "url", Help: "Link to a source with more details.", Constraints: &models.Constraints{AllowedSchemes: []string{"https"}}},
				{Key: "faq_categories", Label: "FAQ categories", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "faq_categories", Cardinality: "many", InverseKey: "faqs", InverseCardinality: "many"}},
				{Key: "related_questions", Label: "Related questions", Kind: "relation", Help: "Select other questions that may help.", Constraints: &models.Constraints{TargetTypeKey: "faqs", Cardinality: "many", InverseKey: "linked_from", InverseCardinality: "many"}},
			},
		}},
		{Key: "event", Name: "Event", Description: "Schedule events with timezone-aware start and end times.", Companions: []Companion{{Key: "venues", Label: "Venue", Plural: "Venues"}}, Definition: models.PostType{
			Label: "Event", Plural: "Events", Key: "events", Kind: "collection", Fields: []models.Field{
				{Key: "name", Label: "Event name", Kind: "text", Required: true},
				{Key: "starts_at", Label: "Start date and time", Kind: "datetime", Required: true},
				{Key: "venue_name", Label: "Venue name", Kind: "text", Required: true},
				{Key: "description", Label: "Description", Kind: "richtext", Constraints: &models.Constraints{EditorPreset: "article"}},
				{Key: "ends_at", Label: "End date and time", Kind: "datetime", Constraints: &models.Constraints{NotBeforeField: "starts_at"}},
				{Key: "event_url", Label: "Event URL", Kind: "url", Help: "Link to event details or registration."},
				{Key: "capacity", Label: "Capacity", Kind: "integer", Help: "Enter the maximum number of attendees.", Constraints: &models.Constraints{Min: int64Ptr(0), Step: int64Ptr(1)}},
				{Key: "venues", Label: "Venues", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "venues", Cardinality: "many", InverseKey: "events", InverseCardinality: "many"}},
				{Key: "related_events", Label: "Related events", Kind: "relation", Help: "Select related events.", Constraints: &models.Constraints{TargetTypeKey: "events", Cardinality: "many", InverseKey: "linked_from", InverseCardinality: "many"}},
			},
		}},
	}
	for i := range starters {
		starter := &starters[i]
		starter.Definition.Fields = append(starter.Definition.Fields,
			models.Field{Key: "seo_title", Label: "SEO title", Kind: "text", Tab: "SEO", Help: "Leave blank to use the entry title."},
			models.Field{Key: "seo_description", Label: "SEO description", Kind: "text", Tab: "SEO", Help: "Write a short summary for search results and link previews."},
		)
		definition := starter.Definition
		definition.Fields = append([]models.Field(nil), definition.Fields...)
		for i := range definition.Fields {
			definition.Fields[i].ID = fmt.Sprintf("starter-field-%d", i)
		}
		if err := validate(definition); err != nil {
			return nil, fmt.Errorf("invalid starter %q: %w", starter.Key, err)
		}
	}
	return starters, nil
}
