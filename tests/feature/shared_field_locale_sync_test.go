package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	intactions "github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestSharedFieldsWithUnresolvedLocaleLinkPreservesLinkAndIsolatesLiveVersion(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	scope := models.FullAccess(admin.Email)

	// Localized Authors type (en, fr): authorBoth has en+fr, authorEnOnly has en ONLY.
	authorType := createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true, Localized: true},
	})
	authorNameID := authorType.Fields[0].ID

	makeAuthor := func(op, enName, frName string) string {
		enV, _ := json.Marshal(map[string]any{authorNameID: enName})
		auth.Post("/dashboard/content/"+authorType.ID, url.Values{
			"schemaRevision": {authorType.CandidateID}, "locale": {"en"}, "operationId": {op + "-en"}, "changesJson": {string(enV)}, "clearJson": {"[]"},
		}).AssertValid()
		var id string
		auth.Get("/dashboard/content/" + authorType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries", func(list []models.Entry) bool {
				for _, item := range list {
					if item.Title == enName {
						id = item.ID
						return true
					}
				}
				return false
			}).Etc()
		})
		enE, _ := entries.Get(client.Context(), scope, authorType.ID, id, "en")
		auth.Post("/dashboard/content/"+authorType.ID+"/"+id+"/publish", url.Values{
			"schemaRevision": {authorType.CandidateID}, "locale": {"en"}, "expectedDraft": {enE.DraftID}, "expectedPublished": {enE.PublishedID},
		}).AssertValid()
		if frName != "" {
			frV, _ := json.Marshal(map[string]any{authorNameID: frName})
			auth.Patch("/dashboard/content/"+authorType.ID+"/"+id, url.Values{
				"schemaRevision": {authorType.CandidateID}, "locale": {"fr"}, "operationId": {op + "-fr"}, "changesJson": {string(frV)}, "clearJson": {"[]"},
			}).AssertValid()
			frE, _ := entries.Get(client.Context(), scope, authorType.ID, id, "fr")
			auth.Post("/dashboard/content/"+authorType.ID+"/"+id+"/publish", url.Values{
				"schemaRevision": {authorType.CandidateID}, "locale": {"fr"}, "expectedDraft": {frE.DraftID}, "expectedPublished": {frE.PublishedID},
			}).AssertValid()
		}
		return id
	}
	authorBoth := makeAuthor("d10-auth-both", "Bilingual Author", "Auteur Bilingue")
	authorEnOnly := makeAuthor("d10-auth-enonly", "English Only Author", "")

	// Localized Articles type with localized title, shared sku, and shared author relation.
	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "sku", Label: "SKU", Kind: "text"},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one"}},
	})
	ids := map[string]string{}
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
	}

	// Enable Delivery API read for authors & articles (with draft token for draft comparison).
	auth.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId": {authorType.ID}, "publicRead": {"true"}, "allowedFieldsCsv": {"name"}, "apiVersion": {"1"},
	}).AssertValid()
	auth.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId": {articleType.ID}, "publicRead": {"true"}, "allowedFieldsCsv": {"title,sku,author"}, "apiVersion": {"1"},
	}).AssertValid()
	_, draftToken, err := intactions.CreateTokenWithOptions(client.Context(), intactions.TokenOptions{
		Name: "D10 Draft Reader", Audience: models.TokenAudienceContent, Scopes: []string{"content:read", "content:draft"}, Creator: admin.Email,
	})
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithHeader("Authorization", "Bearer "+draftToken)

	// Create & publish article in both EN and FR with sku="SKU-LIVE" and author=authorBoth.
	enInit, _ := json.Marshal(map[string]any{ids["title"]: "Live EN", ids["sku"]: "SKU-LIVE", ids["author"]: authorBoth})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {"d10-art-en-1"}, "changesJson": {string(enInit)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})
	enE1, _ := entries.Get(client.Context(), scope, articleType.ID, docID, "en")
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "expectedDraft": {enE1.DraftID}, "expectedPublished": {enE1.PublishedID},
	}).AssertValid()

	frInit, _ := json.Marshal(map[string]any{ids["title"]: "Live FR"})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "operationId": {"d10-art-fr-1"}, "changesJson": {string(frInit)}, "clearJson": {"[]"},
	}).AssertValid()
	frE1, _ := entries.Get(client.Context(), scope, articleType.ID, docID, "fr")
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "expectedDraft": {frE1.DraftID}, "expectedPublished": {frE1.PublishedID},
	}).AssertValid()

	path := "/dashboard/content/" + articleType.ID + "/" + docID
	frChanges, err := json.Marshal(map[string]string{ids["title"]: "Unpublished FR"})
	if err != nil {
		t.Fatal(err)
	}
	auth.Patch(path, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "expectedDraft": {frE1.DraftID},
		"operationId": {"b42-fr-draft"}, "changesJson": {string(frChanges)}, "clearJson": {"[]"},
	}).AssertValid()
	auth.Get(path+"/edit?locale=en").AssertOK().AssertProp("entry.availableLocales", []string{"en", "fr"})
	frBefore, err := entries.Get(client.Context(), scope, articleType.ID, docID, "fr")
	if err != nil || frBefore.DraftID == frBefore.PublishedID || frBefore.PublishedID == "" {
		t.Fatalf("expected an independent French draft and publication: %+v, %v", frBefore, err)
	}

	// D10: Update TWO shared attributes on EN draft:
	// 1. sku -> "SKU-SYNCED-DRAFT" (unrelated shared attribute -> MUST sync to FR draft!)
	// 2. author -> authorEnOnly (lacks FR variant -> MUST be skipped on FR, preserving authorBoth!)
	enDraftUpdate, _ := json.Marshal(map[string]any{
		ids["sku"]:    "SKU-SYNCED-DRAFT",
		ids["author"]: authorEnOnly,
	})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "expectedDraft": {enE1.DraftID},
		"operationId": {"d10-art-en-2"}, "changesJson": {string(enDraftUpdate)}, "clearJson": {"[]"},
	}).AssertValid()

	// Check EN draft: sees both updated values.
	enDraft, err := entries.Get(client.Context(), scope, articleType.ID, docID, "en")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(enDraft.Values[ids["sku"]]), "SKU-SYNCED-DRAFT") || !strings.Contains(string(enDraft.Values[ids["author"]]), authorEnOnly) {
		t.Fatalf("expected EN draft to hold new sku and authorEnOnly, got %+v", enDraft.Values)
	}

	// Check FR draft via entries.Get: sku synchronized to SKU-SYNCED-DRAFT, author preserved as authorBoth!
	frDraft, err := entries.Get(client.Context(), scope, articleType.ID, docID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if frDraft.DraftID != frBefore.DraftID || frDraft.PublishedID != frBefore.PublishedID || string(frDraft.Values[ids["title"]]) != `"Unpublished FR"` {
		t.Fatalf("shared edit replaced French work: %+v", frDraft)
	}
	if enDraft.PublishedID != enE1.DraftID || enDraft.DraftID == enDraft.PublishedID {
		t.Fatalf("shared edit changed English publication: %+v", enDraft)
	}
	if !strings.Contains(string(frDraft.Values[ids["sku"]]), "SKU-SYNCED-DRAFT") {
		t.Fatalf("unrelated shared attribute sku failed to sync to FR draft: %+v", frDraft.Values)
	}
	if !strings.Contains(string(frDraft.Values[ids["author"]]), authorBoth) || strings.Contains(string(frDraft.Values[ids["author"]]), authorEnOnly) {
		t.Fatalf("unresolved shared link should be skipped preserving authorBoth (%s), got %s", authorBoth, frDraft.Values[ids["author"]])
	}

	// Check FR draft via Delivery API (?locale=fr&status=draft&populate=author): same D10 guarantees!
	frDraftAPI := api.Get("/api/v2/articles/" + docID + "?locale=fr&status=draft&populate=author").AssertOK()
	if !strings.Contains(frDraftAPI.Body, "SKU-SYNCED-DRAFT") || !strings.Contains(frDraftAPI.Body, "Auteur Bilingue") {
		t.Fatalf("Delivery API FR draft violated D10: %s", frDraftAPI.Body)
	}

	// Check LIVE published FR version (?locale=fr&populate=author): MUST NOT change on a draft edit!
	frLiveAPI := client.Get("/api/v2/articles/" + docID + "?locale=fr&populate=author").AssertOK()
	if !strings.Contains(frLiveAPI.Body, "Live FR") || strings.Contains(frLiveAPI.Body, "Unpublished FR") || !strings.Contains(frLiveAPI.Body, "SKU-LIVE") || !strings.Contains(frLiveAPI.Body, "Auteur Bilingue") || strings.Contains(frLiveAPI.Body, "SKU-SYNCED-DRAFT") {
		t.Fatalf("live published FR version changed on draft edit: %s", frLiveAPI.Body)
	}
}
