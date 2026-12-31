package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/actions/entries"
	ptactions "github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestExplicitFieldRenameMigrationPreservesDataLayoutAndSecurity(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "headline", Label: "Headline", Kind: "text", Required: true, Unique: true},
		{Key: "summary", Label: "Summary", Kind: "text"},
		{Key: "secret_note", Label: "Secret Note", Kind: "text"},
	})
	ids := map[string]string{}
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
	}

	// Configure Delivery Policy, saved layout, and restricted role denying articles.secret_note.
	auth.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId":           {articleType.ID},
		"publicRead":       {"true"},
		"allowedFieldsCsv": {"headline,summary"},
		"privateFieldsCsv": {"secret_note"},
		"apiVersion":       {"1"},
	}).AssertValid()
	auth.PutJSON("/dashboard/post-types/"+articleType.ID+"/layout", map[string]any{
		"listColumnsCsv":       "headline,summary",
		"defaultSort":          "title_asc",
		"pageSize":             25,
		"relationDisplayField": "headline",
		"fieldWidthsJson":      `{"headline":"half","summary":"half"}`,
	}).AssertOK()

	restrictedRole, err := models.CreateRole(client.Context(), models.Role{
		Key:           "public-editor",
		Name:          "Public Editor",
		ManageContent: true,
		ContentScope:  "all",
		AllowedTypes:  []string{"articles"},
		DeniedFields:  []string{"articles.secret_note"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), "restricted-user-subject", restrictedRole.ID); err != nil {
		t.Fatal(err)
	}

	// Create and publish an entry under original keys.
	vals, _ := json.Marshal(map[string]any{
		ids["headline"]:    "Original Story",
		ids["summary"]:     "Keep this summary",
		ids["secret_note"]: "Top Secret Value",
	})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"ren-art-1"}, "changesJson": {string(vals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})
	entryBefore, err := entries.Get(client.Context(), models.FullAccess(admin.Email), articleType.ID, docID, "")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision":    {articleType.CandidateID},
		"expectedDraft":     {entryBefore.DraftID},
		"expectedPublished": {entryBefore.PublishedID},
	}).AssertValid()

	revsBefore, err := db.Table("type_revisions").WhereEq("type_id", articleType.ID).Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	// 1. Occupied rename (Case 25): renaming headline -> summary MUST fail with zero partial schema mutation!
	auth.PostJSON("/dashboard/post-types/"+articleType.ID+"/fields/"+ids["headline"]+"/rename", map[string]any{
		"newKey": "summary",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Reserved system key MUST fail!
	auth.PostJSON("/dashboard/post-types/"+articleType.ID+"/fields/"+ids["headline"]+"/rename", map[string]any{
		"newKey": "status",
	}).AssertStatus(http.StatusUnprocessableEntity)

	revsAfterFailed, _ := db.Table("type_revisions").WhereEq("type_id", articleType.ID).Count(client.Context())
	if revsAfterFailed != revsBefore {
		t.Fatalf("failed occupied rename mutated type_revisions: before=%d after=%d", revsBefore, revsAfterFailed)
	}

	// 2. Explicit rename migration: headline -> article_title preserves field ID, stored data, layout, and Delivery API!
	renResp := auth.PostJSON("/dashboard/post-types/"+articleType.ID+"/fields/"+ids["headline"]+"/rename", map[string]any{
		"newKey": "article_title",
	}).AssertOK()
	var renResult ptactions.FieldRenameResult
	if err := json.Unmarshal([]byte(renResp.Body), &renResult); err != nil {
		t.Fatalf("decode rename result: %v", err)
	}
	if renResult.OldKey != "headline" || renResult.NewKey != "article_title" || renResult.FieldID != ids["headline"] {
		t.Fatalf("unexpected rename result: %+v", renResult)
	}

	// Delivery API serves the preserved value under the new API key `article_title` and still hides `secret_note`!
	deliveryResp := client.Get("/api/v2/articles").AssertOK()
	if !strings.Contains(deliveryResp.Body, `"article_title":"Original Story"`) || strings.Contains(deliveryResp.Body, `"headline"`) {
		t.Fatalf("expected renamed article_title in Delivery API, got: %s", deliveryResp.Body)
	}
	if strings.Contains(deliveryResp.Body, "Top Secret Value") {
		t.Fatalf("private field leaked after rename: %s", deliveryResp.Body)
	}

	// Saved post_type_layout automatically migrated from headline -> article_title!
	layoutResp := auth.Get("/dashboard/post-types/" + articleType.ID + "/layout").AssertOK()
	if !strings.Contains(layoutResp.Body, `"article_title"`) || !strings.Contains(layoutResp.Body, `"relationDisplayField":"article_title"`) {
		t.Fatalf("expected layout to follow renamed key, got: %s", layoutResp.Body)
	}

	// 3. Security preservation: renaming secret_note -> internal_memo must preserve role denial & Delivery privacy!
	auth.PostJSON("/dashboard/post-types/"+articleType.ID+"/fields/"+ids["secret_note"]+"/rename", map[string]any{
		"newKey": "internal_memo",
	}).AssertOK()

	restrictedScope, err := models.ResolveAccessScope(client.Context(), "restricted-user-subject", "staff:restricted", false)
	if err != nil {
		t.Fatal(err)
	}
	if restrictedScope.CanAccessField("articles", "internal_memo") {
		t.Fatal("renaming a denied field must NEVER bypass role field-level denial")
	}
	afterSecretRename := client.Get("/api/v2/articles").AssertOK()
	if strings.Contains(afterSecretRename.Body, "Top Secret Value") {
		t.Fatalf("renamed private field leaked in Delivery API: %s", afterSecretRename.Body)
	}

	// Audit log recorded both schema.field_renamed events.
	auditPage, err := auditactions.Search(client.Context(), auditactions.Filter{Event: "schema.field_renamed"})
	if err != nil {
		t.Fatal(err)
	}
	if len(auditPage.Items) != 2 {
		t.Fatalf("expected 2 schema.field_renamed audit events, got %d", len(auditPage.Items))
	}
}
