package wpmigrations

import (
	"fmt"
	"slices"
	"strings"

	"github.com/halowebid/halo-cms/models"
)

type TranslationMember struct {
	PostID   string `json:"postId"`
	Language string `json:"language"`
}

type TranslationGroup struct {
	Plugin  string              `json:"plugin"`
	ID      string              `json:"id"`
	Members []TranslationMember `json:"members"`
}

func translationPosts(snap NormalizedSnapshot, mapping MigrationMapping, target models.PostType, sourceType string) ([]NormalizedPost, map[string][]string) {
	posts := []NormalizedPost{}
	index := map[string]int{}
	issues := map[string][]string{}
	duplicateIDs := map[string]bool{}
	for _, post := range snap.Posts {
		if post.Type != sourceType {
			continue
		}
		if _, exists := index[post.ID]; exists {
			duplicateIDs[post.ID] = true
			issues[post.ID] = []string{"Duplicate source post ID."}
		}
		index[post.ID] = len(posts)
		posts = append(posts, post)
	}
	groups := slices.Clone(snap.TranslationGroups)
	wpml := map[string]int{}
	for _, row := range snap.CustomTables[snap.Prefix+"icl_translations"] {
		if stringifyID(row["element_type"]) != "post_"+sourceType {
			continue
		}
		id := stringifyID(row["trid"])
		n, ok := wpml[id]
		if !ok {
			n = len(groups)
			wpml[id] = n
			groups = append(groups, TranslationGroup{Plugin: "wpml", ID: id})
		}
		groups[n].Members = append(groups[n].Members, TranslationMember{PostID: stringifyID(row["element_id"]), Language: stringifyID(row["language_code"])})
	}
	legacy := map[string]int{}
	for _, post := range posts {
		if post.TranslationOf == "" {
			continue
		}
		n, ok := legacy[post.TranslationOf]
		if !ok {
			n = len(groups)
			legacy[post.TranslationOf] = n
			group := TranslationGroup{Plugin: "explicit", ID: post.TranslationOf}
			if parent, exists := index[post.TranslationOf]; exists {
				group.Members = append(group.Members, TranslationMember{PostID: post.TranslationOf, Language: posts[parent].Locale})
			} else {
				group.Members = append(group.Members, TranslationMember{PostID: post.TranslationOf})
			}
			groups = append(groups, group)
		}
		groups[n].Members = append(groups[n].Members, TranslationMember{PostID: post.ID, Language: post.Locale})
	}
	membership := map[string][]int{}
	groupIDs := map[[2]string]int{}
	for n, group := range groups {
		groupIDs[[2]string{group.Plugin, group.ID}]++
		for _, member := range group.Members {
			if _, ok := index[member.PostID]; ok {
				membership[member.PostID] = append(membership[member.PostID], n)
			}
		}
	}
	for _, group := range groups {
		relevant := false
		for _, member := range group.Members {
			if _, ok := index[member.PostID]; ok {
				relevant = true
			}
		}
		if !relevant {
			continue
		}
		var failures []string
		if groupIDs[[2]string{group.Plugin, group.ID}] > 1 {
			failures = append(failures, "Duplicate translation group identity.")
		}
		if group.ID == "" || (group.Plugin != "wpml" && group.Plugin != "polylang" && group.Plugin != "explicit") {
			failures = append(failures, "Invalid translation group identity.")
		}
		locales := map[string]bool{}
		base := ""
		for _, member := range group.Members {
			i, exists := index[member.PostID]
			if !exists {
				failures = append(failures, "Translation group contains a missing or different-type post "+member.PostID+".")
				continue
			}
			if duplicateIDs[member.PostID] {
				failures = append(failures, "Translation group contains a duplicate source post ID: "+member.PostID+".")
			}
			if len(membership[member.PostID]) != 1 {
				failures = append(failures, "Translation member belongs to multiple groups: "+member.PostID+".")
			}
			locale := member.Language
			if group.Plugin == "explicit" && member.PostID == group.ID && locale == "" {
				locale = target.DefaultLocale
			} else if len(mapping.Locales) > 0 {
				locale = mapping.Locales[member.Language]
			}
			if locale == "" || !slices.Contains(target.Locales, locale) {
				failures = append(failures, "Unmapped translation language: "+member.Language+".")
				continue
			}
			if locales[locale] {
				failures = append(failures, "Translation group has duplicate members for locale "+locale+".")
			}
			locales[locale] = true
			posts[i].Locale = locale
			if locale == target.DefaultLocale {
				base = member.PostID
			}
		}
		if base == "" {
			failures = append(failures, "Translation group has no default-locale member.")
		}
		for _, member := range group.Members {
			i, exists := index[member.PostID]
			if !exists {
				continue
			}
			if len(failures) > 0 {
				issues[member.PostID] = append(issues[member.PostID], failures...)
				continue
			}
			if member.PostID == base {
				posts[i].TranslationOf = ""
			} else {
				posts[i].TranslationOf = base
			}
		}
	}
	for i := range posts {
		if len(membership[posts[i].ID]) != 0 || posts[i].Locale == "" {
			continue
		}
		locale := posts[i].Locale
		if len(mapping.Locales) > 0 {
			locale = mapping.Locales[locale]
		}
		if !slices.Contains(target.Locales, locale) || locale == "" {
			issues[posts[i].ID] = append(issues[posts[i].ID], fmt.Sprintf("Unmapped language: %s.", strings.TrimSpace(posts[i].Locale)))
			continue
		}
		posts[i].Locale = locale
	}
	return posts, issues
}
