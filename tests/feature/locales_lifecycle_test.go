package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestLocaleLifecycleDefaultSwitchAndRemovalGuard(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	// 1. Register locales: en (auto-default as first) and fr.
	auth.PostJSON("/dashboard/locales", map[string]any{
		"code": "en",
		"name": "English",
	}).AssertStatus(http.StatusCreated)
	auth.PostJSON("/dashboard/locales", map[string]any{
		"code": "fr",
		"name": "French",
	}).AssertStatus(http.StatusCreated)

	// Reject duplicate locale code.
	auth.PostJSON("/dashboard/locales", map[string]any{
		"code": "fr",
		"name": "French Duplicate",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Create target type for relation links, plus two localized types supporting ["en","fr"] with default "en".
	authorType := createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	authorVals, _ := json.Marshal(map[string]any{authorType.Fields[0].ID: "Camille Laurent"})
	auth.Post("/dashboard/content/"+authorType.ID, url.Values{
		"schemaRevision": {authorType.CandidateID}, "operationId": {"loc-author-1"}, "changesJson": {string(authorVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var authorDocID string
	auth.Get("/dashboard/content/" + authorType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { authorDocID = v; return v != "" }).Etc()
	})

	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Unique: true, Localized: true},
		{Key: "author", Label: "Author", Kind: "relation", Localized: true, Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one"}},
	})
	_ = createAndActivateType(t, auth, "Landing", "Landings", "landings", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "headline", Label: "Headline", Kind: "text", Required: true, Localized: true},
	})

	ids := map[string]string{}
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
	}

	// Create en variant and publish it, then create fr variant and publish it.
	enVals, _ := json.Marshal(map[string]any{
		ids["title"]:  "English Guide",
		ids["slug"]:   "english-guide",
		ids["author"]: authorDocID,
	})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {"loc-art-en-1"}, "changesJson": {string(enVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	scope := models.FullAccess(admin.Email)
	enEntry, err := entries.Get(client.Context(), scope, articleType.ID, docID, "en")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision":    {articleType.CandidateID},
		"locale":            {"en"},
		"expectedDraft":     {enEntry.DraftID},
		"expectedPublished": {enEntry.PublishedID},
	}).AssertValid()

	frVals, _ := json.Marshal(map[string]any{
		ids["title"]:  "Guide Francais",
		ids["slug"]:   "guide-francais",
		ids["author"]: authorDocID,
	})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "operationId": {"loc-art-fr-1"}, "changesJson": {string(frVals)}, "clearJson": {"[]"},
	}).AssertValid()
	frEntry, err := entries.Get(client.Context(), scope, articleType.ID, docID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision":    {articleType.CandidateID},
		"locale":            {"fr"},
		"expectedDraft":     {frEntry.DraftID},
		"expectedPublished": {frEntry.PublishedID},
	}).AssertValid()

	// 2. Switch default locale to fr (D11).
	auth.PostJSON("/dashboard/locales/fr/default", map[string]any{}).AssertOK()

	// Verify list shows fr as defaultLocale.
	listResp := auth.Get("/dashboard/locales").AssertOK()
	if !strings.Contains(listResp.Body, `"defaultLocale":"fr"`) {
		t.Fatalf("expected defaultLocale fr, got: %s", listResp.Body)
	}

	// Read without `locale` -> confirms fr document appears as the default!
	defaultRead, err := entries.Get(client.Context(), scope, articleType.ID, docID, "")
	if err != nil {
		t.Fatalf("read default locale entry: %v", err)
	}
	if defaultRead.Locale != "fr" || !strings.Contains(string(defaultRead.Values[ids["title"]]), "Guide Francais") {
		t.Fatalf("expected default read without locale to return fr Guide Francais, got locale=%q values=%+v", defaultRead.Locale, defaultRead.Values)
	}

	// Also verify Delivery API without ?locale= returns the fr document!
	auth.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId":           {articleType.ID},
		"publicRead":       {"true"},
		"allowedFieldsCsv": {"title,slug,author"},
		"apiVersion":       {"1"},
	}).AssertValid()
	deliveryResp := client.Get("/api/v2/articles").AssertOK()
	if !strings.Contains(deliveryResp.Body, "Guide Francais") {
		t.Fatalf("expected Delivery API without ?locale= to return fr document, got: %s", deliveryResp.Body)
	}

	// 3. Default-locale removal guard: attempting to delete current default `fr` must be blocked!
	guardResp := auth.Delete("/dashboard/locales/fr?confirm=true").AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(guardResp.Body, "default locale") {
		t.Fatalf("expected default-locale guard error, got: %s", guardResp.Body)
	}

	// 4. Preview destructive removal of non-default `en` -> compares affected types, variants, links, surviving locales.
	impactResp := auth.Get("/dashboard/locales/en/impact").AssertOK()
	var impactEnvelope struct {
		Impact models.LocaleDeleteImpact `json:"impact"`
	}
	if err := json.Unmarshal([]byte(impactResp.Body), &impactEnvelope); err != nil {
		t.Fatalf("decode impact: %v", err)
	}
	impact := impactEnvelope.Impact
	if impact.IsDefault || impact.BlockedReason != "" {
		t.Fatalf("expected non-default locale en to be removable, got %+v", impact)
	}
	if len(impact.AffectedTypes) != 2 {
		t.Fatalf("expected 2 affected localized types (articles, landings), got %+v", impact.AffectedTypes)
	}
	if impact.AffectedVariantCount != 1 {
		t.Fatalf("expected 1 affected variant, got %d", impact.AffectedVariantCount)
	}
	if impact.AffectedLinkCount < 1 {
		t.Fatalf("expected at least 1 affected relation link in en variant, got %d", impact.AffectedLinkCount)
	}
	if len(impact.SurvivingLocales) != 1 || impact.SurvivingLocales[0] != "fr" {
		t.Fatalf("expected surviving locales [fr], got %+v", impact.SurvivingLocales)
	}

	// Attempting destructive delete without confirm=true is rejected.
	auth.Delete("/dashboard/locales/en").AssertStatus(http.StatusUnprocessableEntity)

	// Confirm destructive removal of `en`.
	auth.Delete("/dashboard/locales/en?confirm=true").AssertOK()

	// Surviving `fr` locale, its variant, its relation link, and Delivery API remain intact!
	afterType, err := posttypes.Get(client.Context(), articleType.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterType.Locales) != 1 || afterType.Locales[0] != "fr" || afterType.DefaultLocale != "fr" {
		t.Fatalf("expected surviving type locales=[fr] default=fr, got locales=%+v default=%q", afterType.Locales, afterType.DefaultLocale)
	}
	survivingRead, err := entries.Get(client.Context(), scope, articleType.ID, docID, "")
	if err != nil {
		t.Fatalf("surviving fr entry should remain readable: %v", err)
	}
	if !strings.Contains(string(survivingRead.Values[ids["title"]]), "Guide Francais") || !strings.Contains(string(survivingRead.Values[ids["author"]]), authorDocID) {
		t.Fatalf("surviving fr entry lost title or link: %+v", survivingRead.Values)
	}
	afterDelivery := client.Get("/api/v2/articles").AssertOK()
	if !strings.Contains(afterDelivery.Body, "Guide Francais") {
		t.Fatalf("expected surviving fr document in Delivery API after en removal, got: %s", afterDelivery.Body)
	}

	// Audit log recorded locale.deleted event.
	page, err := auditactions.Search(client.Context(), auditactions.Filter{Event: "locale.deleted"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ResourceID != "en" {
		t.Fatalf("expected locale.deleted audit entry for en, got %+v", page.Items)
	}
}
