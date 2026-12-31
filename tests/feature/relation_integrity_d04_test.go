package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestRelationIntegrityReorderTargetDeleteAndPermissionIsolatedSuggestionsD04(t *testing.T) {
	client, authClient, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	adminScope := models.FullAccess("staff:" + admin.ID)

	// 1. Create Authors and Articles with one-to-many and many-to-many relations.
	authorPT := createAndActivateType(t, authClient, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	authorNameID := authorPT.Fields[0].ID

	createAuthor := func(op, name string) string {
		vals, _ := json.Marshal(map[string]any{authorNameID: name})
		authClient.Post("/dashboard/content/"+authorPT.ID, url.Values{
			"schemaRevision": {authorPT.CandidateID}, "operationId": {op}, "changesJson": {string(vals)}, "clearJson": {"[]"},
		}).AssertValid()
		var foundID string
		authClient.Get("/dashboard/content/" + authorPT.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			var list []models.Entry
			props.Where("entries", func(v []models.Entry) bool { list = v; return len(v) > 0 }).Etc()
			for _, item := range list {
				if item.Title == name {
					foundID = item.ID
				}
			}
		})
		if foundID == "" {
			t.Fatalf("author %q not created", name)
		}
		entry, _ := entries.Get(ctx, adminScope, authorPT.ID, foundID, "")
		authClient.Post("/dashboard/content/"+authorPT.ID+"/"+foundID+"/publish", url.Values{
			"schemaRevision": {authorPT.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""},
		}).AssertValid()
		return foundID
	}

	aliceID := createAuthor("d04-alice", "Alice SecretAuthor")
	bobID := createAuthor("d04-bob", "Bob SecretAuthor")
	carolID := createAuthor("d04-carol", "Carol SecretAuthor")

	articlePT := createAndActivateType(t, authClient, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "lead_author", Label: "Lead author", Kind: "relation", Constraints: &models.Constraints{
			TargetTypeKey: "authors", Cardinality: "one", InverseKey: "lead_articles", InverseCardinality: "many",
		}},
		{Key: "contributors", Label: "Contributors", Kind: "relation", Constraints: &models.Constraints{
			TargetTypeKey: "authors", Cardinality: "many", InverseKey: "contributions", InverseCardinality: "many",
		}},
	})
	ids := map[string]string{}
	for _, f := range articlePT.Fields {
		ids[f.Key] = f.ID
	}

	// Enable public delivery for both types so we can verify populated results & pagination totals.
	_, _ = delivery.SavePolicy(ctx, delivery.PolicyInput{
		TypeID: authorPT.ID, PublicRead: true, AllowedFields: []string{"name"}, APIVersion: 1,
	})
	_, _ = delivery.SavePolicy(ctx, delivery.PolicyInput{
		TypeID: articlePT.ID, PublicRead: true, AllowedFields: []string{"title", "lead_author", "contributors"}, APIVersion: 1,
	})

	// 2. Add links: lead=Alice, contributors=[Alice, Bob]. Read both ends!
	initVals, _ := json.Marshal(map[string]any{
		ids["title"]:        "Relations Deep Dive",
		ids["lead_author"]:  aliceID,
		ids["contributors"]: []string{aliceID, bobID},
	})
	authClient.Post("/dashboard/content/"+articlePT.ID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "operationId": {"d04-art-1"}, "changesJson": {string(initVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var artID string
	authClient.Get("/dashboard/content/" + articlePT.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { artID = v; return v != "" }).Etc()
	})

	checkInverse := func(targetID string, wantCount int, label string) {
		t.Helper()
		refs, err := entries.InverseReferences(ctx, adminScope, targetID)
		if err != nil {
			t.Fatalf("%s inverse refs: %v", label, err)
		}
		if len(refs) != wantCount {
			t.Fatalf("%s: expected %d inverse refs for %s, got %+v", label, wantCount, targetID, refs)
		}
	}
	checkInverse(aliceID, 1, "after add")
	checkInverse(bobID, 1, "after add")
	checkInverse(carolID, 0, "after add")

	// 3. Reorder contributors [Bob, Alice] and replace lead_author with Bob. Read both ends!
	artCur, _ := entries.Get(ctx, adminScope, articlePT.ID, artID, "")
	reorderVals, _ := json.Marshal(map[string]any{
		ids["lead_author"]:  bobID,
		ids["contributors"]: []string{bobID, aliceID},
	})
	authClient.Patch("/dashboard/content/"+articlePT.ID+"/"+artID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {artCur.DraftID}, "operationId": {"d04-art-reorder"}, "changesJson": {string(reorderVals)}, "clearJson": {"[]"},
	}).AssertValid()
	artAfterReorder, _ := entries.Get(ctx, adminScope, articlePT.ID, artID, "")
	var ordered []string
	_ = json.Unmarshal(artAfterReorder.Values[ids["contributors"]], &ordered)
	if len(ordered) != 2 || ordered[0] != bobID || ordered[1] != aliceID {
		t.Fatalf("expected reordered contributors [bob, alice], got %v", ordered)
	}

	// 4. Replace contributors with [Bob, Carol] (disconnecting Alice completely!). Read both ends!
	replaceVals, _ := json.Marshal(map[string]any{
		ids["contributors"]: []string{bobID, carolID},
	})
	authClient.Patch("/dashboard/content/"+articlePT.ID+"/"+artID, url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {artAfterReorder.DraftID}, "operationId": {"d04-art-replace"}, "changesJson": {string(replaceVals)}, "clearJson": {"[]"},
	}).AssertValid()
	checkInverse(aliceID, 0, "after disconnect alice")
	checkInverse(bobID, 1, "after replace")
	checkInverse(carolID, 1, "after replace")

	// Publish article and check populated order + relation filter pagination total.
	artBeforePub, _ := entries.Get(ctx, adminScope, articlePT.ID, artID, "")
	authClient.Post("/dashboard/content/"+articlePT.ID+"/"+artID+"/publish", url.Values{
		"schemaRevision": {articlePT.CandidateID}, "expectedDraft": {artBeforePub.DraftID}, "expectedPublished": {""},
	}).AssertValid()

	popRes := client.Get("/api/v2/articles/" + artID + "?populate[contributors][fields][0]=name").AssertOK()
	var popEnvelope struct {
		Data struct {
			Contributors []map[string]any `json:"contributors"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(popRes.Body), &popEnvelope); err != nil {
		t.Fatalf("decode populated: %v", err)
	}
	if len(popEnvelope.Data.Contributors) != 2 || popEnvelope.Data.Contributors[0]["documentId"] != bobID || popEnvelope.Data.Contributors[1]["documentId"] != carolID {
		t.Fatalf("expected populated contributors [bob, carol], got %+v", popEnvelope.Data.Contributors)
	}

	filterBobBefore := client.Get("/api/v2/articles?filters[contributors][name][$eq]=Bob%20SecretAuthor").AssertOK()
	filterBobBefore.AssertSee(`"total":1`).AssertSee(artID)

	// 5. Unpublish, trash, and permanently delete target Bob; inspect reverse links, populated results, and pagination totals!
	bobCur, _ := entries.Get(ctx, adminScope, authorPT.ID, bobID, "")
	authClient.Post("/dashboard/content/"+authorPT.ID+"/"+bobID+"/unpublish", url.Values{
		"schemaRevision": {authorPT.CandidateID}, "expectedDraft": {bobCur.DraftID}, "expectedPublished": {bobCur.PublishedID}, "mode": {"keep_draft"},
	}).AssertValid()
	bobUnpub, _ := entries.Get(ctx, adminScope, authorPT.ID, bobID, "")
	authClient.Post("/dashboard/content/"+authorPT.ID+"/"+bobID+"/trash", url.Values{
		"schemaRevision": {authorPT.CandidateID}, "expectedDraft": {bobUnpub.DraftID}, "operationId": {"d04-trash-bob"},
	}).AssertValid()

	// While Bob is trashed, relation filter MUST NOT match Bob (total: 0) and populate MUST omit Bob!
	filterBobTrashed := client.Get("/api/v2/articles?filters[contributors][name][$eq]=Bob%20SecretAuthor").AssertOK()
	filterBobTrashed.AssertSee(`"total":0`).AssertDontSee(artID)

	popAfterTrash := client.Get("/api/v2/articles/" + artID + "?populate[contributors][fields][0]=name").AssertOK()
	popAfterTrash.AssertSee(carolID).AssertDontSee(bobID)

	// Permanently delete Bob and verify reverse links for Bob are cleaned up while Carol remains intact.
	authClient.Delete("/dashboard/content/" + authorPT.ID + "/" + bobID + "/permanent?confirmId=" + bobID).AssertStatus(204)
	checkInverse(bobID, 0, "after permanent delete bob")
	checkInverse(carolID, 1, "carol intact after bob delete")

	// 6. D04 Permission isolation: Writer with Article access ONLY (NO Author access) must NOT get Author title suggestions!
	writerRole, err := models.CreateRole(ctx, models.Role{
		Key:           "article_writer_only",
		Name:          "Article Writer Only",
		ManageContent: true,
		ContentScope:  "all",
		AllowedTypes:  []string{"articles"},
	})
	if err != nil {
		t.Fatalf("create writer role: %v", err)
	}
	hashed, err := hash.Make(ctx, "writer-long-password-123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := models.CreatePasswordMember(ctx, models.User{
		Name: "Restricted Writer", Email: "writer@example.com", Password: hashed,
	}); err != nil {
		t.Fatalf("create writer member: %v", err)
	}
	writerUser, err := model.Query[models.User]().WhereEq("email", "writer@example.com").First(ctx)
	if err != nil {
		t.Fatalf("load writer user: %v", err)
	}
	if _, err := models.AssignRole(ctx, writerUser.ID, writerRole.ID); err != nil {
		t.Fatalf("assign writer role: %v", err)
	}

	writerClient := client.NewBrowser().ActingAs(&writerUser)
	createPage := writerClient.Get("/dashboard/content/" + articlePT.ID + "/create").AssertOK()
	createPage.AssertDontSee("Alice SecretAuthor").AssertDontSee("Carol SecretAuthor")

	editPage := writerClient.Get("/dashboard/content/" + articlePT.ID + "/" + artID + "/edit").AssertOK()
	editPage.AssertDontSee("Alice SecretAuthor").AssertDontSee("Carol SecretAuthor")
}
