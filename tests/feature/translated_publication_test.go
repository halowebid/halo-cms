package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestTranslatedPublicationPinsApprovedSharedRevision(t *testing.T) {
	const postTypesPath = "/dashboard/post-types"
	client := tests.New(t)
	fields, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
		{Key: "code", Label: "Code", Kind: "text", Required: true},
	})
	client.Post(postTypesPath, url.Values{"label": {"Guide"}, "plural": {"Guides"}, "key": {"translated_guides"}, "kind": {"collection"}, "localesJson": {`["en","fr"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fields)}}).AssertValid()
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
	en, _ := json.Marshal(map[string]string{ids["title"]: "Hello", ids["slug"]: "hello", ids["code"]: "approved"})
	client.Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"translated-create-0001"}, "locale": {"en"}, "changesJson": {string(en)}, "clearJson": {"[]"}}).AssertValid()
	var doc models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("entries.0", func(v models.Entry) bool { doc = v; return v.ID != "" }).Etc()
	})
	base := workspace + "/" + doc.ID
	fr, _ := json.Marshal(map[string]string{ids["title"]: "Bonjour", ids["slug"]: "bonjour"})
	client.Patch(base, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {""}, "operationId": {"translated-create-fr-1"}, "locale": {"fr"}, "changesJson": {string(fr)}, "clearJson": {"[]"}}).AssertValid()
	var translation models.Entry
	client.Get(base + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("entry", func(v models.Entry) bool { translation = v; return v.DraftID != "" }).Etc()
	})
	publishFR := url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {translation.DraftID}, "expectedPublished": {""}, "locale": {"fr"}}
	client.From(base+"/edit?locale=fr").Post(base+"/publish", publishFR).AssertInvalid()
	client.Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {""}, "locale": {"en"}}).AssertValid()
	client.Post(base+"/publish", publishFR).AssertValid()
	client.Get("/content/translated_guides/bonjour?locale=fr").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("document.title", func(v string) bool { return v == "Bonjour" }).Where("document.fields", func(v []map[string]json.RawMessage) bool {
			for _, f := range v {
				if string(f["key"]) == `"code"` {
					return string(f["value"]) == `"approved"`
				}
			}
			return false
		}).Etc()
	})
	update, _ := json.Marshal(map[string]string{ids["code"]: "unapproved"})
	client.Patch(base, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "operationId": {"translated-shared-edit1"}, "locale": {"en"}, "changesJson": {string(update)}, "clearJson": {"[]"}}).AssertValid()
	publishFR.Set("expectedPublished", translation.DraftID)
	client.From(base+"/edit?locale=fr").Post(base+"/publish", publishFR).AssertInvalid()
	client.Get("/content/translated_guides/bonjour?locale=fr").AssertOK().AssertDontSee("unapproved")
	var changed models.Entry
	client.Get(base + "/edit?locale=en").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("entry", func(v models.Entry) bool { changed = v; return v.DraftID != doc.DraftID }).Etc()
	})
	client.Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {changed.DraftID}, "expectedPublished": {doc.DraftID}, "locale": {"en"}}).AssertValid()
	client.Get("/content/translated_guides/bonjour?locale=fr").AssertOK().AssertDontSee("unapproved")
	client.Post(base+"/publish", publishFR).AssertValid()
	client.Get("/content/translated_guides/bonjour?locale=fr").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("document.fields", func(v []map[string]json.RawMessage) bool {
			for _, f := range v {
				if string(f["key"]) == `"code"` {
					return string(f["value"]) == `"unapproved"`
				}
			}
			return false
		}).Etc()
	})
	client.From(base+"/edit?locale=fr").Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {translation.DraftID}, "expectedPublished": {"stale"}, "locale": {"fr"}}).AssertInvalid()
	client.Post(base+"/unpublish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {changed.DraftID}, "expectedPublished": {changed.DraftID}, "locale": {"en"}}).AssertValid()
	client.Get("/content/translated_guides/bonjour?locale=fr").AssertOK()
	ctx := client.Context()
	admin := models.FullAccess("admin")
	vocabulary, err := taxonomies.CreateVocabulary(ctx, admin, taxonomies.VocabularyInput{Key: "regions", Singular: "Region", Plural: "Regions", MaxDepth: 2})
	if err != nil {
		t.Fatal(err)
	}
	term, err := taxonomies.CreateTerm(ctx, admin, vocabulary.ID, taxonomies.TermInput{Name: "North", Slug: "north"})
	if err != nil {
		t.Fatal(err)
	}
	if err := taxonomies.AssignTerms(ctx, admin, pt.ID, doc.ID, taxonomies.AssignmentInput{Locale: "fr", RevisionID: translation.DraftID, TermIDs: []string{term.ID}}); err != nil {
		t.Fatal(err)
	}
	archive := "/archive/regions/" + term.ID + "?locale=fr"
	client.Get(archive).AssertOK().AssertProp("items.0.title", "Bonjour")
	if _, err := db.Table("document_variants").WhereEq("document_id", doc.ID).WhereEq("locale", "fr").Update(client.Context(), db.Values{"shared_published_id": translation.DraftID}); err != nil {
		t.Fatal(err)
	}
	client.Get(archive).AssertOK().AssertProp("count", 0).AssertDontSee("Bonjour")
	client.Get("/content/translated_guides/bonjour?locale=fr").AssertStatus(404)
	client.Get("/content/translated_guides?locale=fr").AssertOK().AssertDontSee("Bonjour")
}
