package entries

import (
	"context"
	"github.com/halowebid/halo-cms/models"
)

func BulkMatches(ctx context.Context, scope models.AccessScope, pt models.PostType, search, status string) (map[string]int64, bool, error) {
	_, canDelete := scope.ForContentAction(pt.Key, "delete")
	_, canPublish := scope.ForContentAction(pt.Key, "publish")
	if !canDelete && !(canPublish && scope.CanPublishContent) {
		return nil, false, nil
	}
	scope, allowed := scope.ForContentAction(pt.Key, "read")
	if !allowed {
		return nil, false, models.ErrForbidden
	}
	matches := make(map[string]int64)
	q := matchingDocuments(scope, pt, search, status)
	locale := defaultLocaleFor(pt)
	if q == nil || !scope.CanAccessLocale(pt.Key, locale) {
		return matches, false, nil
	}
	if !scope.ForOtherCreators().CanAccessLocale(pt.Key, locale) {
		q = q.WhereEq("documents.creator", scope.Actor)
	}
	rows, err := q.Join("document_variants", "document_variants.document_id", "=", "documents.id").WhereEq("document_variants.locale", locale).Select("document_variants.document_id", "document_variants.version").Limit(101).Get[struct {
		ID      string `db:"document_id"`
		Version int64  `db:"version"`
	}](ctx)
	if err != nil {
		return nil, false, err
	}
	if len(rows) > 100 {
		return nil, true, nil
	}
	for _, row := range rows {
		matches[row.ID] = row.Version
	}
	return matches, false, nil
}
