package taxonomies

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var (
	keyPattern      = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	slugStripRegexp = regexp.MustCompile(`[^a-z0-9-]+`)
)

type taxonomyRow struct {
	ID            string `db:"id"`
	Key           string `db:"key"`
	Singular      string `db:"singular"`
	Plural        string `db:"plural"`
	Hierarchical  bool   `db:"hierarchical"`
	RouteBase     string `db:"route_base"`
	PostTypesJSON string `db:"post_types_json"`
}

type termRow struct {
	ID          string `db:"id"`
	TaxonomyID  string `db:"taxonomy_id"`
	ParentID    string `db:"parent_id"`
	Name        string `db:"name"`
	Slug        string `db:"slug"`
	Description string `db:"description"`
	SortOrder   int    `db:"sort_order"`
}

type docTermRow struct {
	ID         string `db:"id"`
	DocumentID string `db:"document_id"`
	TaxonomyID string `db:"taxonomy_id"`
	TermID     string `db:"term_id"`
	SortOrder  int    `db:"sort_order"`
}

type CreateTaxonomyInput struct {
	Key          string
	Singular     string
	Plural       string
	Hierarchical bool
	RouteBase    string
	PostTypes    []string
}

type CreateTermInput struct {
	ParentID    string
	Name        string
	Slug        string
	Description string
}

func slugify(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	lower = strings.ReplaceAll(lower, "_", "-")
	lower = strings.ReplaceAll(lower, " ", "-")
	lower = slugStripRegexp.ReplaceAllString(lower, "-")
	for strings.Contains(lower, "--") {
		lower = strings.ReplaceAll(lower, "--", "-")
	}
	return strings.Trim(lower, "-")
}

func parsePostTypes(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func List(ctx context.Context) ([]models.TaxonomyWithTerms, error) {
	rows, err := db.Table("taxonomies").
		Select("id", "key", "singular", "plural", "hierarchical", "route_base", "post_types_json").
		OrderBy("plural").
		Get[taxonomyRow](ctx)
	if err != nil {
		return nil, err
	}
	terms, err := db.Table("terms").
		Select("id", "taxonomy_id", "parent_id", "name", "slug", "description", "sort_order").
		OrderBy("sort_order").OrderBy("name").
		Get[termRow](ctx)
	if err != nil {
		return nil, err
	}
	edges, err := db.Table("document_terms").
		Select("id", "document_id", "taxonomy_id", "term_id", "sort_order").
		Get[docTermRow](ctx)
	if err != nil {
		return nil, err
	}

	usage := map[string]int{}
	for _, edge := range edges {
		usage[edge.TermID]++
	}
	termsByTax := map[string][]models.Term{}
	for _, t := range terms {
		termsByTax[t.TaxonomyID] = append(termsByTax[t.TaxonomyID], models.Term{
			ID:          t.ID,
			TaxonomyID:  t.TaxonomyID,
			ParentID:    t.ParentID,
			Name:        t.Name,
			Slug:        t.Slug,
			Description: t.Description,
			SortOrder:   t.SortOrder,
			UsageCount:  usage[t.ID],
		})
	}

	result := make([]models.TaxonomyWithTerms, 0, len(rows))
	for _, row := range rows {
		taxTerms := termsByTax[row.ID]
		if taxTerms == nil {
			taxTerms = []models.Term{}
		}
		result = append(result, models.TaxonomyWithTerms{
			Taxonomy: models.Taxonomy{
				ID:           row.ID,
				Key:          row.Key,
				Singular:     row.Singular,
				Plural:       row.Plural,
				Hierarchical: row.Hierarchical,
				RouteBase:    row.RouteBase,
				PostTypes:    parsePostTypes(row.PostTypesJSON),
				TermCount:    len(taxTerms),
			},
			Terms: taxTerms,
		})
	}
	return result, nil
}

func ListForPostType(ctx context.Context, postTypeKey string) ([]models.TaxonomyWithTerms, error) {
	all, err := List(ctx)
	if err != nil {
		return nil, err
	}
	filtered := make([]models.TaxonomyWithTerms, 0, len(all))
	for _, tax := range all {
		if len(tax.PostTypes) == 0 {
			filtered = append(filtered, tax)
			continue
		}
		for _, allowed := range tax.PostTypes {
			if allowed == postTypeKey {
				filtered = append(filtered, tax)
				break
			}
		}
	}
	return filtered, nil
}

func CreateTaxonomy(ctx context.Context, in CreateTaxonomyInput) (models.Taxonomy, error) {
	key := strings.ToLower(strings.TrimSpace(in.Key))
	singular := strings.TrimSpace(in.Singular)
	plural := strings.TrimSpace(in.Plural)
	if key == "" {
		key = strings.ReplaceAll(slugify(plural), "-", "_")
	}
	if !keyPattern.MatchString(key) {
		return models.Taxonomy{}, &models.ValidationError{
			Message: "Check the taxonomy fields.",
			Fields:  map[string][]string{"key": {"Use lowercase letters, numbers, hyphens, or underscores starting with a letter."}},
		}
	}
	if singular == "" || plural == "" {
		return models.Taxonomy{}, &models.ValidationError{
			Message: "Singular and plural labels are required.",
			Fields:  map[string][]string{"singular": {"Enter singular and plural labels."}},
		}
	}
	exists, err := db.Table("taxonomies").WhereEq("key", key).Exists(ctx)
	if err != nil {
		return models.Taxonomy{}, err
	}
	if exists {
		return models.Taxonomy{}, &models.ValidationError{
			Message: "A taxonomy with that key already exists.",
			Fields:  map[string][]string{"key": {"A taxonomy with this key already exists."}},
		}
	}

	routeBase := slugify(in.RouteBase)
	if routeBase == "" {
		routeBase = slugify(key)
	}
	cleanTypes := make([]string, 0, len(in.PostTypes))
	seen := map[string]bool{}
	for _, pt := range in.PostTypes {
		trimmed := strings.TrimSpace(pt)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			cleanTypes = append(cleanTypes, trimmed)
		}
	}
	rawTypes, err := json.Marshal(cleanTypes)
	if err != nil {
		return models.Taxonomy{}, err
	}

	id, err := nanoid.New()
	if err != nil {
		return models.Taxonomy{}, err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("taxonomies").Insert(ctx, db.Values{
		"id":              id,
		"key":             key,
		"singular":        singular,
		"plural":          plural,
		"hierarchical":    in.Hierarchical,
		"route_base":      routeBase,
		"post_types_json": string(rawTypes),
		"created_at":      now,
		"updated_at":      now,
	}); err != nil {
		return models.Taxonomy{}, err
	}

	return models.Taxonomy{
		ID:           id,
		Key:          key,
		Singular:     singular,
		Plural:       plural,
		Hierarchical: in.Hierarchical,
		RouteBase:    routeBase,
		PostTypes:    cleanTypes,
	}, nil
}

func DeleteTaxonomy(ctx context.Context, taxonomyID string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		exists, err := db.Table("taxonomies").WhereEq("id", taxonomyID).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return models.ErrNotFound
		}
		if _, err := db.Table("document_terms").WhereEq("taxonomy_id", taxonomyID).Delete(ctx); err != nil {
			return err
		}
		if _, err := db.Table("terms").WhereEq("taxonomy_id", taxonomyID).Delete(ctx); err != nil {
			return err
		}
		_, err = db.Table("taxonomies").WhereEq("id", taxonomyID).Delete(ctx)
		return err
	})
}

func CreateTerm(ctx context.Context, taxonomyID string, in CreateTermInput) (models.Term, error) {
	tax, err := db.Table("taxonomies").
		Select("id", "key", "singular", "plural", "hierarchical", "route_base", "post_types_json").
		WhereEq("id", taxonomyID).
		First[taxonomyRow](ctx)
	if db.IsNotFound(err) {
		return models.Term{}, models.ErrNotFound
	}
	if err != nil {
		return models.Term{}, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		return models.Term{}, &models.ValidationError{
			Message: "Term name is required.",
			Fields:  map[string][]string{"name": {"Enter a term name."}},
		}
	}
	slug := slugify(in.Slug)
	if slug == "" {
		slug = slugify(name)
	}
	if slug == "" {
		return models.Term{}, &models.ValidationError{
			Message: "Term slug is invalid.",
			Fields:  map[string][]string{"slug": {"Enter a URL-safe slug."}},
		}
	}
	duplicate, err := db.Table("terms").
		WhereEq("taxonomy_id", taxonomyID).
		WhereEq("slug", slug).
		Exists(ctx)
	if err != nil {
		return models.Term{}, err
	}
	if duplicate {
		return models.Term{}, &models.ValidationError{
			Message: "A term with that slug already exists in this taxonomy.",
			Fields:  map[string][]string{"slug": {"Slug must be unique within this taxonomy."}},
		}
	}

	parentID := strings.TrimSpace(in.ParentID)
	if parentID != "" {
		if !tax.Hierarchical {
			return models.Term{}, &models.ValidationError{
				Message: "Flat taxonomies do not support parent terms.",
				Fields:  map[string][]string{"parentId": {"This taxonomy is not hierarchical."}},
			}
		}
		validParent, err := db.Table("terms").
			WhereEq("id", parentID).
			WhereEq("taxonomy_id", taxonomyID).
			Exists(ctx)
		if err != nil {
			return models.Term{}, err
		}
		if !validParent {
			return models.Term{}, &models.ValidationError{
				Message: "Selected parent term was not found in this taxonomy.",
				Fields:  map[string][]string{"parentId": {"Choose a parent term from the same taxonomy."}},
			}
		}
	}

	id, err := nanoid.New()
	if err != nil {
		return models.Term{}, err
	}
	now := date.Now(ctx).UTC()
	desc := strings.TrimSpace(in.Description)
	if err := db.Table("terms").Insert(ctx, db.Values{
		"id":          id,
		"taxonomy_id": taxonomyID,
		"parent_id":   parentID,
		"name":        name,
		"slug":        slug,
		"description": desc,
		"sort_order":  0,
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		return models.Term{}, err
	}

	return models.Term{
		ID:          id,
		TaxonomyID:  taxonomyID,
		ParentID:    parentID,
		Name:        name,
		Slug:        slug,
		Description: desc,
	}, nil
}

func MergeTerm(ctx context.Context, taxonomyID, sourceTermID, targetTermID string) error {
	if sourceTermID == targetTermID {
		return models.ErrInvalid
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		src, err := db.Table("terms").
			Select("id", "taxonomy_id", "parent_id", "name", "slug", "description", "sort_order").
			WhereEq("id", sourceTermID).
			WhereEq("taxonomy_id", taxonomyID).
			First[termRow](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		dst, err := db.Table("terms").
			Select("id", "taxonomy_id", "parent_id", "name", "slug", "description", "sort_order").
			WhereEq("id", targetTermID).
			WhereEq("taxonomy_id", taxonomyID).
			First[termRow](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}

		now := date.Now(ctx).UTC()
		// Prevent reparenting cycle if target is a child of source.
		if dst.ParentID == src.ID {
			if _, err := db.Table("terms").
				WhereEq("id", dst.ID).
				Update(ctx, db.Values{"parent_id": src.ParentID, "updated_at": now}); err != nil {
				return err
			}
		}
		// Reparent remaining children of source to target.
		if _, err := db.Table("terms").
			WhereEq("taxonomy_id", taxonomyID).
			WhereEq("parent_id", src.ID).
			Update(ctx, db.Values{"parent_id": dst.ID, "updated_at": now}); err != nil {
			return err
		}

		srcEdges, err := db.Table("document_terms").
			Select("id", "document_id", "taxonomy_id", "term_id", "sort_order").
			WhereEq("term_id", src.ID).
			Get[docTermRow](ctx)
		if err != nil {
			return err
		}
		for _, edge := range srcEdges {
			hasTarget, err := db.Table("document_terms").
				WhereEq("document_id", edge.DocumentID).
				WhereEq("term_id", dst.ID).
				Exists(ctx)
			if err != nil {
				return err
			}
			if !hasTarget {
				edgeID, err := nanoid.New()
				if err != nil {
					return err
				}
				if err := db.Table("document_terms").Insert(ctx, db.Values{
					"id":          edgeID,
					"document_id": edge.DocumentID,
					"taxonomy_id": taxonomyID,
					"term_id":     dst.ID,
					"sort_order":  edge.SortOrder,
					"created_at":  now,
					"updated_at":  now,
				}); err != nil {
					return err
				}
			}
		}
		if _, err := db.Table("document_terms").WhereEq("term_id", src.ID).Delete(ctx); err != nil {
			return err
		}
		_, err = db.Table("terms").WhereEq("id", src.ID).Delete(ctx)
		return err
	})
}

func DeleteTerm(ctx context.Context, taxonomyID, termID string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		exists, err := db.Table("terms").
			WhereEq("id", termID).
			WhereEq("taxonomy_id", taxonomyID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return models.ErrNotFound
		}
		now := date.Now(ctx).UTC()
		if _, err := db.Table("terms").
			WhereEq("taxonomy_id", taxonomyID).
			WhereEq("parent_id", termID).
			Update(ctx, db.Values{"parent_id": "", "updated_at": now}); err != nil {
			return err
		}
		if _, err := db.Table("document_terms").WhereEq("term_id", termID).Delete(ctx); err != nil {
			return err
		}
		_, err = db.Table("terms").WhereEq("id", termID).Delete(ctx)
		return err
	})
}

func DocumentTermIDs(ctx context.Context, documentID string) ([]string, error) {
	edges, err := db.Table("document_terms").
		Select("id", "document_id", "taxonomy_id", "term_id", "sort_order").
		WhereEq("document_id", documentID).
		OrderBy("sort_order").
		Get[docTermRow](ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(edges))
	for _, edge := range edges {
		ids = append(ids, edge.TermID)
	}
	return ids, nil
}

func SetDocumentTerms(ctx context.Context, documentID string, termIDs []string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("document_terms").WhereEq("document_id", documentID).Delete(ctx); err != nil {
			return err
		}
		if len(termIDs) == 0 {
			return nil
		}
		terms, err := db.Table("terms").
			Select("id", "taxonomy_id", "parent_id", "name", "slug", "description", "sort_order").
			Get[termRow](ctx)
		if err != nil {
			return err
		}
		byID := make(map[string]termRow, len(terms))
		for _, t := range terms {
			byID[t.ID] = t
		}

		now := date.Now(ctx).UTC()
		seen := map[string]bool{}
		for idx, rawID := range termIDs {
			termID := strings.TrimSpace(rawID)
			if termID == "" || seen[termID] {
				continue
			}
			term, ok := byID[termID]
			if !ok {
				return &models.ValidationError{
					Message: "One or more selected terms do not exist.",
					Fields:  map[string][]string{"termIds": {"Unknown term selected."}},
				}
			}
			seen[termID] = true
			edgeID, err := nanoid.New()
			if err != nil {
				return err
			}
			if err := db.Table("document_terms").Insert(ctx, db.Values{
				"id":          edgeID,
				"document_id": documentID,
				"taxonomy_id": term.TaxonomyID,
				"term_id":     term.ID,
				"sort_order":  idx,
				"created_at":  now,
				"updated_at":  now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
