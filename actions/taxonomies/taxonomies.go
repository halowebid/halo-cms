package taxonomies

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type Vocabulary struct {
	ID       string `db:"id" json:"id"`
	Key      string `db:"key" json:"key"`
	Singular string `db:"singular" json:"singular"`
	Plural   string `db:"plural" json:"plural"`
	MaxDepth int    `db:"max_depth" json:"maxDepth"`
}

type VocabularyInput struct {
	Key      string
	Singular string
	Plural   string
	MaxDepth int
}

type Term struct {
	ID           string `db:"id" json:"id"`
	VocabularyID string `db:"vocabulary_id" json:"vocabularyId"`
	ParentID     string `db:"parent_id" json:"parentId"`
	Name         string `db:"name" json:"name"`
	Slug         string `db:"slug" json:"slug"`
	Depth        int    `db:"depth" json:"depth"`
}

type TermInput struct {
	Name     string
	Slug     string
	ParentID string
}

func CreateVocabulary(ctx context.Context, scope models.AccessScope, input VocabularyInput) (Vocabulary, error) {
	if !scope.FullAdmin {
		return Vocabulary{}, models.ErrForbidden
	}
	key := strings.ToLower(strings.TrimSpace(input.Key))
	singular, plural := strings.TrimSpace(input.Singular), strings.TrimSpace(input.Plural)
	if len(key) > 64 || !slugPattern.MatchString(key) || !validLabel(singular, 120) || !validLabel(plural, 120) || input.MaxDepth < 1 || input.MaxDepth > 32 {
		return Vocabulary{}, fmt.Errorf("%w: invalid vocabulary", models.ErrInvalid)
	}
	id, err := nanoid.New()
	if err != nil {
		return Vocabulary{}, err
	}
	v := Vocabulary{ID: id, Key: key, Singular: singular, Plural: plural, MaxDepth: input.MaxDepth}
	now := date.Now(ctx).UTC()
	err = db.Table("vocabularies").Insert(ctx, db.Values{
		"id": id, "key": key, "singular": singular, "plural": plural,
		"max_depth": input.MaxDepth, "created_at": now, "updated_at": now,
	})
	if db.IsUniqueViolation(err) {
		return Vocabulary{}, fmt.Errorf("%w: vocabulary key already exists", models.ErrConflict)
	}
	if err != nil {
		return Vocabulary{}, err
	}
	return v, nil
}

func ListVocabularies(ctx context.Context, scope models.AccessScope) ([]Vocabulary, error) {
	if !scope.FullAdmin {
		return nil, models.ErrForbidden
	}
	return db.Table("vocabularies").OrderBy("key").Get[Vocabulary](ctx)
}

func CreateTerm(ctx context.Context, scope models.AccessScope, vocabularyID string, input TermInput) (Term, error) {
	if !scope.FullAdmin {
		return Term{}, models.ErrForbidden
	}
	name := strings.TrimSpace(input.Name)
	slug := strings.ToLower(strings.TrimSpace(input.Slug))
	if !validLabel(name, 160) || len(slug) > 120 || !slugPattern.MatchString(slug) {
		return Term{}, fmt.Errorf("%w: invalid term", models.ErrInvalid)
	}
	id, err := nanoid.New()
	if err != nil {
		return Term{}, err
	}
	term := Term{ID: id, VocabularyID: vocabularyID, ParentID: input.ParentID, Name: name, Slug: slug, Depth: 1}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		v, err := db.Table("vocabularies").WhereEq("id", vocabularyID).LockForUpdate().First[Vocabulary](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if input.ParentID != "" {
			parent, err := db.Table("taxonomy_terms").WhereEq("vocabulary_id", vocabularyID).WhereEq("id", input.ParentID).First[Term](ctx)
			if db.IsNotFound(err) {
				return fmt.Errorf("%w: parent is not in this vocabulary", models.ErrInvalid)
			}
			if err != nil {
				return err
			}
			term.Depth = parent.Depth + 1
		}
		if term.Depth > v.MaxDepth {
			return fmt.Errorf("%w: maximum depth exceeded", models.ErrInvalid)
		}
		now := date.Now(ctx).UTC()
		return db.Table("taxonomy_terms").Insert(ctx, db.Values{
			"id": id, "vocabulary_id": vocabularyID, "parent_id": input.ParentID,
			"name": name, "slug": slug, "depth": term.Depth, "created_at": now, "updated_at": now,
		})
	})
	if db.IsUniqueViolation(err) {
		return Term{}, fmt.Errorf("%w: term slug already exists in this branch", models.ErrConflict)
	}
	if err != nil {
		return Term{}, err
	}
	return term, nil
}

func ListTerms(ctx context.Context, scope models.AccessScope, vocabularyID string) ([]Term, error) {
	if !scope.FullAdmin {
		return nil, models.ErrForbidden
	}
	_, err := db.Table("vocabularies").WhereEq("id", vocabularyID).First[Vocabulary](ctx)
	if db.IsNotFound(err) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return db.Table("taxonomy_terms").WhereEq("vocabulary_id", vocabularyID).OrderBy("parent_id").OrderBy("name").OrderBy("id").Get[Term](ctx)
}

func validLabel(label string, max int) bool {
	return label != "" && utf8.ValidString(label) && utf8.RuneCountInString(label) <= max
}
