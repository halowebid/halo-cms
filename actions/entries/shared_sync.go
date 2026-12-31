package entries

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

// targetHasLocaleVariant reports whether targetDocID has a variant in locale
// (published when requirePublished is true, otherwise draft).
func targetHasLocaleVariant(ctx context.Context, targetDocID, locale string, requirePublished bool) (bool, error) {
	v, err := db.Table("document_variants").
		Select("draft_id", "published_id").
		WhereEq("document_id", targetDocID).
		WhereEq("locale", locale).
		First[struct {
		DraftID     string `db:"draft_id"`
		PublishedID string `db:"published_id"`
	}](ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if requirePublished {
		return v.PublishedID != "", nil
	}
	return v.DraftID != "", nil
}

func relationResolvedInLocale(ctx context.Context, field models.Field, raw json.RawMessage, locale string, requirePublished bool, targetLocalesCache map[string][]string) (bool, error) {
	if field.Kind != "relation" || field.Constraints == nil || field.Constraints.TargetTypeKey == "" || locale == "" {
		return true, nil
	}
	targetKey := field.Constraints.TargetTypeKey
	targetLocales, cached := targetLocalesCache[targetKey]
	if !cached {
		allTypes, err := posttypes.List(ctx)
		if err != nil {
			return true, err
		}
		for _, t := range allTypes {
			if t.Key == targetKey {
				targetLocales = t.Locales
				break
			}
		}
		targetLocalesCache[targetKey] = targetLocales
	}
	// Non-localized target types (or targets not supporting this locale) are always resolved.
	if len(targetLocales) == 0 || !slices.Contains(targetLocales, locale) {
		return true, nil
	}
	ids, err := relationIDs(field, raw)
	if err != nil || len(ids) == 0 {
		return true, nil
	}
	for _, targetID := range ids {
		ok, err := targetHasLocaleVariant(ctx, targetID, locale, requirePublished)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

// ResolveSharedValuesForLocale synchronizes shared attributes from newShared into a non-default
// locale while skipping any shared relation whose target lacks a variant in that locale,
// preserving the prior resolved link from fallbackShared or ancestor revisions (D10).
func ResolveSharedValuesForLocale(
	ctx context.Context,
	pt models.PostType,
	locale string,
	defVariantID string,
	newShared map[string]json.RawMessage,
	fallbackShared map[string]json.RawMessage,
	requirePublished bool,
) (map[string]json.RawMessage, error) {
	resolved := make(map[string]json.RawMessage, len(newShared))
	targetLocalesCache := map[string][]string{}
	var ancestorPayloads []map[string]json.RawMessage
	ancestorsLoaded := false

	loadAncestors := func() error {
		if ancestorsLoaded || defVariantID == "" {
			return nil
		}
		ancestorsLoaded = true
		rows, err := db.Table("content_revisions").
			Select("payload").
			WhereEq("variant_id", defVariantID).
			OrderByDesc("created_at").OrderByDesc("id").
			Limit(20).
			Get[struct {
			Payload string `db:"payload"`
		}](ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			m := map[string]json.RawMessage{}
			if json.Unmarshal([]byte(r.Payload), &m) == nil {
				ancestorPayloads = append(ancestorPayloads, m)
			}
		}
		return nil
	}

	for _, field := range pt.Fields {
		if field.Localized {
			continue
		}
		raw, hasNew := newShared[field.ID]
		if !hasNew {
			continue
		}
		ok, err := relationResolvedInLocale(ctx, field, raw, locale, requirePublished, targetLocalesCache)
		if err != nil {
			return nil, err
		}
		if ok {
			resolved[field.ID] = raw
			continue
		}
		// Unresolved shared relation in this locale: if a prior resolved link exists in
		// fallbackShared or an ancestor revision, skip syncing the unresolved update so the
		// existing link is preserved rather than overwritten or emptied (D10). If no prior
		// locale-resolved value exists yet, retain the shared value rather than emptying it.
		if fbRaw, hasFB := fallbackShared[field.ID]; hasFB {
			fbOK, fbErr := relationResolvedInLocale(ctx, field, fbRaw, locale, requirePublished, targetLocalesCache)
			if fbErr == nil && fbOK {
				resolved[field.ID] = fbRaw
				continue
			}
		}
		if err := loadAncestors(); err != nil {
			return nil, err
		}
		preserved := false
		for _, anc := range ancestorPayloads {
			if ancRaw, hasAnc := anc[field.ID]; hasAnc {
				ancOK, ancErr := relationResolvedInLocale(ctx, field, ancRaw, locale, requirePublished, targetLocalesCache)
				if ancErr == nil && ancOK {
					resolved[field.ID] = ancRaw
					preserved = true
					break
				}
			}
		}
		if !preserved {
			resolved[field.ID] = raw
		}
	}
	return resolved, nil
}
