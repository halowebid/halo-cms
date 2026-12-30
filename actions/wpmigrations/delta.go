package wpmigrations

import (
	"cmp"
	"reflect"
	"slices"
)

type DeltaPost struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type SnapshotDeltaReport struct {
	PostsAdded             []DeltaPost `json:"postsAdded,omitempty"`
	PostsMissing           []DeltaPost `json:"postsMissing,omitempty"`
	PostsChanged           []DeltaPost `json:"postsChanged,omitempty"`
	MetadataChanged        []DeltaPost `json:"metadataChanged,omitempty"`
	TermsChanged           []DeltaPost `json:"termsChanged,omitempty"`
	MediaAdded             []int       `json:"mediaAdded,omitempty"`
	MediaMissing           []int       `json:"mediaMissing,omitempty"`
	MediaChanged           []int       `json:"mediaChanged,omitempty"`
	MediaReferencesChanged bool        `json:"mediaReferencesChanged,omitempty"`
	SettingsChanged        []string    `json:"settingsChanged,omitempty"`
}

func SnapshotDelta(before, after NormalizedSnapshot) SnapshotDeltaReport {
	var report SnapshotDeltaReport
	oldPosts := groupDeltaPosts(before.Posts)
	newPosts := groupDeltaPosts(after.Posts)
	for key, posts := range newPosts {
		previous, exists := oldPosts[key]
		if !exists {
			report.PostsAdded = append(report.PostsAdded, key)
			continue
		}
		if !reflect.DeepEqual(previous, posts) {
			report.PostsChanged = append(report.PostsChanged, key)
		}
		oldMeta, newMeta := make([]map[string]any, 0, len(previous)), make([]map[string]any, 0, len(posts))
		oldTerms, newTerms := make([]map[string][]string, 0, len(previous)), make([]map[string][]string, 0, len(posts))
		for _, post := range previous {
			oldMeta = append(oldMeta, post.Meta)
			oldTerms = append(oldTerms, post.Terms)
		}
		for _, post := range posts {
			newMeta = append(newMeta, post.Meta)
			newTerms = append(newTerms, post.Terms)
		}
		if !reflect.DeepEqual(oldMeta, newMeta) {
			report.MetadataChanged = append(report.MetadataChanged, key)
		}
		if !reflect.DeepEqual(oldTerms, newTerms) {
			report.TermsChanged = append(report.TermsChanged, key)
		}
	}
	for key := range oldPosts {
		if _, exists := newPosts[key]; !exists {
			report.PostsMissing = append(report.PostsMissing, key)
		}
	}
	for _, posts := range [][]DeltaPost{report.PostsAdded, report.PostsMissing, report.PostsChanged, report.MetadataChanged, report.TermsChanged} {
		slices.SortFunc(posts, func(a, b DeltaPost) int {
			if a.Type != b.Type {
				return cmp.Compare(a.Type, b.Type)
			}
			return cmp.Compare(a.ID, b.ID)
		})
	}
	oldMedia, newMedia := groupDeltaMedia(before.MediaManifest.Attachments), groupDeltaMedia(after.MediaManifest.Attachments)
	for id, media := range newMedia {
		previous, exists := oldMedia[id]
		if !exists {
			report.MediaAdded = append(report.MediaAdded, id)
		} else if !reflect.DeepEqual(previous, media) {
			report.MediaChanged = append(report.MediaChanged, id)
		}
	}
	for id := range oldMedia {
		if _, exists := newMedia[id]; !exists {
			report.MediaMissing = append(report.MediaMissing, id)
		}
	}
	slices.Sort(report.MediaAdded)
	slices.Sort(report.MediaMissing)
	slices.Sort(report.MediaChanged)
	report.MediaReferencesChanged = !reflect.DeepEqual(before.MediaReferences, after.MediaReferences)
	settings := []struct {
		name    string
		changed bool
	}{
		{"timezone", before.Timezone != after.Timezone}, {"permalinkStructure", before.PermalinkStructure != after.PermalinkStructure},
		{"languages", !reflect.DeepEqual(before.Languages, after.Languages)}, {"plugins", !reflect.DeepEqual(before.Plugins, after.Plugins)},
		{"acfFieldKeys", !reflect.DeepEqual(before.ACFFieldKeys, after.ACFFieldKeys)}, {"taxonomies", !reflect.DeepEqual(before.Taxonomies, after.Taxonomies)},
		{"customTables", !reflect.DeepEqual(before.CustomTables, after.CustomTables)}, {"translationGroups", !reflect.DeepEqual(before.TranslationGroups, after.TranslationGroups)},
	}
	for _, setting := range settings {
		if setting.changed {
			report.SettingsChanged = append(report.SettingsChanged, setting.name)
		}
	}
	slices.Sort(report.SettingsChanged)
	return report
}

func groupDeltaPosts(posts []NormalizedPost) map[DeltaPost][]NormalizedPost {
	grouped := make(map[DeltaPost][]NormalizedPost, len(posts))
	for _, post := range posts {
		key := DeltaPost{Type: post.Type, ID: post.ID}
		grouped[key] = append(grouped[key], post)
	}
	return grouped
}

func groupDeltaMedia(media []MediaAttachment) map[int][]MediaAttachment {
	grouped := make(map[int][]MediaAttachment, len(media))
	for _, attachment := range media {
		grouped[attachment.ID] = append(grouped[attachment.ID], attachment)
	}
	return grouped
}
