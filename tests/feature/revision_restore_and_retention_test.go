package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestRevisionRestoreHandlesSchemaDriftDeletedRelationAndSnapshotRetention(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	scope := models.FullAccess(admin.Email)

	authorType := createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	authorVals, _ := json.Marshal(map[string]any{authorType.Fields[0].ID: "Transient Author"})
	auth.Post("/dashboard/content/"+authorType.ID, url.Values{
		"schemaRevision": {authorType.CandidateID}, "operationId": {"d14-auth-1"}, "changesJson": {string(authorVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var authorID string
	auth.Get("/dashboard/content/" + authorType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { authorID = v; return v != "" }).Etc()
	})

	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "code", Label: "Shared Code", Kind: "text"},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one"}},
	})
	ids := map[string]string{}
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
	}

	// 1. Seed V1 with title, shared code, and author relation, then publish V1 and add FR locale!
	v1Vals, _ := json.Marshal(map[string]any{
		ids["title"]:  "Version One Title",
		ids["code"]:   "CODE-V1",
		ids["author"]: authorID,
	})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {"d14-v1"}, "changesJson": {string(v1Vals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	enV1, err := entries.Get(client.Context(), scope, articleType.ID, docID, "en")
	if err != nil {
		t.Fatal(err)
	}
	v1RevID := enV1.DraftID

	// Create FR variant while EN is on V1.
	frVals, _ := json.Marshal(map[string]any{ids["title"]: "Titre Francais Intact"})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "operationId": {"d14-fr-1"}, "changesJson": {string(frVals)}, "clearJson": {"[]"},
	}).AssertValid()

	// Update EN to V2 (clearing author relation & changing title + shared code) and publish V2!
	v2Vals, _ := json.Marshal(map[string]any{
		ids["title"]: "Version Two Published",
		ids["code"]:  "CODE-V2",
	})
	v2Clear, _ := json.Marshal([]string{ids["author"]})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "expectedDraft": {v1RevID},
		"operationId": {"d14-v2"}, "changesJson": {string(v2Vals)}, "clearJson": {string(v2Clear)},
	}).AssertValid()
	enV2, err := entries.Get(client.Context(), scope, articleType.ID, docID, "en")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision":    {articleType.CandidateID},
		"locale":            {"en"},
		"expectedDraft":     {enV2.DraftID},
		"expectedPublished": {enV2.PublishedID},
	}).AssertValid()

	// Simulate schema drift on historical V1 (a legacy field present in V1 that no longer exists in the active schema).
	var v1Payload map[string]any
	revRow, err := db.Table("content_revisions").Select("payload").WhereEq("id", v1RevID).First[struct {
		Payload string `db:"payload"`
	}](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal([]byte(revRow.Payload), &v1Payload)
	v1Payload["removed_legacy_field_id"] = "old removed field value"
	patchedV1, _ := json.Marshal(v1Payload)
	if _, err := db.Table("content_revisions").WhereEq("id", v1RevID).Update(client.Context(), db.Values{"payload": string(patchedV1)}); err != nil {
		t.Fatal(err)
	}

	// Trash and permanently delete the referenced author so V1's relation target is completely gone!
	authEntry, err := entries.Get(client.Context(), scope, authorType.ID, authorID, "")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+authorType.ID+"/"+authorID+"/trash", url.Values{
		"schemaRevision": {authorType.CandidateID}, "expectedDraft": {authEntry.DraftID}, "operationId": {"d14-trash-auth"},
	}).AssertValid()
	auth.Delete("/dashboard/content/" + authorType.ID + "/" + authorID + "/permanent?confirmId=" + authorID).AssertStatus(204)

	// 2. Restore V1 (containing removed field + permanently deleted author relation + shared CODE-V1)!
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/revisions/"+v1RevID+"/restore", url.Values{
		"schemaRevision": {articleType.CandidateID},
		"locale":         {"en"},
		"expectedDraft":  {enV2.DraftID},
		"operationId":    {"d14-restore-v1"},
	}).AssertValid()

	// Verify restored draft has V1 title + CODE-V1, pruned dead author relation, and remains draft-only (published V2 untouched)!
	enAfter, err := entries.Get(client.Context(), scope, articleType.ID, docID, "en")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(enAfter.Values[ids["title"]]), "Version One Title") ||
		!strings.Contains(string(enAfter.Values[ids["code"]]), "CODE-V1") {
		t.Fatalf("expected restored V1 title and shared code, got %+v", enAfter.Values)
	}
	if len(enAfter.Values[ids["author"]]) > 0 {
		t.Fatalf("deleted relation target should have been pruned on restore, got %s", enAfter.Values[ids["author"]])
	}
	if enAfter.PublicationState != "modified" || enAfter.PublishedID != enV2.DraftID {
		t.Fatalf("restore must update draft only without overwriting published V2, got state=%q pub=%q", enAfter.PublicationState, enAfter.PublishedID)
	}

	// Verify FR locale kept its localized title intact while seeing restored shared CODE-V1!
	frAfter, err := entries.Get(client.Context(), scope, articleType.ID, docID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(frAfter.Values[ids["title"]]), "Titre Francais Intact") ||
		!strings.Contains(string(frAfter.Values[ids["code"]]), "CODE-V1") {
		t.Fatalf("unexpected FR values after EN restore: %+v", frAfter.Values)
	}

	// Audit trail recorded entry.revision_restored with pruned author field!
	auditPage, err := auditactions.Search(client.Context(), auditactions.Filter{Event: "entry.revision_restored"})
	if err != nil || len(auditPage.Items) != 1 {
		t.Fatalf("expected 1 entry.revision_restored audit entry, got %+v (err=%v)", auditPage.Items, err)
	}

	// 3. Snapshot retention expiry (D14): advance clock 40 days, add a fresh draft V4, then prune >30 days!
	client.Travel(40 * 24 * time.Hour)
	v4Vals, _ := json.Marshal(map[string]any{ids["title"]: "Fresh Draft V4"})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "expectedDraft": {enAfter.DraftID},
		"operationId": {"d14-v4"}, "changesJson": {string(v4Vals)}, "clearJson": {"[]"},
	}).AssertValid()

	pruneResp := auth.PostJSON("/dashboard/revisions/prune", map[string]any{
		"retentionDays": 30,
	}).AssertOK()
	var pruneOut struct {
		Pruned int64 `json:"pruned"`
	}
	_ = json.Unmarshal([]byte(pruneResp.Body), &pruneOut)
	// V1 and the restored-V1 intermediate revision are >30d old and unreferenced, while published V2, FR draft, and current V4 MUST survive!
	if pruneOut.Pruned < 2 {
		t.Fatalf("expected >=2 expired historical snapshots pruned, got %d", pruneOut.Pruned)
	}
	// Current draft V4 and published V2 remain 100% intact!
	currentAfterPrune, err := entries.Get(client.Context(), scope, articleType.ID, docID, "en")
	if err != nil {
		t.Fatalf("current draft should remain intact after snapshot expiry: %v", err)
	}
	if !strings.Contains(string(currentAfterPrune.Values[ids["title"]]), "Fresh Draft V4") {
		t.Fatalf("unexpected current draft after pruning: %+v", currentAfterPrune.Values)
	}
	pubStillExists, err := db.Table("content_revisions").WhereEq("id", enV2.DraftID).Exists(client.Context())
	if err != nil || !pubStillExists {
		t.Fatal("published snapshot must NEVER be removed by revision retention pruning")
	}
}
