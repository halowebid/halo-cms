package wpmigrations

import (
	"slices"

	"github.com/halowebid/halo-cms/models"
)

func checkTranslationDestination(entry models.Entry) error {
	if entry.DraftID != "" || entry.PublishedID != "" {
		return invalid("Translation locale already has a draft or published revision. Review its ownership before importing.")
	}
	return nil
}

func translationSafety(post NormalizedPost, posts []NormalizedPost, rule TypeMappingRule, target models.PostType, existing map[string]migratedRecordRow) []string {
	if post.TranslationOf == "" {
		return nil
	}
	var parent *NormalizedPost
	for i := range posts {
		if posts[i].ID == post.TranslationOf {
			parent = &posts[i]
			break
		}
	}
	if parent == nil {
		return []string{"Translation base is missing."}
	}
	if len(rule.IncludeStatuses) > 0 && !slices.Contains(rule.IncludeStatuses, parent.Status) {
		return []string{"Translation base is excluded by the status filter."}
	}
	base := existing[recordKey(post.Type, parent.ID, target.DefaultLocale)]
	member := existing[recordKey(post.Type, post.ID, post.Locale)]
	if member.DocumentID != "" && (base.DocumentID == "" || member.DocumentID != base.DocumentID) {
		return []string{"Translation member already belongs to a different document."}
	}
	if base.DocumentID != "" {
		for _, record := range existing {
			if record.DocumentID == base.DocumentID && record.Locale == post.Locale && (record.SourceType != post.Type || record.SourceID != post.ID) {
				return []string{"Translation locale is already owned by another source member."}
			}
		}
	}
	return nil
}
