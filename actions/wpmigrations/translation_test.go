package wpmigrations

import (
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestTranslationGroupsMapStableIDsAndRejectAmbiguousMembers(t *testing.T) {
	source := []byte(`{"sites":[{"posts":[{"id":1,"type":"post","status":"publish","title":"Same"},{"id":2,"type":"post","status":"publish","title":"French"},{"id":3,"type":"post","status":"publish","title":"Same"},{"id":4,"type":"post","status":"publish","title":"French 2"},{"id":5,"type":"post","status":"publish","title":"French 3"}],"translation_groups":[{"plugin":"wpml","id":"10","members":[{"post_id":1,"language":"en"},{"post_id":2,"language":"fr"}]},{"plugin":"polylang","id":"20","members":[{"post_id":3,"language":"en"},{"post_id":4,"language":"fr"},{"post_id":5,"language":"fr"}]}]}]}`)
	snap, err := ParseSource(source)
	if err != nil {
		t.Fatal(err)
	}
	target := models.PostType{ID: "target", Key: "posts", ActiveID: "rev", Locales: []string{"en-US", "fr-FR"}, DefaultLocale: "en-US"}
	mapping := MigrationMapping{Locales: map[string]string{"en": "en-US", "fr": "fr-FR"}, Types: []TypeMappingRule{{SourcePostType: "post", TargetTypeID: "target"}}}
	posts, issues := translationPosts(snap, mapping, target, "post")
	if posts[1].TranslationOf != "1" || posts[1].Locale != "fr-FR" || posts[2].TranslationOf != "" {
		t.Fatalf("wrong stable group mapping: %+v", posts)
	}
	for _, id := range []string{"3", "4", "5"} {
		if !strings.Contains(strings.Join(issues[id], " "), "duplicate") {
			t.Fatalf("missing duplicate diagnostic for %s: %+v", id, issues)
		}
	}
	report := PreviewMapping(snap, mapping, map[string]models.PostType{"target": target}, nil, nil)
	if report.ErrorCount != 3 || report.CreatedCount != 2 {
		t.Fatalf("unsafe preview: %+v", report)
	}
}

func TestTranslationGroupsRejectUnmappedLanguagesAndMissingMembers(t *testing.T) {
	snap := NormalizedSnapshot{Posts: []NormalizedPost{{ID: "1", Type: "post"}, {ID: "2", Type: "post"}}, TranslationGroups: []TranslationGroup{{Plugin: "polylang", ID: "9", Members: []TranslationMember{{PostID: "1", Language: "en"}, {PostID: "2", Language: "de"}, {PostID: "missing", Language: "fr"}}}}}
	target := models.PostType{Locales: []string{"en", "fr"}, DefaultLocale: "en"}
	_, issues := translationPosts(snap, MigrationMapping{Locales: map[string]string{"en": "en", "fr": "fr"}}, target, "post")
	if len(issues["1"]) == 0 || len(issues["2"]) == 0 {
		t.Fatalf("incomplete group must be blocked: %+v", issues)
	}
}

func TestLegacyTranslationDuplicateLocaleIsBlocked(t *testing.T) {
	snap := NormalizedSnapshot{Posts: []NormalizedPost{{ID: "1", Type: "post", Locale: "en"}, {ID: "2", Type: "post", Locale: "fr", TranslationOf: "1"}, {ID: "3", Type: "post", Locale: "fr", TranslationOf: "1"}}}
	_, issues := translationPosts(snap, MigrationMapping{}, models.PostType{Locales: []string{"en", "fr"}, DefaultLocale: "en"}, "post")
	for _, id := range []string{"1", "2", "3"} {
		if len(issues[id]) == 0 {
			t.Fatalf("duplicate group member not blocked: %+v", issues)
		}
	}
}

func TestWPMLTableAndExistingTranslationOwnership(t *testing.T) {
	snap := NormalizedSnapshot{Prefix: "wp_", Posts: []NormalizedPost{{ID: "1", Type: "post", Status: "publish"}, {ID: "2", Type: "post", Status: "publish"}}, CustomTables: map[string][]map[string]any{"wp_icl_translations": {{"trid": 10, "element_type": "post_post", "element_id": 1, "language_code": "en"}, {"trid": 10, "element_type": "post_post", "element_id": 2, "language_code": "fr"}}}}
	target := models.PostType{ID: "target", Key: "posts", ActiveID: "rev", Locales: []string{"en", "fr"}, DefaultLocale: "en"}
	mapping := MigrationMapping{Types: []TypeMappingRule{{SourcePostType: "post", TargetTypeID: "target"}}}
	existing := map[string]migratedRecordRow{"post:1:en": {SourceType: "post", SourceID: "1", Locale: "en", DocumentID: "doc"}, "post:old:fr": {SourceType: "post", SourceID: "old", Locale: "fr", DocumentID: "doc"}}
	report := PreviewMapping(snap, mapping, map[string]models.PostType{"target": target}, existing, nil)
	if report.Records[1].Action != "error" || !strings.Contains(strings.Join(report.Records[1].Diagnostics, " "), "already owned") {
		t.Fatalf("existing variant ownership must block import: %+v", report)
	}
}

func TestTranslationWithExcludedBaseIsBlocked(t *testing.T) {
	snap := NormalizedSnapshot{Posts: []NormalizedPost{{ID: "1", Type: "post", Status: "draft", Locale: "en"}, {ID: "2", Type: "post", Status: "publish", Locale: "fr", TranslationOf: "1"}}}
	target := models.PostType{ID: "target", Key: "posts", ActiveID: "rev", Locales: []string{"en", "fr"}, DefaultLocale: "en"}
	mapping := MigrationMapping{Types: []TypeMappingRule{{SourcePostType: "post", TargetTypeID: "target", IncludeStatuses: []string{"publish"}}}}
	report := PreviewMapping(snap, mapping, map[string]models.PostType{"target": target}, nil, nil)
	if report.ErrorCount != 1 || report.Records[1].Action != "error" {
		t.Fatalf("excluded base must block import: %+v", report)
	}
}

func TestUnownedTranslationDraftIsNotOverwritten(t *testing.T) {
	if err := checkTranslationDestination(models.Entry{DraftID: "existing"}); err == nil {
		t.Fatal("existing draft must be protected")
	}
	if err := checkTranslationDestination(models.Entry{PublishedID: "existing"}); err == nil {
		t.Fatal("published variant must be protected")
	}
	if err := checkTranslationDestination(models.Entry{}); err != nil {
		t.Fatal(err)
	}
}

func TestRepeatedGroupIdentityIsBlocked(t *testing.T) {
	snap := NormalizedSnapshot{Posts: []NormalizedPost{{ID: "1", Type: "post"}, {ID: "2", Type: "post"}}, TranslationGroups: []TranslationGroup{{Plugin: "polylang", ID: "same", Members: []TranslationMember{{PostID: "1", Language: "en"}}}, {Plugin: "polylang", ID: "same", Members: []TranslationMember{{PostID: "2", Language: "en"}}}}}
	_, issues := translationPosts(snap, MigrationMapping{}, models.PostType{Locales: []string{"en"}, DefaultLocale: "en"}, "post")
	if len(issues["1"]) == 0 || len(issues["2"]) == 0 {
		t.Fatalf("duplicate group identity must block both groups: %+v", issues)
	}
}
