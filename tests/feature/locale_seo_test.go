package feature_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/halowebid/halo-cms/actions/entries"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

func TestTranslationTrashRequiresSignIn(t *testing.T) {
	guest, _, _ := setupDeliveryEnv(t)
	for _, action := range []string{"trash-translation", "restore-translation"} {
		guest.Post("/dashboard/content/guides/document/"+action, url.Values{"locale": {"fr"}}).AssertRedirect("/auth/login")
	}
}

func TestLocaleSEO(t *testing.T) {
	env := map[string]string{"APP_URL": "https://halo.example"}
	if ssrURL := os.Getenv("HALO_LOCALE_SSR_URL"); ssrURL != "" {
		env["INERTIA_SSR"] = "true"
		env["INERTIA_SSR_URL"] = ssrURL
	}
	client := tests.New(t, laraveltest.Env(env))
	fields, _ := json.Marshal([]models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true}, {Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true}})
	client.Post(postTypesPath, url.Values{"label": {"Guide"}, "plural": {"Guides"}, "key": {"guides"}, "kind": {"collection"}, "localesJson": {`["en","fr","de"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fields)}}).AssertValid()
	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("types.0", func(v models.PostType) bool { pt = v; return v.ID != "" }).Etc()
	})
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	workspace := "/dashboard/content/" + pt.ID
	en, _ := json.Marshal(map[string]string{ids["title"]: "Hello", ids["slug"]: "hello"})
	client.Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"locale-seo-create-1"}, "locale": {"en"}, "changesJson": {string(en)}, "clearJson": {"[]"}}).AssertValid()
	var doc models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("entries.0", func(v models.Entry) bool { doc = v; return v.ID != "" }).Etc()
	})
	base := workspace + "/" + doc.ID
	fr, _ := json.Marshal(map[string]string{ids["title"]: "Bonjour", ids["slug"]: "bonjour"})
	client.Patch(base, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {""}, "operationId": {"locale-seo-create-fr"}, "locale": {"fr"}, "changesJson": {string(fr)}, "clearJson": {"[]"}}).AssertValid()
	var translation models.Entry
	client.Get(base + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("entry", func(v models.Entry) bool { translation = v; return v.DraftID != "" }).Etc()
	})
	client.Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {""}, "locale": {"en"}}).AssertValid()
	client.Get("/content/guides/hello").AssertOK().AssertProp("canonicalUrl", "https://halo.example/content/guides/hello").AssertDontSee("bonjour")
	client.Get("/content/guides/hello?locale=fr").AssertStatus(404)
	client.Get("/sitemap.xml").AssertOK().AssertDontSee("bonjour")
	client.Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {translation.DraftID}, "expectedPublished": {""}, "locale": {"fr"}}).AssertValid()
	for _, tc := range []struct{ path, canonical string }{{"/content/guides/hello?locale=en", "https://halo.example/content/guides/hello"}, {"/content/guides/bonjour?locale=fr", "https://halo.example/content/guides/bonjour?locale=fr"}} {
		client.Get(tc.path).AssertOK().AssertProp("canonicalUrl", tc.canonical).AssertProp("alternates.0.locale", "en").AssertProp("alternates.0.url", "https://halo.example/content/guides/hello").AssertProp("alternates.1.locale", "fr").AssertProp("alternates.1.url", "https://halo.example/content/guides/bonjour?locale=fr").AssertPropMissing("alternates.2")
	}
	client.Get("/content/guides?locale=fr").AssertOK().AssertProp("canonicalUrl", "https://halo.example/content/guides?locale=fr").AssertProp("alternates.1.url", "https://halo.example/content/guides?locale=fr").AssertPropMissing("alternates.2")
	if env["INERTIA_SSR"] == "true" {
		for _, tc := range []struct{ path, canonical, french string }{
			{"/content/guides/hello", "https://halo.example/content/guides/hello", "https://halo.example/content/guides/bonjour?locale=fr"},
			{"/content/guides/bonjour?locale=fr", "https://halo.example/content/guides/bonjour?locale=fr", "https://halo.example/content/guides/bonjour?locale=fr"},
			{"/content/guides?locale=fr", "https://halo.example/content/guides?locale=fr", "https://halo.example/content/guides?locale=fr"},
		} {
			body := client.Get(tc.path).AssertOK().Body
			head, _, ok := strings.Cut(body, "</head>")
			if !ok || !strings.Contains(head, `rel="canonical" href="`+tc.canonical+`"`) || !strings.Contains(head, `hrefLang="en"`) || !strings.Contains(head, `hrefLang="fr" href="`+tc.french+`"`) || strings.Contains(head, `hrefLang="de"`) {
				t.Errorf("SSR head for %s is missing locale metadata: %s", tc.path, head)
			}
		}
	}
	ctx := client.Context()
	scope := models.FullAccess("locale-seo-test")
	vocabulary, err := taxonomies.CreateVocabulary(ctx, scope, taxonomies.VocabularyInput{Key: "topics", Singular: "Topic", Plural: "Topics", MaxDepth: 2})
	if err != nil {
		t.Fatal(err)
	}
	term, err := taxonomies.CreateTerm(ctx, scope, vocabulary.ID, taxonomies.TermInput{Name: "Travel", Slug: "travel"})
	if err != nil {
		t.Fatal(err)
	}
	for locale, revision := range map[string]string{"en": doc.DraftID, "fr": translation.DraftID} {
		if err := taxonomies.AssignTerms(ctx, scope, pt.ID, doc.ID, taxonomies.AssignmentInput{Locale: locale, RevisionID: revision, TermIDs: []string{term.ID}}); err != nil {
			t.Fatal(err)
		}
	}
	menu, err := siteactions.SaveMenu(ctx, siteactions.SaveMenuInput{Key: "french", Name: "French", Location: "header", Items: []models.MenuItem{{Label: "Bonjour", URL: "/content/guides/bonjour"}, {Label: "Travel", URL: "/archive/topics/" + term.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	menus, err := siteactions.ListMenus(ctx)
	if err != nil || len(menus) != 1 {
		t.Fatalf("list menus: %v, %v", menus, err)
	}
	if err := siteactions.PublishMenu(ctx, menu.ID, menus[0].Revision, "fr"); err != nil {
		t.Fatal(err)
	}
	client.Get("/content/guides/bonjour?locale=fr").AssertOK().AssertProp("headerMenu.items.0.label", "Bonjour").AssertProp("headerMenu.items.1.url", "/archive/topics/"+term.ID+"?locale=fr")
	client.Get("/archive/topics/" + term.ID + "?locale=fr").AssertOK().AssertSee("Bonjour").AssertDontSee("Hello")
	client.Get("/sitemap.xml").AssertOK().AssertSee("https://halo.example/content/guides/hello").AssertSee("https://halo.example/content/guides/bonjour?locale=fr").AssertDontSee("locale=de")
	client.Get("/robots.txt").AssertOK().AssertSee("Sitemap: https://halo.example/sitemap.xml").AssertSee("Disallow: /dashboard").AssertSee("Disallow: /auth/")
	client.Post(base+"/unpublish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {doc.DraftID}, "locale": {"en"}}).AssertValid()
	client.Get("/content/guides/bonjour?locale=fr").AssertOK().AssertProp("alternates.0.locale", "fr").AssertPropMissing("alternates.1")
	client.Get("/sitemap.xml").AssertOK().AssertDontSee("/hello").AssertSee("bonjour?locale=fr")
	client.Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {""}, "locale": {"en"}}).AssertValid()
	client.Post(base+"/unpublish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {translation.DraftID}, "expectedPublished": {translation.DraftID}, "locale": {"fr"}}).AssertValid()
	client.Get("/content/guides/hello").AssertOK().AssertPropMissing("alternates.1").AssertDontSee("bonjour")
	client.Get("/sitemap.xml").AssertOK().AssertDontSee("bonjour")
	client.Get("/content/guides/bonjour?locale=fr").AssertStatus(404)
	client.Get("/archive/topics/" + term.ID + "?locale=fr").AssertOK().AssertDontSee("Bonjour").AssertDontSee("Hello")
	client.Get("/archive/topics/" + term.ID).AssertOK().AssertSee("Hello")
	publishedMenu, err := siteactions.PublishedMenu(ctx, "header", "fr")
	if err != nil || publishedMenu == nil || len(publishedMenu.Items) != 1 || publishedMenu.Items[0].URL != "/archive/topics/"+term.ID+"?locale=fr" {
		t.Fatalf("withdrawn translation menu: %+v, %v", publishedMenu, err)
	}

	frEdit := base + "/edit?locale=fr"
	form := url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {translation.DraftID}, "expectedPublished": {""}, "locale": {"fr"}}
	client.Post(base+"/publish", form).AssertValid()
	form.Set("expectedPublished", translation.DraftID)
	editor := models.FullAccess("limited-editor")
	editor.CanPublishContent = false
	input := entries.PublicationInput{Input: entries.Input{Locale: "fr", SchemaRevision: pt.CandidateID, ExpectedDraft: translation.DraftID}, ExpectedPublished: translation.DraftID}
	if err := entries.TrashTranslation(ctx, editor, pt.ID, doc.ID, input); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("editor without publish permission: %v", err)
	}
	client.Post(base+"/trash-translation", url.Values{"locale": {"en"}, "schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {doc.DraftID}}).AssertInvalid("form")
	changed, _ := json.Marshal(map[string]string{ids["title"]: "French work in progress"})
	client.Patch(base, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {translation.DraftID}, "operationId": {"b44-edit"}, "locale": {"fr"}, "changesJson": {string(changed)}, "clearJson": {"[]"}}).AssertValid()
	client.Post(base+"/trash-translation", form).AssertInvalid("form")
	client.Get("/content/guides/bonjour?locale=fr").AssertOK()
	draft, err := entries.Get(ctx, scope, pt.ID, doc.ID, "fr")
	if err != nil || draft.DraftID == translation.DraftID {
		t.Fatalf("French draft: %+v %v", draft, err)
	}
	form.Set("expectedDraft", draft.DraftID)
	client.Post(base+"/trash-translation", form).AssertValid().AssertRedirect(frEdit)
	client.Get(base+"/edit?locale=en").AssertOK().AssertProp("entry.trashedLocales", []string{"fr"}).AssertPropMissing("entry.trashedDraftId")
	client.Get(frEdit).AssertOK().AssertProp("entry.trashedDraftId", draft.DraftID).AssertProp("entry.draftId", "").AssertProp("entry.availableLocales", []string{"en"})
	client.Get("/content/guides/bonjour?locale=fr").AssertStatus(404)
	client.Get("/content/guides/hello").AssertOK().AssertPropMissing("alternates.1")
	client.Get("/archive/topics/" + term.ID + "?locale=fr").AssertOK().AssertDontSee("Bonjour").AssertDontSee("Hello")
	client.Get("/sitemap.xml").AssertOK().AssertDontSee("bonjour")
	menuAfterTrash, err := siteactions.PublishedMenu(ctx, "header", "fr")
	if err != nil || menuAfterTrash == nil || len(menuAfterTrash.Items) != 1 || menuAfterTrash.Items[0].Label != "Travel" {
		t.Fatalf("menu after trash: %+v, %v", menuAfterTrash, err)
	}
	client.Post(base+"/publish", form).AssertInvalid("form")
	client.Post(base+"/restore-translation", form).AssertInvalid("form")
	client.Travel(40 * 24 * time.Hour)
	if _, err := entries.PruneExpiredRevisions(client.Context(), scope.Actor, 30); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("content_revisions", db.Values{"id": translation.DraftID})
	form.Set("expectedPublished", "")
	client.Post(base+"/restore-translation", form).AssertValid().AssertRedirect(frEdit)
	client.Get(frEdit).AssertOK().AssertPropMissing("entry.trashedLocales").AssertPropMissing("entry.trashedDraftId").AssertProp("entry.draftId", draft.DraftID).AssertProp("entry.values."+ids["title"], "French work in progress").AssertPropMissing("entry.publishedId")
	client.Get("/content/guides/bonjour?locale=fr").AssertStatus(404)
	client.Post(base+"/restore-translation", form).AssertInvalid("form")
	client.Post(base+"/trash-translation", form).AssertValid().AssertRedirect(frEdit)
	client.Post(base+"/restore-translation", form).AssertValid().AssertRedirect(frEdit)
	client.Post(base+"/publish", form).AssertValid()
	client.Get("/content/guides/bonjour?locale=fr").AssertOK().AssertSee("French work in progress")
	client.Get("/content/guides/hello").AssertOK().AssertProp("alternates.1.locale", "fr")

}

func TestLocaleSEOSitemapBeyondCollectionLimit(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://halo.example"}))
	fields, _ := json.Marshal([]models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}, {Key: "slug", Label: "Slug", Kind: "slug", Required: true}})
	client.Post(postTypesPath, url.Values{"label": {"Guide"}, "plural": {"Guides"}, "key": {"guides"}, "kind": {"collection"}, "fieldsJson": {string(fields)}}).AssertValid()
	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("types.0", func(v models.PostType) bool { pt = v; return v.ID != "" }).Etc()
	})
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	workspace := "/dashboard/content/" + pt.ID
	for i := 0; i < 201; i++ {
		slug := fmt.Sprintf("guide-%03d", i)
		values, _ := json.Marshal(map[string]string{ids["title"]: slug, ids["slug"]: slug})
		client.Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {fmt.Sprintf("seo-create-%08d", i)}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
		var doc models.Entry
		client.Get(workspace + "?search=" + slug).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
			p.Where("entries.0", func(v models.Entry) bool { doc = v; return v.ID != "" }).Etc()
		})
		client.Post(workspace+"/"+doc.ID+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {""}}).AssertValid()
	}
	client.Get("/content/guides/guide-000").AssertOK()
	response := client.Get("/sitemap.xml").AssertOK()
	for i := 0; i < 201; i++ {
		response.AssertSee(fmt.Sprintf("/content/guides/guide-%03d", i))
	}
}
