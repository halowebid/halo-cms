package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestSlugPatternsAndLocaleOwnership(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	fields := []models.Field{{Key: "title", Label: "Title", Kind: "text", Localized: true}, {Key: "slug", Label: "Slug", Kind: "slug", Localized: true, Required: true, Constraints: &models.Constraints{SourceKey: "title"}}}
	pt := createAndActivateType(t, auth, "Guide", "Guides", "guides", "collection", `["en","fr"]`, "en", fields)
	base := "/dashboard/content/" + pt.ID
	form := func(op, locale, slug string) url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {op}, "locale": {locale}, "clearJson": {"[]"}, "changesJson": {fmt.Sprintf(`{"%s":"New guide","%s":%q}`, pt.Fields[0].ID, pt.Fields[1].ID, slug)}}
	}
	for i, bad := range []string{"a b", ".", "..", "a/b", "a?x", "a#b", "a%2Fb", "DASHBOARD", "café"} {
		auth.From(base+"/create").Post(base, form(fmt.Sprintf("invalid-slug-%d", i), "en", bad)).AssertInvalid("form", "slug")
	}
	client.AssertDatabaseCount("documents", 0)
	var doc models.Entry
	read := func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool { doc = v; return v.ID != "" && v.DraftID != "" }).Etc()
	}
	const slug = "Guide_1.2~preview--A"
	auth.Post(base, form("create-guide-en", "en", slug)).AssertValid().AssertInertiaMatches(read)
	if doc.ID == "" {
		t.Fatal("missing guide")
	}
	path := base + "/" + doc.ID
	patch := form("edit-guide-en", "en", slug)
	patch.Set("expectedDraft", doc.DraftID)
	auth.Patch(path, patch).AssertValid().AssertInertiaMatches(read)
	auth.Get(path+"/edit").AssertProp("entry.values."+pt.Fields[1].ID, slug)
	auth.Post(path+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "expectedDraft": {doc.DraftID}, "expectedPublished": {""}}).AssertValid()
	client.Get("/content/guides/" + slug).AssertOK()
	auth.From(base+"/create").Post(base, form("duplicate-guide-en", "en", "guide_1.2~preview--a")).AssertInvalid("form", "slug")
	auth.Patch(path, form("translate-guide-fr", "fr", slug)).AssertValid()
	auth.Get(path+"/edit?locale=fr").AssertProp("entry.values."+pt.Fields[1].ID, slug)
	patch = form("change-guide-en", "en", "new-guide")
	patch.Set("expectedDraft", doc.DraftID)
	auth.Patch(path, patch).AssertValid()
	auth.Post(base, form("second-guide-en", "en", "guide_1.2~preview--a")).AssertValid().AssertInertiaMatches(read)
	other := base + "/" + doc.ID
	auth.From(other+"/edit").Post(other+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "expectedDraft": {doc.DraftID}, "expectedPublished": {""}}).AssertInvalid("form")
	client.Get("/content/guides/" + slug).AssertOK()
}

func TestCustomSlugPattern(t *testing.T) {
	_, auth, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Guide", "Guides", "guides", "collection", "", "", []models.Field{{Key: "slug", Label: "Slug", Kind: "slug", Constraints: &models.Constraints{Pattern: `^café-.+$`}}})
	base := "/dashboard/content/" + pt.ID
	for i, slug := range []string{"plain", "café-a/b", "café-?query", "café-%2f", "café-a b", "café-été"} {
		res := auth.From(base+"/create").Post(base, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {fmt.Sprintf("pattern-slug-%d", i)}, "clearJson": {"[]"}, "changesJson": {fmt.Sprintf(`{"%s":%q}`, pt.Fields[0].ID, slug)}})
		if slug == "café-été" {
			res.AssertValid()
		} else {
			res.AssertInvalid("form", "slug")
		}
	}
}
