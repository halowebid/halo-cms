package entries

import (
	"context"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

func TrashTranslation(ctx context.Context, scope models.AccessScope, typeID, docID string, input PublicationInput) error {
	if !scope.CanPublishContent {
		return models.ErrForbidden
	}
	return changeTranslationTrash(ctx, scope, typeID, docID, input, true)
}

func RestoreTranslation(ctx context.Context, scope models.AccessScope, typeID, docID string, input PublicationInput) error {
	return changeTranslationTrash(ctx, scope, typeID, docID, input, false)
}

func changeTranslationTrash(ctx context.Context, scope models.AccessScope, typeID, docID string, input PublicationInput, trash bool) error {
	if !scope.CanManageContent {
		return models.ErrForbidden
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		var publishScope models.AccessScope
		action := "update"
		if trash {
			action = "delete"
			var ok bool
			publishScope, ok = scope.ForContentAction(pt.Key, "publish")
			if !ok || !publishScope.CanPublishContent {
				return models.ErrForbidden
			}
		}
		scope, allowed := scope.ForContentAction(pt.Key, action)
		if !allowed {
			return models.ErrForbidden
		}
		locale, isDefault, err := resolveLocale(pt, input.Locale)
		if err != nil {
			return err
		}
		if input.Locale == "" || isDefault && trash {
			return invalid("Select a non-default translation.")
		}
		if input.SchemaRevision == "" || input.SchemaRevision != pt.ActiveID {
			return conflict("The active schema has changed.")
		}
		if err := lockPublicationSchema(ctx, typeID, pt.ActiveID); err != nil {
			return err
		}
		row, err := findDocument(ctx, typeID, docID)
		if err != nil {
			return err
		}
		scope = scope.ForCreator(row.Creator)
		publishScope = publishScope.ForCreator(row.Creator)
		if publishScope.CanPublishContent && !publishScope.CanAccessLocale(pt.Key, locale) {
			return models.ErrForbidden
		}
		if !scope.CanAccessLocale(pt.Key, locale) {
			return models.ErrForbidden
		}
		for _, field := range pt.Fields {
			if field.Localized && !scope.CanEditFieldInLocale(pt.Key, field.Key, locale) {
				return models.ErrForbidden
			}
		}
		if (scope.OwnContentOnly || publishScope.OwnContentOnly) && row.Creator != scope.Actor {
			return models.ErrNotFound
		}
		if row.Status != "draft" {
			return conflict("Restore the document first.")
		}
		v, err := findVariant(ctx, docID, locale)
		if err != nil {
			return err
		}
		if input.ExpectedPublished != v.PublishedID {
			return conflict("The published revision has changed.")
		}
		// Only the draft pointer moves back on restore. Publication requires a separate action.
		from, to := v.DraftID, v.TrashedDraftID
		if !trash {
			from, to = to, from
		}
		if from == "" || to != "" || from != input.ExpectedDraft {
			return conflict("The translation has changed. Reload it and try again.")
		}
		update := db.Values{"version": v.Version + 1, "draft_id": v.TrashedDraftID, "trashed_draft_id": v.DraftID}
		if trash {
			update["published_id"] = ""
			update["shared_published_id"] = ""
			update["published_at"] = nil
		}
		count, err := db.Table("document_variants").
			WhereEq("id", v.ID).
			WhereEq("version", v.Version).
			WhereEq("draft_id", v.DraftID).
			WhereEq("published_id", v.PublishedID).
			WhereEq("trashed_draft_id", v.TrashedDraftID).
			Update(ctx, update)
		if err != nil {
			return err
		}
		if count != 1 {
			return conflict("The translation has changed. Reload it and try again.")
		}
		return nil
	})
}
