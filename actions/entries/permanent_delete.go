package entries

import (
	"context"
	"strings"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

// PermanentDelete permanently purges an already-trashed document and its dependent records (D18).
// It is a separate privileged action (FullAdmin only) distinct from reversible trash/restore and unpublish.
func PermanentDelete(ctx context.Context, scope models.AccessScope, typeID, docID, confirmID string) error {
	if !scope.FullAdmin {
		return models.ErrForbidden
	}
	if strings.TrimSpace(confirmID) != docID {
		return &models.ValidationError{
			Message: "Confirm permanent deletion with the exact document ID.",
			Fields:  map[string][]string{"confirmId": {"Enter the exact document ID to confirm permanent deletion."}},
		}
	}

	var docTitle string
	err := db.Transaction(ctx, func(ctx context.Context) error {
		doc, err := db.Table("documents").
			Select("id", "type_id", "title", "status").
			WhereEq("id", docID).
			WhereEq("type_id", typeID).
			First[struct {
			ID     string `db:"id"`
			TypeID string `db:"type_id"`
			Title  string `db:"title"`
			Status string `db:"status"`
		}](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if doc.Status != "in_trash" {
			return &models.ValidationError{
				Message: "Move the entry to trash before permanently deleting it.",
				Fields:  map[string][]string{"status": {"Only trashed entries can be permanently deleted."}},
			}
		}
		docTitle = doc.Title

		variants, err := db.Table("document_variants").
			Select("id", "published_id").
			WhereEq("document_id", docID).
			Get[struct {
			ID          string `db:"id"`
			PublishedID string `db:"published_id"`
		}](ctx)
		if err != nil {
			return err
		}
		variantIDs := make([]string, 0, len(variants))
		for _, v := range variants {
			if v.PublishedID != "" {
				return &models.ValidationError{
					Message: "Unpublish all live variants before permanent deletion.",
					Fields:  map[string][]string{"status": {"Document still has a published variant."}},
				}
			}
			variantIDs = append(variantIDs, v.ID)
		}

		for _, tbl := range []string{
			"editorial_reviews",
			"editorial_comments",
			"editorial_suggestions",
			"editorial_collab_sessions",
			"editorial_release_items",
			"entry_operations",
			"field_unique_claims",
		} {
			if _, err := db.Table(tbl).WhereEq("document_id", docID).Delete(ctx); err != nil {
				return err
			}
		}
		if _, err := db.Table("revision_references").WhereEq("source_document_id", docID).Delete(ctx); err != nil {
			return err
		}
		if _, err := db.Table("revision_references").WhereEq("target_document_id", docID).Delete(ctx); err != nil {
			return err
		}
		if _, err := db.Table("revision_media_references").WhereEq("source_document_id", docID).Delete(ctx); err != nil {
			return err
		}
		if len(variantIDs) > 0 {
			revs, err := db.Table("content_revisions").Select("id").WhereIn("variant_id", variantIDs).Get[struct {
				ID string `db:"id"`
			}](ctx)
			if err != nil {
				return err
			}
			revIDs := make([]string, 0, len(revs))
			for _, r := range revs {
				revIDs = append(revIDs, r.ID)
			}
			if len(revIDs) > 0 {
				if _, err := db.Table("term_assignments").WhereIn("revision_id", revIDs).Delete(ctx); err != nil {
					return err
				}
			}
			if _, err := db.Table("content_revisions").WhereIn("variant_id", variantIDs).Delete(ctx); err != nil {
				return err
			}
		}
		if _, err := db.Table("document_variants").WhereEq("document_id", docID).Delete(ctx); err != nil {
			return err
		}
		_, err = db.Table("documents").WhereEq("id", docID).Delete(ctx)
		return err
	})
	if err != nil {
		return err
	}
	_, _ = auditactions.Record(ctx, "entry.permanent_delete", scope.Actor, "document", docID, map[string]any{
		"typeId": typeID,
		"title":  docTitle,
	})
	return nil
}
