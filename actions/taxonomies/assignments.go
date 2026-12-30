package taxonomies

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

type AssignmentInput struct {
	Locale        string
	RevisionID    string
	TermIDs       []string
	PrimaryTermID string
}

type assignmentDocument struct {
	ID      string `db:"id"`
	Creator string `db:"creator"`
	Status  string `db:"status"`
}

type assignmentVariant struct {
	ID          string `db:"id"`
	PublishedID string `db:"published_id"`
}

func AssignTerms(ctx context.Context, scope models.AccessScope, typeID, documentID string, input AssignmentInput) error {
	if !scope.CanPublishContent {
		return models.ErrForbidden
	}
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return err
	}
	if !scope.CanAccessType(pt.Key) {
		return models.ErrForbidden
	}
	if len(input.TermIDs) > 100 || input.RevisionID == "" || (input.PrimaryTermID != "" && !slices.Contains(input.TermIDs, input.PrimaryTermID)) {
		return fmt.Errorf("%w: invalid terms or primary term", models.ErrInvalid)
	}
	seen := map[string]bool{}
	for _, id := range input.TermIDs {
		if id == "" || seen[id] {
			return fmt.Errorf("%w: duplicate or empty term", models.ErrInvalid)
		}
		seen[id] = true
	}
	locale := input.Locale
	if len(pt.Locales) > 0 && locale == "" {
		locale = pt.DefaultLocale
	}
	if (len(pt.Locales) == 0 && locale != "") || (len(pt.Locales) > 0 && !slices.Contains(pt.Locales, locale)) {
		return fmt.Errorf("%w: unsupported locale", models.ErrInvalid)
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		doc, err := db.Table("documents").WhereEq("id", documentID).WhereEq("type_id", typeID).First[assignmentDocument](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if scope.OwnContentOnly && doc.Creator != scope.Actor {
			return models.ErrNotFound
		}
		if doc.Status != "draft" {
			return fmt.Errorf("%w: entry is not public", models.ErrInvalid)
		}
		variant, err := db.Table("document_variants").WhereEq("document_id", documentID).WhereEq("locale", locale).LockForUpdate().First[assignmentVariant](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if variant.PublishedID == "" || variant.PublishedID != input.RevisionID {
			return fmt.Errorf("%w: published revision changed", models.ErrConflict)
		}
		_, err = db.Table("content_revisions").WhereEq("id", input.RevisionID).WhereEq("variant_id", variant.ID).First[struct {
			ID string `db:"id"`
		}](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		for _, id := range input.TermIDs {
			_, err := db.Table("taxonomy_terms").WhereEq("id", id).First[Term](ctx)
			if db.IsNotFound(err) {
				return fmt.Errorf("%w: term not found", models.ErrInvalid)
			}
			if err != nil {
				return err
			}
		}
		if _, err = db.Table("term_assignments").WhereEq("revision_id", input.RevisionID).Delete(ctx); err != nil {
			return err
		}
		for position, id := range input.TermIDs {
			if err = db.Table("term_assignments").Insert(ctx, db.Values{"revision_id": input.RevisionID, "term_id": id, "position": position, "is_primary": id == input.PrimaryTermID}); err != nil {
				return err
			}
		}
		return nil
	})
}

type ArchiveItem struct {
	DocumentID string `json:"documentId"`
	TypeKey    string `json:"typeKey"`
	Title      string `json:"title"`
	Locale     string `json:"locale"`
}

type archiveRow struct {
	DocumentID string `db:"document_id"`
	TypeID     string `db:"type_id"`
	Locale     string `db:"locale"`
	Payload    string `db:"payload"`
}

type Archive struct {
	Term    Term          `json:"term"`
	Count   int           `json:"count"`
	Items   []ArchiveItem `json:"items"`
	Page    int           `json:"page"`
	HasMore bool          `json:"hasMore"`
}

func PublicArchive(ctx context.Context, vocabularyKey, termID, locale string, page int) (Archive, error) {
	vocabulary, err := db.Table("vocabularies").WhereEq("key", vocabularyKey).First[Vocabulary](ctx)
	if db.IsNotFound(err) {
		return Archive{}, models.ErrNotFound
	}
	if err != nil {
		return Archive{}, err
	}
	term, err := db.Table("taxonomy_terms").WhereEq("id", termID).WhereEq("vocabulary_id", vocabulary.ID).First[Term](ctx)
	if db.IsNotFound(err) {
		return Archive{}, models.ErrNotFound
	}
	if err != nil {
		return Archive{}, err
	}
	if page < 1 || page > 100000 {
		return Archive{}, fmt.Errorf("%w: invalid page", models.ErrInvalid)
	}
	rows, err := db.Table("term_assignments").
		Join("content_revisions", "content_revisions.id", "=", "term_assignments.revision_id").
		Join("document_variants", "document_variants.id", "=", "content_revisions.variant_id").
		Join("documents", "documents.id", "=", "document_variants.document_id").
		Join("post_types", "post_types.id", "=", "documents.type_id").
		WhereEq("term_assignments.term_id", termID).WhereEq("documents.status", "draft").
		WhereColumn("document_variants.published_id", "=", "content_revisions.id").
		Select("documents.id as document_id", "documents.type_id", "document_variants.locale", "content_revisions.payload").
		OrderBy("documents.id").OrderBy("document_variants.locale").Get[archiveRow](ctx)
	if err != nil {
		return Archive{}, err
	}
	result := Archive{Term: term, Items: []ArchiveItem{}, Page: page}
	types := map[string]models.PostType{}
	seen := map[string]bool{}
	for _, row := range rows {
		pt, ok := types[row.TypeID]
		if !ok {
			pt, err = posttypes.Get(ctx, row.TypeID, true)
			if err != nil {
				if err == models.ErrNotFound {
					continue
				}
				return Archive{}, err
			}
			types[row.TypeID] = pt
		}
		selectedLocale := locale
		if selectedLocale == "" && len(pt.Locales) > 0 {
			selectedLocale = pt.DefaultLocale
		}
		if row.Locale != selectedLocale || seen[row.DocumentID] {
			continue
		}
		var values map[string]json.RawMessage
		if err := json.Unmarshal([]byte(row.Payload), &values); err != nil {
			return Archive{}, err
		}
		title, fallback := "", ""
		for _, field := range pt.Fields {
			if field.Kind != "text" && field.Kind != "slug" && field.Kind != "email" {
				continue
			}
			var value string
			if json.Unmarshal(values[field.ID], &value) != nil || strings.TrimSpace(value) == "" {
				continue
			}
			if field.Key == "title" || field.Key == "name" {
				title = value
				break
			}
			if fallback == "" {
				fallback = value
			}
		}
		if title == "" {
			title = fallback
		}
		if title == "" {
			title = row.DocumentID
		}
		seen[row.DocumentID] = true
		result.Count++
		if result.Count > (page-1)*20 && result.Count <= page*20 {
			result.Items = append(result.Items, ArchiveItem{DocumentID: row.DocumentID, TypeKey: pt.Key, Title: title, Locale: row.Locale})
		}
	}
	result.HasMore = result.Count > page*20
	return result, nil
}
