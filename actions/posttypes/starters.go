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
}

func Starters() ([]Starter, error) {
	starters := []Starter{
		{Key: "blog_post", Name: "Blog post", Description: "Write posts with a title, body, and optional summary.", Definition: models.PostType{
			Label: "Blog post", Plural: "Blog posts", Key: "blog_posts", Kind: "collection", Fields: []models.Field{
				{Key: "title", Label: "Title", Kind: "text", Required: true},
				{Key: "body", Label: "Body", Kind: "textarea", Required: true},
				{Key: "summary", Label: "Summary", Kind: "textarea"},
			},
		}},
		{Key: "faq", Name: "FAQ", Description: "Answer common questions.", Definition: models.PostType{
			Label: "FAQ", Plural: "FAQs", Key: "faqs", Kind: "collection", Fields: []models.Field{
				{Key: "question", Label: "Question", Kind: "text", Required: true},
				{Key: "answer", Label: "Answer", Kind: "textarea", Required: true},
			},
		}},
	}
	for _, starter := range starters {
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
