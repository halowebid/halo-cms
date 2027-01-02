package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestMixedLocaleDiscardPreservesDraftOnlyLocaleAndLinksScenario21(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)

	// Article type with localized title and a self/peer relation field.
	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "related", Label: "Related article", Kind: "relation", Constraints: &models.Constraints{
			TargetTypeKey: "articles", Cardinality: "one",
		}},
	})
	titleID := articlePT.Fields[0].ID
	relatedID := articlePT.Fields[1].ID

	// Create Target article (English A published, then modified to English B draft; French C is draft-only!).
	enAVals, _ := json.Marshal(map[string]any{titleID: "English Live A"})
	auth.Post("/dashboard/content/"+articlePT.ID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "locale": {"en"}, "operationId": {"s21-en-a"}, "changesJson": {string(enAVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articlePT.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	// Add self-reference on English A before publishing so published A self-references docID!
	enCur, _ := entries.Get(ctx, scope, articlePT.ID, docID, "en")
	selfRefVals, _ := json.Marshal(map[string]any{relatedID: docID})
	auth.Patch("/dashboard/content/"+articlePT.ID+"/"+docID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "locale": {"en"}, "expectedDraft": {enCur.DraftID}, "operationId": {"s21-self-ref"}, "changesJson": {string(selfRefVals)}, "clearJson": {"[]"},
	}).AssertValid()
	enCur, _ = entries.Get(ctx, scope, articlePT.ID, docID, "en")
	auth.Post("/dashboard/content/"+articlePT.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articlePT.CandidateID}, "locale": {"en"}, "expectedDraft": {enCur.DraftID}, "expectedPublished": {""},
	}).AssertValid()

	// Create a second article linking one-way to docID.
	linkerVals, _ := json.Marshal(map[string]any{titleID: "Incoming Linker", relatedID: docID})
	auth.Post("/dashboard/content/"+articlePT.ID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "locale": {"en"}, "operationId": {"s21-linker"}, "changesJson": {string(linkerVals)}, "clearJson": {"[]"},
	}).AssertValid()

	// Edit English to uncommitted draft B, and create draft-only French C (never published).
	enPub, _ := entries.Get(ctx, scope, articlePT.ID, docID, "en")
	enBVals, _ := json.Marshal(map[string]any{titleID: "English Draft B"})
	auth.Patch("/dashboard/content/"+articlePT.ID+"/"+docID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "locale": {"en"}, "expectedDraft": {enPub.DraftID}, "operationId": {"s21-en-b"}, "changesJson": {string(enBVals)}, "clearJson": {"[]"},
	}).AssertValid()

	frCVals, _ := json.Marshal(map[string]any{titleID: "French Draft-Only C"})
	auth.Patch("/dashboard/content/"+articlePT.ID+"/"+docID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "locale": {"fr"}, "expectedDraft": {""}, "operationId": {"s21-fr-c"}, "changesJson": {string(frCVals)}, "clearJson": {"[]"},
	}).AssertValid()

	// 1. Discard French C alone -> refused, and French C is NOT deleted!
	auth.Post("/dashboard/content/"+articlePT.ID+"/"+docID+"/discard-locales", url.Values{
		"schemaRevision": {articlePT.CandidateID}, "localesCsv": {"fr"},
	}).AssertInvalid("form")

	frStillThere, err := entries.Get(ctx, scope, articlePT.ID, docID, "fr")
	if err != nil || frStillThere.DraftID == "" || !strings.Contains(string(frStillThere.Values[titleID]), "French Draft-Only C") {
		t.Fatalf("expected French draft-only C to survive refused discard, got err=%v vals=%+v", err, frStillThere.Values)
	}

	// 2. Mixed discard across English and French: English resets B -> A, French C survives untouched!
	mixedRes := auth.PostJSON("/dashboard/content/"+articlePT.ID+"/"+docID+"/discard-locales", map[string]any{
		"schemaRevision": articlePT.CandidateID,
		"localesCsv":     "en,fr",
	}).AssertOK()
	var res entries.DiscardLocalesResult
	if err := json.Unmarshal([]byte(mixedRes.Body), &res); err != nil {
		t.Fatalf("decode mixed discard result: %v body=%s", err, mixedRes.Body)
	}
	if len(res.DiscardedLocales) != 1 || res.DiscardedLocales[0] != "en" || len(res.SkippedLocales) != 1 || res.SkippedLocales[0] != "fr" {
		t.Fatalf("expected discarded=[en] skipped=[fr], got %+v", res)
	}

	enAfter, _ := entries.Get(ctx, scope, articlePT.ID, docID, "en")
	if enAfter.PublicationState != "published" || !strings.Contains(string(enAfter.Values[titleID]), "English Live A") {
		t.Fatalf("expected English reset from B to A, got state=%q vals=%+v", enAfter.PublicationState, enAfter.Values)
	}
	frAfter, _ := entries.Get(ctx, scope, articlePT.ID, docID, "fr")
	if frAfter.DraftID == "" || !strings.Contains(string(frAfter.Values[titleID]), "French Draft-Only C") {
		t.Fatalf("expected French C to survive mixed discard, got draft=%q vals=%+v", frAfter.DraftID, frAfter.Values)
	}

	// 3. Incoming links AND self-reference to docID still resolve cleanly after replacing draft pointer!
	inverseRefs, err := entries.InverseReferences(ctx, scope, docID)
	if err != nil {
		t.Fatalf("inverse refs after discard: %v", err)
	}
	if len(inverseRefs) != 2 {
		t.Fatalf("expected both incoming linker and self-reference to still resolve (2 refs), got %+v", inverseRefs)
	}
}
