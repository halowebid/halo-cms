package feature_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/color"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"
)

func previewApproval(t *testing.T, client *laraveltest.Client, path string) url.Values {
	t.Helper()
	client.Post(path+"/preview", nil).AssertRedirect(path)
	var plan string
	client.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("detail", func(detail wpmigrations.SiteDetail) bool {
			if detail.LastReport == nil {
				return false
			}
			plan = detail.LastReport.PlanID
			return plan != "" && detail.LastReport.Mode == "dry_run"
		}).Etc()
	})
	return url.Values{"planId": {plan}}
}

func interruptReportWrite(t *testing.T, auth *laraveltest.Client, path string, approval url.Values) {
	t.Helper()
	if _, err := db.Exec(auth.Context(), "ALTER TABLE wp_migration_runs RENAME TO unavailable_runs"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec(auth.Context(), "ALTER TABLE unavailable_runs RENAME TO wp_migration_runs"); err != nil {
			t.Fatal(err)
		}
	}()
	auth.Post(path+"/run", approval).AssertStatus(http.StatusInternalServerError).AssertDontSee("wp_migration_runs")
}

func TestWordPressSnapshotMigrationDryRunExecuteRelationsAndIdempotency(t *testing.T) {
	client := migrationInstallation(t)

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	// Create localized Property destination post type matching the worked WordPress fixture.
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
		{Key: "price", Label: "Price", Kind: "decimal"},
		{Key: "available", Label: "Available", Kind: "boolean"},
		{Key: "rooms", Label: "Rooms", Kind: "repeater", Fields: []models.Field{
			{Key: "name", Label: "Room name", Kind: "text"},
		}},
		{Key: "viewings", Label: "Viewings", Kind: "repeater", Fields: []models.Field{
			{Key: "key", Label: "Viewing key", Kind: "text"},
		}},
		{Key: "related_properties", Label: "Related properties", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "properties", Cardinality: "many"}},
	})
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"},
		"localesJson": {`["en","fr"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()

	var propType models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { propType = value; return value.ID != "" }).Etc()
	})
	client.ActingAs(&admin).Post(postTypesPath+"/"+propType.ID+"/activations", url.Values{
		"candidateId": {propType.CandidateID}, "activeId": {""},
	}).AssertValid()

	// Upload the repository's synthetic WordPress snapshot fixture.
	snapshotBytes, err := os.ReadFile(filepath.Join("..", "fixtures", "wordpress", "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join("..", "fixtures", "wordpress", "media.json"))
	if err != nil {
		t.Fatal(err)
	}
	var snapshot map[string]json.RawMessage
	if err := json.Unmarshal(snapshotBytes, &snapshot); err != nil {
		t.Fatal(err)
	}
	snapshot["media_manifest"] = manifest
	snapshotBytes, err = json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Upload("/dashboard/migrations/wordpress", url.Values{
		"name": {"North Site 7"},
	}, webtest.File{
		Field:   "file",
		Name:    "snapshot.json",
		Content: snapshotBytes,
	}).AssertValid().AssertOK()

	var sites []models.WPMigrationSite
	client.ActingAs(&admin).Get("/dashboard/migrations/wordpress").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("sites", func(value []models.WPMigrationSite) bool { sites = value; return len(value) == 1 }).Etc()
	})
	if len(sites) != 1 {
		t.Fatal("expected one uploaded snapshot")
	}
	siteID := sites[0].ID

	client.CommandArgs([]string{"wordpress:rehearse", "--", siteID}).AssertSuccessful().
		AssertOutputContains("create=4 update=0 skip=0 errors=0").AssertOutputContains("fingerprint=")
	client.AssertDatabaseCount("documents", 0)
	client.AssertDatabaseCount("wp_migration_records", 0)
	client.Command("wordpress:rehearse missing-site").AssertFailed()

	// Dry-run preview reports 4 records to create and creates 0 CMS entries.
	client.ActingAs(&admin).Post("/dashboard/migrations/wordpress/"+siteID+"/preview", nil).AssertRedirect("/dashboard/migrations/wordpress/" + siteID)
	var previewDetail wpmigrations.SiteDetail
	client.ActingAs(&admin).Get("/dashboard/migrations/wordpress/" + siteID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("detail", func(value wpmigrations.SiteDetail) bool { previewDetail = value; return value.LastReport != nil }).Etc()
	})
	if previewDetail.LastReport.Mode != "dry_run" || previewDetail.LastReport.CreatedCount != 4 || previewDetail.LastReport.ErrorCount != 0 {
		t.Fatalf("unexpected dry-run report: %+v", previewDetail.LastReport)
	}
	client.ActingAs(&admin).Get("/dashboard/content/" + propType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { return len(value) == 0 }).Etc()
	})

	mappingPath := "/dashboard/migrations/wordpress/" + siteID + "/mapping"
	for _, issue := range []string{"unknown transform", "unknown table", "unknown column", "duplicate field", "unknown source"} {
		rule := previewDetail.Mapping.Types[0]
		rule.Fields = slices.Clone(rule.Fields)
		for i, field := range rule.Fields {
			if field.Transform != "custom_table_join" {
				continue
			}
			switch issue {
			case "unknown transform":
				rule.Fields[i].Transform = "execute"
			case "unknown table":
				rule.Fields[i].TableName = "not_in_snapshot"
				rule.Fields[i].SourcePath = "table.not_in_snapshot"
			case "unknown column":
				rule.Fields[i].JoinColumn = "not_in_snapshot"
			case "duplicate field":
				rule.Fields = append(rule.Fields, field)
			case "unknown source":
				rule.Fields[0].SourcePath = "meta.not_in_snapshot"
			}
		}
		raw, err := json.Marshal(wpmigrations.MigrationMapping{Types: []wpmigrations.TypeMappingRule{rule}})
		if err != nil {
			t.Fatal(err)
		}
		client.ActingAs(&admin).Patch(mappingPath, url.Values{"mappingJson": {string(raw)}}).AssertInvalid("form")
	}

	// Execute migration: creates 3 EN properties + 1 FR translation attached to Garden House + resolves related_properties!
	path := "/dashboard/migrations/wordpress/" + siteID
	auth := client.ActingAs(&admin)
	auth.Post(path+"/run", nil).AssertInvalid("planId")
	auth.Post(path+"/run", url.Values{"planId": {"stale"}}).AssertInvalid("form")
	client.AssertDatabaseCount("documents", 0)
	approval := url.Values{"planId": {previewDetail.LastReport.PlanID}}
	interruptReportWrite(t, auth, path, approval)
	for _, table := range []string{"documents", "document_variants", "wp_migration_records", "content_revisions", "revision_references"} {
		client.AssertDatabaseCount(table, 0)
	}
	client.AssertDatabaseCount("wp_migration_runs", 2)
	auth.Get(path).AssertProp("detail.lastReport.planId", approval.Get("planId")).AssertProp("detail.lastReport.mode", "dry_run")

	// Retry with the original request, as if the response never reached the operator.
	auth.Post(path+"/run", approval).AssertRedirect(path)
	auth.Post(path+"/run", approval).AssertInvalid("form").AssertInvalidMessage("form", "invalid content: This plan has already run. Review the saved report before starting another import.")
	assertSingleBatch := func() {
		t.Helper()
		client.AssertDatabaseCount("documents", 3)
		client.AssertDatabaseCount("document_variants", 4)
		client.AssertDatabaseCount("wp_migration_records", 4)
		client.AssertDatabaseCount("content_revisions", 5)
		client.AssertDatabaseCount("revision_references", 2)
	}
	assertSingleBatch()
	client.AssertDatabaseCount("wp_migration_runs", 3)
	auth.Get(path).AssertProp("detail.lastReport.planId", approval.Get("planId")).AssertProp("detail.lastReport.mode", "execute")
	var execDetail wpmigrations.SiteDetail
	client.ActingAs(&admin).Get("/dashboard/migrations/wordpress/" + siteID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("detail", func(value wpmigrations.SiteDetail) bool { execDetail = value; return value.LastReport != nil }).Etc()
	})
	if execDetail.LastReport.Mode != "execute" || execDetail.LastReport.CreatedCount != 4 || execDetail.LastReport.ErrorCount != 0 {
		t.Fatalf("unexpected execute report: %+v", execDetail.LastReport)
	}

	// Verify 3 logical documents exist in Properties workspace (424 attached as FR locale variant of 421!).
	var imported []models.Entry
	client.ActingAs(&admin).Get("/dashboard/content/" + propType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { imported = value; return len(value) == 3 }).Etc()
	})

	var gardenID string
	for _, item := range imported {
		if item.Title == "Garden House" {
			gardenID = item.ID
		}
	}
	if gardenID == "" {
		t.Fatalf("expected Garden House entry, got %+v", imported)
	}

	// Verify French translation variant and resolved relation references on Garden House!
	var gardenFR models.Entry
	client.ActingAs(&admin).Get("/dashboard/content/" + propType.ID + "/" + gardenID + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { gardenFR = value; return value.Locale == "fr" }).Etc()
	})
	ids := map[string]string{}
	for _, f := range propType.Fields {
		ids[f.Key] = f.ID
	}
	var frTitle string
	_ = json.Unmarshal(gardenFR.Values[ids["title"]], &frTitle)
	if frTitle != "Maison Jardin" {
		t.Fatalf("expected French translation title 'Maison Jardin', got %q", frTitle)
	}
	var relIDs []string
	_ = json.Unmarshal(gardenFR.Values[ids["related_properties"]], &relIDs)
	if len(relIDs) != 2 {
		t.Fatalf("expected 2 resolved related_properties document IDs, got %+v", relIDs)
	}

	// Re-running migration is idempotent (0 created, 4 skipped).
	rerun := previewApproval(t, auth, path)
	auth.Post(path+"/run", rerun).AssertRedirect(path)
	assertSingleBatch()
	var rerunDetail wpmigrations.SiteDetail
	client.ActingAs(&admin).Get("/dashboard/migrations/wordpress/" + siteID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("detail", func(value wpmigrations.SiteDetail) bool { rerunDetail = value; return value.LastReport != nil }).Etc()
	})
	if rerunDetail.LastReport.CreatedCount != 0 || rerunDetail.LastReport.SkippedCount != 4 {
		t.Fatalf("expected idempotent rerun (0 created, 4 skipped), got %+v", rerunDetail.LastReport)
	}

	// A source-only edit must advance the baseline after relation resolution.
	syncTitle := func(title string) {
		t.Helper()
		source := strings.Replace(string(snapshotBytes), `"Garden House"`, `"`+title+`"`, 1)
		auth.Post(path+"/sync", url.Values{"sourceText": {source}}).AssertRedirect(path)
	}
	gardenPath := "/dashboard/content/" + propType.ID + "/" + gardenID
	syncTitle("Garden House Revised")
	sourceOnly := previewApproval(t, auth, path)
	auth.Post(path+"/run", sourceOnly).AssertRedirect(path)
	var garden models.Entry
	auth.Get(gardenPath + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { garden = value; return value.Title == "Garden House Revised" }).Etc()
	})
	syncTitle("Upstream Garden")
	beforeEdit := previewApproval(t, auth, path)
	changes, _ := json.Marshal(map[string]string{ids["title"]: "Local Garden"})
	auth.Patch(gardenPath, url.Values{
		"schemaRevision": {propType.CandidateID}, "expectedDraft": {garden.DraftID}, "operationId": {"localGardenEdit000001"}, "locale": {"en"}, "changesJson": {string(changes)}, "clearJson": {"[]"},
	}).AssertValid()
	auth.Post(path+"/run", beforeEdit).AssertInvalid("form")
	client.CommandArgs([]string{"wordpress:rehearse", "--", siteID}).AssertFailed().
		AssertOutputContains("create=0 update=0 skip=3 errors=1")
	conflictPlan := previewApproval(t, auth, path)
	for _, mode := range []string{"dry_run", "execute"} {
		if mode == "execute" {
			auth.Post(path+"/run", conflictPlan).AssertRedirect(path)
		}
		auth.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("detail", func(detail wpmigrations.SiteDetail) bool {
				rerunDetail = detail
				report := detail.LastReport
				return report != nil && report.Mode == mode && report.ErrorCount == 1 && report.Records[0].Action == "conflict" && report.Records[0].Title == "Upstream Garden"
			}).Etc()
		})
		auth.Get(gardenPath+"/edit").AssertProp("entry.title", "Local Garden")
	}

	assertReportCleared := func(runCount int) {
		t.Helper()
		client.ActingAs(&admin).Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("detail", func(detail wpmigrations.SiteDetail) bool {
				return detail.LastReport == nil && len(detail.Runs) == runCount
			}).Etc()
		})
	}
	client.ActingAs(&admin).Post(path+"/sync", url.Values{"sourceText": {string(snapshotBytes)}}).AssertRedirect(path)
	assertReportCleared(len(rerunDetail.Runs))
	stale := previewApproval(t, auth, path)
	client.ActingAs(&admin).Patch(path+"/mapping", url.Values{"mappingJson": {`{"types":[]}`}}).AssertRedirect(path)
	assertReportCleared(len(rerunDetail.Runs) + 1)
	auth.Post(path+"/run", stale).AssertInvalid("form")
}

func migrationArticleType(t *testing.T) (*laraveltest.Client, models.PostType) {
	t.Helper()
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	return installMigrationArticleType(t, client)
}

func installMigrationArticleType(t *testing.T, client *laraveltest.Client, extra ...models.Field) (*laraveltest.Client, models.PostType) {
	t.Helper()
	const password = "sufficiently long password"
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Blog Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	fieldsJSON, _ := json.Marshal(append([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
		{Key: "body", Label: "Body", Kind: "richtext", Required: true, Constraints: &models.Constraints{EditorPreset: "article"}},
	}, extra...))
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	return client.ActingAs(&admin), pt
}

func batchArticles(count int) []string {
	var posts []string
	for id := 1; id <= count; id++ {
		posts = append(posts, fmt.Sprintf(`{"id":%[1]d,"type":"post","title":"Article %[1]d","slug":"article-%[1]d","status":"publish","content":"<p>Body</p>"}`, id))
	}
	return posts
}

func batchSite(t *testing.T, auth *laraveltest.Client, posts []string) string {
	t.Helper()
	source := `{"installation":"batch","sites":[{"blog_id":1,"posts":[` + strings.Join(posts, ",") + `]}]}`
	const base = "/dashboard/migrations/wordpress"
	auth.Post(base, url.Values{"name": {"Batch"}, "sourceText": {source}}).AssertValid()
	sites, err := wpmigrations.ListSites(auth.Context())
	if err != nil || len(sites) != 1 {
		t.Fatalf("missing site: %v", err)
	}
	return sites[0].ID
}

func pausedBatch(t *testing.T, auth *laraveltest.Client, path string, expectedErrors int) url.Values {
	t.Helper()
	var id string
	auth.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("detail.lastReport", func(report wpmigrations.MigrationReport) bool {
			id = report.PlanID
			return report.Mode == "paused" && report.ErrorCount == expectedErrors && id != ""
		}).Etc()
	})
	return url.Values{"planId": {id}, "operation": {"batch"}}
}

func relatedArticleMigration(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	auth, _ := installMigrationArticleType(t, client, models.Field{
		Key: "related", Label: "Related", Kind: "relation",
		Constraints: &models.Constraints{TargetTypeKey: "articles", Cardinality: "many"},
	})
	return auth
}

func TestWordPressBatchMissingRelationTargets(t *testing.T) {
	auth := relatedArticleMigration(t)
	posts := batchArticles(27)
	posts[0] = strings.TrimSuffix(posts[0], "}") + `,"meta":{"related":[2,28]}}`
	posts[1] = strings.TrimSuffix(posts[1], "}") + `,"meta":{"related":[27]}}`
	posts[26] = strings.Replace(posts[26], `"publish"`, `"trash"`, 1)
	path := "/dashboard/migrations/wordpress/" + batchSite(t, auth, posts)
	checkBlocked := func() {
		t.Helper()
		auth.Get(path).AssertProp("detail.lastReport.errorCount", 2).
			AssertProp("detail.lastReport.records.0.action", "error").
			AssertProp("detail.lastReport.records.0.diagnostics.0", "Referenced WordPress post ID 28 is not present in snapshot.").
			AssertProp("detail.lastReport.records.1.action", "error").
			AssertProp("detail.lastReport.records.1.diagnostics.0", "Referenced WordPress post ID 27 is not mapped to articles.")
	}
	first := previewApproval(t, auth, path)
	checkBlocked()
	first.Set("operation", "batch")
	auth.Post(path+"/run", first).AssertValid().AssertRedirect(path)
	checkBlocked()
	auth.AssertDatabaseCount("documents", 23)
	auth.AssertDatabaseCount("revision_references", 0)
	auth.Post(path+"/run", pausedBatch(t, auth, path, 2)).AssertValid().AssertRedirect(path)
	checkBlocked()
	auth.AssertDatabaseCount("documents", 24)
	auth.AssertDatabaseCount("revision_references", 0)
	complete := batchArticles(28)
	copy(complete[:2], posts[:2])
	source := `{"installation":"batch","sites":[{"blog_id":1,"posts":[` + strings.Join(complete, ",") + `]}]}`
	auth.Post(path+"/sync", url.Values{"sourceText": {source}}).AssertValid().AssertRedirect(path)
	auth.Post(path+"/run", previewApproval(t, auth, path)).AssertValid().AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.errorCount", 0).AssertProp("detail.lastReport.skippedCount", 24)
	auth.AssertDatabaseCount("documents", 28)
	auth.AssertDatabaseCount("revision_references", 3)
}

func TestWordPressBatchCircularRelations(t *testing.T) {
	t.Run("resume", func(t *testing.T) { importCircularRelations(t, false) })
	t.Run("cancel and preview", func(t *testing.T) { importCircularRelations(t, true) })
}

func importCircularRelations(t *testing.T, cancelRemaining bool) {
	t.Helper()
	auth := relatedArticleMigration(t)
	posts := batchArticles(26)
	for i := range posts {
		posts[i] = strings.TrimSuffix(posts[i], "}") + fmt.Sprintf(`,"meta":{"related":[%d]}}`, 26-i)
	}
	path := "/dashboard/migrations/wordpress/" + batchSite(t, auth, posts)
	first := previewApproval(t, auth, path)
	first.Set("operation", "batch")
	auth.Post(path+"/run", first).AssertValid().AssertRedirect(path)
	auth.AssertDatabaseCount("documents", 25)
	auth.AssertDatabaseCount("revision_references", 0)
	second := pausedBatch(t, auth, path, 0)
	interruptReportWrite(t, auth, path, second)
	auth.AssertDatabaseCount("content_revisions", 25)
	auth.AssertDatabaseCount("revision_references", 0)
	auth.Post(path+"/run", second).AssertValid().AssertRedirect(path)
	auth.Post(path+"/run", second).AssertInvalid("form")
	auth.AssertDatabaseCount("revision_references", 25)
	auth.Get(path).AssertProp("detail.lastReport.records.25.pendingRelations", true)
	if cancelRemaining {
		cancel := pausedBatch(t, auth, path, 0)
		cancel.Set("operation", "cancel")
		auth.Post(path+"/run", cancel).AssertValid().AssertRedirect(path)
		fresh := previewApproval(t, auth, path)
		auth.Get(path).AssertProp("detail.lastReport.updatedCount", 1).AssertProp("detail.lastReport.skippedCount", 25)
		fresh.Set("operation", "batch")
		auth.Post(path+"/run", fresh).AssertValid().AssertRedirect(path)
	}
	auth.Post(path+"/run", pausedBatch(t, auth, path, 0)).AssertValid().AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.mode", "execute").AssertProp("detail.lastReport.errorCount", 0)
	type imported struct {
		DocumentID string `db:"document_id"`
		DraftID    string `db:"last_draft_id"`
	}
	var pair []imported
	for _, id := range []string{"1", "26"} {
		row, err := db.Table("wp_migration_records").WhereEq("source_id", id).Select("document_id", "last_draft_id").First[imported](auth.Context())
		if err != nil {
			t.Fatal(err)
		}
		pair = append(pair, row)
	}
	for i, source := range pair {
		auth.AssertDatabaseHas("revision_references", db.Values{"source_document_id": source.DocumentID, "target_document_id": pair[1-i].DocumentID, "revision_id": source.DraftID})
	}
	auth.Post(path+"/run", previewApproval(t, auth, path)).AssertValid().AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.skippedCount", 26)
	auth.AssertDatabaseCount("documents", 26)
	auth.AssertDatabaseCount("content_revisions", 52)
	auth.AssertDatabaseCount("revision_references", 26)
}

func TestWordPressBatchRejectsUnmappedTranslation(t *testing.T) {
	auth, _ := migrationArticleType(t)
	posts := append(batchArticles(25), `{"id":26,"type":"post","title":"Bonjour","slug":"bonjour","status":"publish","locale":"fr","translation_of":25}`)
	path := "/dashboard/migrations/wordpress/" + batchSite(t, auth, posts)
	approval := previewApproval(t, auth, path)
	approval.Set("operation", "batch")
	auth.Post(path+"/run", approval).AssertInvalidMessage("form", "invalid content: Map each translation to a non-default locale before importing batches.")
	auth.AssertDatabaseCount("documents", 0)
}

func TestWordPressBatchTranslation(t *testing.T) {
	client := migrationInstallation(t)
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.ActingAs(&admin)
	fields, err := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	auth.Post(postTypesPath, url.Values{
		"label": {"Post"}, "plural": {"Posts"}, "key": {"post"}, "kind": {"collection"},
		"localesJson": {`["en","fr"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fields)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()

	translation := `{"id":26,"type":"post","title":"Bonjour","slug":"bonjour","status":"publish","locale":"fr","translation_of":25}`
	posts := append([]string{translation}, batchArticles(25)...)
	path := "/dashboard/migrations/wordpress/" + batchSite(t, auth, posts)
	first := previewApproval(t, auth, path)
	first.Set("operation", "batch")
	auth.Post(path+"/run", first).AssertValid().AssertRedirect(path)
	auth.AssertDatabaseCount("documents", 25)
	auth.AssertDatabaseCount("document_variants", 25)
	var next string
	auth.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("detail.lastReport", func(report wpmigrations.MigrationReport) bool {
			next = report.PlanID
			return report.Mode == "paused" && report.TotalRecords == 25 && next != ""
		}).Etc()
	})
	auth.Post(path+"/run", url.Values{"planId": {next}, "operation": {"batch"}}).AssertValid().AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.errorCount", 0).AssertProp("detail.lastReport.createdCount", 26)
	auth.AssertDatabaseCount("documents", 25)
	auth.AssertDatabaseCount("document_variants", 26)
	type importedParent struct {
		DocumentID string `db:"document_id"`
	}
	parent, err := db.Table("wp_migration_records").WhereEq("source_id", "25").WhereEq("locale", "en").Select("document_id").First[importedParent](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth.AssertDatabaseHas("wp_migration_records", db.Values{"source_id": "26", "document_id": parent.DocumentID, "locale": "fr"})
}

func TestWordPressTranslationGroupsImportAndRejectDuplicates(t *testing.T) {
	client := migrationInstallation(t)
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.ActingAs(&admin)
	fields, err := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	auth.Post(postTypesPath, url.Values{
		"label": {"Post"}, "plural": {"Posts"}, "key": {"post"}, "kind": {"collection"},
		"localesJson": {`["en","fr"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fields)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()

	posts := batchArticles(12)
	posts = append(posts, posts[11])
	posts[2] = strings.Replace(posts[2], "Article 3", "Article 1", 1)
	source := `{"installation":"groups","sites":[{"blog_id":1,"prefix":"wp_","posts":[` + strings.Join(posts, ",") + `],"custom_tables":{"wp_icl_translations":[{"trid":10,"element_type":"post_post","element_id":1,"language_code":"en"},{"trid":10,"element_type":"post_post","element_id":2,"language_code":"fr"},
		{"trid":40,"element_type":"post_post","element_id":8,"language_code":"en"},
		{"trid":40,"element_type":"post_post","element_id":9,"language_code":"fr"},
		{"trid":40,"element_type":"post_post","element_id":10,"language_code":"fr"}
	]},"translation_groups":[
		{"plugin":"polylang","id":"50","members":[{"post_id":11,"language":"en"},{"post_id":12,"language":"fr"}]},
		{"plugin":"polylang","id":"20","members":[{"post_id":3,"language":"en"},{"post_id":4,"language":"fr"}]},{"plugin":"polylang","id":"30","members":[{"post_id":5,"language":"en"},{"post_id":6,"language":"fr"},{"post_id":7,"language":"fr"}]}]}]}`
	const base = "/dashboard/migrations/wordpress"
	auth.Post(base, url.Values{"name": {"Groups"}, "sourceText": {source}}).AssertValid()
	sites, err := wpmigrations.ListSites(auth.Context())
	if err != nil || len(sites) != 1 {
		t.Fatalf("missing site: %v", err)
	}
	path := base + "/" + sites[0].ID
	approval := previewApproval(t, auth, path)
	auth.Get(path).AssertProp("detail.lastReport.createdCount", 4).AssertProp("detail.lastReport.errorCount", 9)
	auth.Post(path+"/run", approval).AssertValid().AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.createdCount", 4).AssertProp("detail.lastReport.errorCount", 9)
	auth.AssertDatabaseCount("documents", 2)
	auth.AssertDatabaseCount("document_variants", 4)
	auth.AssertDatabaseCount("wp_migration_records", 4)
	type imported struct {
		DocumentID string `db:"document_id"`
	}
	for _, pair := range [][2]string{{"1", "2"}, {"3", "4"}} {
		parent, err := db.Table("wp_migration_records").WhereEq("source_id", pair[0]).WhereEq("locale", "en").Select("document_id").First[imported](auth.Context())
		if err != nil {
			t.Fatal(err)
		}
		if pair[0] == "3" {
			auth.AssertDatabaseMissing("wp_migration_records", db.Values{"source_id": "1", "document_id": parent.DocumentID})
		}
		auth.AssertDatabaseHas("wp_migration_records", db.Values{"source_id": pair[1], "locale": "fr", "document_id": parent.DocumentID})
	}
	for _, id := range []string{"5", "6", "7", "8", "9", "10", "11", "12"} {
		auth.AssertDatabaseMissing("wp_migration_records", db.Values{"source_id": id})
	}
	auth.Post(path+"/run", previewApproval(t, auth, path)).AssertValid().AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.skippedCount", 4).AssertProp("detail.lastReport.errorCount", 9)
	auth.AssertDatabaseCount("documents", 2)
}

func TestWordPressBatchProcessRestart(t *testing.T) {
	t.Setenv("INERTIA_SSR", "false")
	const committed = 73
	if database := os.Getenv("HALO_BATCH_RESTART_DB"); database != "" {
		client := openSetupDatabase(t, setupToken, database)
		_, err := wpmigrations.ExecuteMigration(client.Context(), models.FullAccess("admin@example.com"), wpmigrations.ImportRequest{
			SiteID: os.Getenv("HALO_BATCH_SITE"), PlanID: os.Getenv("HALO_BATCH_APPROVAL"), Operation: "batch",
		})
		if err != nil {
			t.Fatal(err)
		}
		// Exit after commit, before the HTTP handler can acknowledge the request.
		os.Exit(committed)
	}

	database := filepath.Join(t.TempDir(), "batch.sqlite")
	client := openSetupDatabase(t, setupToken, database)
	client.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertRedirect("/setup")
	auth, _ := installMigrationArticleType(t, client)
	siteID := batchSite(t, auth, batchArticles(26))
	path := "/dashboard/migrations/wordpress/" + siteID
	first := previewApproval(t, auth, path)
	first.Set("operation", "batch")
	worker := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestWordPressBatchProcessRestart$")
	worker.Env = append(os.Environ(), "HALO_BATCH_RESTART_DB="+database, "HALO_BATCH_SITE="+siteID, "HALO_BATCH_APPROVAL="+first.Get("planId"))
	output, err := worker.CombinedOutput()
	if worker.ProcessState == nil || worker.ProcessState.ExitCode() != committed {
		t.Fatalf("worker did not exit after commit: %v: %s", err, output)
	}

	reopened := openSetupDatabase(t, setupToken, database)
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(reopened.Context())
	if err != nil {
		t.Fatal(err)
	}
	operator := reopened.ActingAs(&admin)
	operator.Post(path+"/run", first).AssertInvalid("form")
	operator.AssertDatabaseCount("content_revisions", 25)
	operator.AssertDatabaseHas("wp_migration_runs", db.Values{"site_id": siteID, "status": "paused", "checkpoint": 25})
	var next string
	operator.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("detail.lastReport", func(report wpmigrations.MigrationReport) bool {
			next = report.PlanID
			return report.Mode == "paused" && report.TotalRecords == 25 && next != "" && next != first.Get("planId")
		}).Etc()
	})
	operator.Post(path+"/run", url.Values{"planId": {next}, "operation": {"batch"}}).AssertValid().AssertRedirect(path)
	operator.Get(path).AssertProp("detail.lastReport.mode", "execute").AssertProp("detail.lastReport.createdCount", 26)
	operator.AssertDatabaseCount("wp_migration_runs", 3)
	operator.AssertDatabaseHas("wp_migration_runs", db.Values{"site_id": siteID, "mode": "execute", "status": "completed", "checkpoint": 26})
	for _, table := range []string{"documents", "content_revisions", "wp_migration_records", "document_variants"} {
		operator.AssertDatabaseCount(table, 26)
	}
}

func TestWordPressBatchRecovery(t *testing.T) {
	auth, _ := migrationArticleType(t)
	path := "/dashboard/migrations/wordpress/" + batchSite(t, auth, batchArticles(51))
	checkpoint := func(count, processed int, mode string) url.Values {
		t.Helper()
		for _, table := range []string{"documents", "content_revisions", "wp_migration_records", "document_variants"} {
			auth.AssertDatabaseCount(table, count)
		}
		var id string
		auth.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("detail.lastReport", func(report wpmigrations.MigrationReport) bool {
				id = report.PlanID
				return id != "" && report.Mode == mode && report.TotalRecords == processed && len(report.Records) == processed
			}).Etc()
		})
		return url.Values{"planId": {id}, "operation": {"batch"}}
	}
	first := previewApproval(t, auth, path)
	first.Set("operation", "unknown")
	auth.Post(path+"/run", first).AssertInvalid("operation")
	first.Set("operation", "batch")
	auth.Post(path+"/run", first).AssertValid().AssertRedirect(path)
	auth.Post(path+"/run", first).AssertInvalid("form")
	second := checkpoint(25, 25, "paused")
	auth.Post(path+"/run", url.Values{"planId": {second.Get("planId")}}).AssertInvalid("form")
	interruptReportWrite(t, auth, path, second)
	if retry := checkpoint(25, 25, "paused"); retry.Get("planId") != second.Get("planId") {
		t.Fatal("failed batch consumed the saved approval")
	}
	auth.Post(path+"/run", second).AssertValid().AssertRedirect(path)
	third := checkpoint(50, 50, "paused")
	third.Set("operation", "cancel")
	auth.Post(path+"/run", third).AssertValid().AssertRedirect(path)
	auth.Post(path+"/run", checkpoint(50, 50, "cancelled")).AssertInvalid("form")
	fresh := previewApproval(t, auth, path)
	fresh.Set("operation", "batch")
	auth.Post(path+"/run", fresh).AssertValid().AssertRedirect(path)
	auth.Post(path+"/run", checkpoint(50, 25, "paused")).AssertValid().AssertRedirect(path)
	auth.Post(path+"/run", checkpoint(50, 50, "paused")).AssertValid().AssertRedirect(path)
	checkpoint(51, 51, "execute")
	auth.Get(path).AssertProp("detail.lastReport.createdCount", 1).AssertProp("detail.lastReport.skippedCount", 50)
}

func stagedGardenImage(t *testing.T, auth *laraveltest.Client) (models.MediaAsset, []byte, string) {
	t.Helper()
	png := tinyPNG(t, 4, 3, color.RGBA{R: 27, G: 45, B: 150, A: 255})
	auth.Upload("/dashboard/media/assets", url.Values{"name": {"Garden"}, "altText": {"Garden gate"}}, webtest.File{Field: "file", Name: "garden.png", Content: png}).AssertValid().AssertOK()
	var asset models.MediaAsset
	auth.Get("/dashboard/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("assets.0", func(value models.MediaAsset) bool { asset = value; return value.ID != "" }).Etc()
	})
	source := fmt.Sprintf(`{"installation":"garden","sites":[{"blog_id":7,"posts":[
 {"id":421,"type":"post","title":"Garden","slug":"garden","status":"publish","content":"<!-- wp:image --><figure><img src='https://fixture.invalid/garden.png' alt='Garden gate'></figure><!-- /wp:image -->"},
 {"id":94,"type":"attachment","attachment_url":"https://fixture.invalid/garden.png"}]}],
 "media_manifest":{"attachments":[{"id":94,"present":true,"assetId":"%s","sha256":"%x"}]}}`, asset.ID, sha256.Sum256(png))
	return asset, png, source
}

func TestWordPressBatchMediaRecovery(t *testing.T) {
	auth, _ := migrationArticleType(t)
	asset, png, source := stagedGardenImage(t, auth)
	posts := batchArticles(25)
	posts[0] = strings.Replace(posts[0], "<p>Body</p>", "<!-- wp:image --><figure><img src='https://fixture.invalid/garden.png' alt='Garden gate'></figure><!-- /wp:image -->", 1)
	source = strings.Replace(source, `"posts":[`, `"posts":[`+strings.Join(posts, ",")+",", 1)
	const base = "/dashboard/migrations/wordpress"
	auth.Post(base, url.Values{"name": {"Batch images"}, "sourceText": {source}}).AssertValid()
	sites, err := wpmigrations.ListSites(auth.Context())
	if err != nil || len(sites) != 1 {
		t.Fatalf("missing site: %v", err)
	}
	path := base + "/" + sites[0].ID
	first := previewApproval(t, auth, path)
	first.Set("operation", "batch")
	auth.Post(path+"/run", first).AssertValid().AssertRedirect(path)
	second := pausedBatch(t, auth, path, 0)
	stored, err := mediaactions.GetAsset(auth.Context(), asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	disk := storage.From(auth.Context())
	if err := disk.Delete(auth.Context(), stored.StoragePath); err != nil {
		t.Fatal(err)
	}
	auth.Post(path+"/run", second).AssertInvalid("form")
	if err := disk.Put(auth.Context(), stored.StoragePath, tinyPNG(t, 4, 3, color.RGBA{A: 255})); err != nil {
		t.Fatal(err)
	}
	auth.Post(path+"/run", second).AssertInvalid("form")
	auth.AssertDatabaseCount("content_revisions", 25)
	auth.AssertDatabaseCount("revision_media_references", 1)
	if err := disk.Put(auth.Context(), stored.StoragePath, png); err != nil {
		t.Fatal(err)
	}
	interruptReportWrite(t, auth, path, second)
	auth.AssertDatabaseCount("revision_media_references", 1)
	auth.Post(path+"/run", second).AssertValid().AssertRedirect(path)
	auth.Post(path+"/run", second).AssertInvalid("form")
	auth.Post(path+"/run", previewApproval(t, auth, path)).AssertValid().AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.skippedCount", 26)
	auth.AssertDatabaseCount("media_assets", 1)
	auth.AssertDatabaseCount("content_revisions", 26)
	auth.AssertDatabaseCount("revision_media_references", 2)
	if err := mediaactions.VerifyForPublication(auth.Context(), asset.ID, stored.SHA256); err != nil {
		t.Fatal(err)
	}
}

func TestWordPressStagedImageRecovery(t *testing.T) {
	auth, pt := migrationArticleType(t)
	asset, png, source := stagedGardenImage(t, auth)
	base := "/dashboard/migrations/wordpress"
	auth.Post(base, url.Values{"name": {"Garden images"}, "sourceText": {source}}).AssertValid().AssertOK()
	sites, err := wpmigrations.ListSites(auth.Context())
	if err != nil || len(sites) != 1 {
		t.Fatalf("missing site: %v", err)
	}
	path := base + "/" + sites[0].ID
	stored, err := mediaactions.GetAsset(auth.Context(), asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	disk := storage.From(auth.Context())
	beforeLoss := previewApproval(t, auth, path)
	if err := disk.Delete(auth.Context(), stored.StoragePath); err != nil {
		t.Fatal(err)
	}
	auth.Post(path+"/run", beforeLoss).AssertInvalid("form")
	missing := previewApproval(t, auth, path)
	auth.Get(path).AssertProp("detail.lastReport.errorCount", 1)
	auth.Post(path+"/run", missing).AssertRedirect(path)
	auth.AssertDatabaseCount("content_revisions", 0)
	auth.AssertDatabaseCount("revision_media_references", 0)
	if err := disk.Put(auth.Context(), stored.StoragePath, png); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		approval := previewApproval(t, auth, path)
		auth.Post(path+"/run", approval).AssertRedirect(path)
		auth.AssertDatabaseCount("media_assets", 1)
		auth.AssertDatabaseCount("content_revisions", 1)
		auth.AssertDatabaseCount("revision_media_references", 1)
		if i == 1 {
			auth.Get(path).AssertProp("detail.lastReport.skippedCount", 1)
		}
	}
	auth.Get("/dashboard/content/"+pt.ID).AssertProp("entries.0.title", "Garden")
	reviewed := previewApproval(t, auth, path)
	auth.Upload("/dashboard/media/assets/"+asset.ID+"/replace", nil, webtest.File{Field: "file", Name: "changed.png", Content: tinyPNG(t, 3, 3, color.RGBA{A: 255})}).AssertValid().AssertOK()
	auth.Post(path+"/run", reviewed).AssertInvalid("form")
	previewApproval(t, auth, path)
	auth.Get(path).AssertProp("detail.lastReport.errorCount", 1)
	auth.AssertDatabaseCount("content_revisions", 1)
}

func TestWordPressWXRGutenbergToLexicalMigration(t *testing.T) {
	auth, pt := migrationArticleType(t)
	wxr := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:wp="http://wordpress.org/export/1.2/" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel><title>Legacy Blog</title>
<item>
  <title>First Post</title>
  <wp:post_id>55</wp:post_id>
  <wp:post_name>first-post</wp:post_name>
  <wp:post_type>post</wp:post_type>
  <wp:status>publish</wp:status>
  <content:encoded><![CDATA[<!-- wp:heading {"level":2} --><h2>Intro</h2><!-- /wp:heading --><!-- wp:paragraph --><p>Migrated cleanly.</p><!-- /wp:paragraph -->]]></content:encoded>
</item>
</channel></rss>`

	auth.Post("/dashboard/migrations/wordpress", url.Values{
		"name":       {"Legacy Blog WXR"},
		"sourceText": {wxr},
	}).AssertValid()

	var sites []models.WPMigrationSite
	auth.Get("/dashboard/migrations/wordpress").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("sites", func(value []models.WPMigrationSite) bool { sites = value; return len(value) == 1 }).Etc()
	})

	path := "/dashboard/migrations/wordpress/" + sites[0].ID

	approval := previewApproval(t, auth, path)
	auth.Post(path+"/run", approval).AssertRedirect(path)

	var imported []models.Entry
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { imported = value; return len(value) == 1 }).Etc()
	})
	var full models.Entry
	auth.Get("/dashboard/content/" + pt.ID + "/" + imported[0].ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { full = value; return value.ID == imported[0].ID }).Etc()
	})
	bodyFieldID := pt.Fields[2].ID
	rendered, err := entries.RenderLexicalHTML(full.Values[bodyFieldID])
	if err != nil || rendered != "<h2>Intro</h2><p>Migrated cleanly.</p>" {
		t.Fatalf("expected converted Lexical HTML, got err=%v html=%q", err, rendered)
	}
}

func migrationInstallation(t *testing.T) *laraveltest.Client {
	t.Helper()
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Migration Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	return client
}

func TestWordPressMissingMediaBlocksOnlyAffectedProperty(t *testing.T) {
	client := migrationInstallation(t)
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.ActingAs(&admin)
	auth.Post(postTypesPath, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"},
		"fieldsJson": {`[{"key":"title","kind":"text","label":"Title","required":true}]`},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	const snapshot = `{"installation":"fixture","sites":[{"blog_id":7,"posts":[
		{"id":421,"type":"property","title":"Garden House","status":"publish"},
		{"id":422,"type":"property","title":"Lake House","status":"publish"}],
		"media_references":[{"id":94,"path":"property:421.rooms[0].photos[1]"},{"id":94,"path":"property:421.sections[2].image"}]}],
		"media_manifest":{"attachments":[{"id":94,"present":false}]}}`
	const base = "/dashboard/migrations/wordpress"
	auth.Upload(base, url.Values{"name": {"Missing garden photo"}}, webtest.File{Field: "file", Name: "site.json", Content: []byte(snapshot)}).AssertValid()
	var siteID string
	auth.Get(base).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("sites.0.id", func(id string) bool { siteID = id; return id != "" }).Etc()
	})
	path := base + "/" + siteID
	findings := []string{
		"Media attachment 94 is missing at property:421.rooms[0].photos[1].",
		"Media attachment 94 is missing at property:421.sections[2].image.",
	}
	var approval url.Values
	for _, action := range []string{"preview", "run"} {
		auth.Post(path+"/"+action, approval).AssertRedirect(path)
		auth.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("detail", func(detail wpmigrations.SiteDetail) bool {
				report := detail.LastReport
				if report == nil || report.ErrorCount != 1 || report.CreatedCount != 1 {
					return false
				}
				approval = url.Values{"planId": {report.PlanID}}
				for _, record := range report.Records {
					if record.SourceID == "421" {
						return record.Action == "error" && slices.Equal(record.Diagnostics, findings)
					}
				}
				return false
			}).Etc()
		})
		if action == "preview" {
			client.AssertDatabaseCount("documents", 0)
		}
	}
	client.AssertDatabaseCount("documents", 1)
	auth.Get("/dashboard/content/"+pt.ID).AssertProp("entries.0.title", "Lake House").AssertProp("entries.0.publicationState", "draft")
}

func TestWordPressCustomJoinBlocksAmbiguousChildren(t *testing.T) {
	client := migrationInstallation(t)
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.ActingAs(&admin)
	auth.Post(postTypesPath, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"},
		"fieldsJson": {`[
			{"key":"title","kind":"text","label":"Title","required":true},
			{"key":"rooms","kind":"repeater","label":"Rooms","fields":[{"key":"name","kind":"text","label":"Name"}]}
		]`},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	const snapshot = `{"installation":"fixture","sites":[{"blog_id":7,"posts":[
		{"id":421,"type":"property","title":"Duplicate key","status":"publish"},
		{"id":422,"type":"property","title":"Valid rooms","status":"publish"},
		{"id":423,"type":"property","title":"Missing key","status":"publish"},
		{"id":424,"type":"property","title":"No rooms","status":"publish"}],
		"custom_tables":{"rooms":[
			{"property_id":421,"key":"room-1","name":"Kitchen"},
			{"property_id":421,"id":"room-1","name":"Study"},
			{"property_id":422,"key":"room-1","name":"Bedroom"},
			{"property_id":422,"id":2,"name":"Living room"},
			{"property_id":423,"name":"Bathroom"},
			{"property_id":999,"key":"room-1","name":"Orphan"}
		]}}]}`
	const base = "/dashboard/migrations/wordpress"
	auth.Upload(base, url.Values{"name": {"Custom room keys"}}, webtest.File{Field: "file", Name: "site.json", Content: []byte(snapshot)}).AssertValid()
	var siteID string
	auth.Get(base).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("sites.0.id", func(id string) bool { siteID = id; return id != "" }).Etc()
	})
	path := base + "/" + siteID
	approval := previewApproval(t, auth, path)
	assertReport := func(mode string) {
		t.Helper()
		auth.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("detail.lastReport", func(report wpmigrations.MigrationReport) bool {
				if report.Mode != mode || report.TotalRecords != 4 || report.CreatedCount != 2 || report.ErrorCount != 2 || len(report.Joins) != 1 {
					return false
				}
				join := report.Joins[0]
				if join.Duplicates != 1 || join.Orphans != 1 || join.RootsBefore != 4 || join.RootsAfter != 4 || join.Unmatched != 1 {
					return false
				}
				findings := map[string]string{}
				for _, record := range report.Records {
					if record.Action == "error" && len(record.Diagnostics) == 1 {
						findings[record.SourceID] = record.Diagnostics[0]
					}
				}
				return findings["421"] == "rooms has duplicate child key room-1." && findings["423"] == "rooms row 5 has no key or ID."
			}).Etc()
		})
	}
	assertReport("dry_run")
	client.AssertDatabaseCount("documents", 0)
	auth.Post(path+"/run", approval).AssertRedirect(path)
	assertReport("execute")
	client.AssertDatabaseCount("documents", 2)
	client.AssertDatabaseCount("wp_migration_records", 2)

	approval = previewApproval(t, auth, path)
	renamed := strings.ReplaceAll(snapshot, `"property_id"`, `"listing_id"`)
	auth.Post(path+"/sync", url.Values{"sourceText": {renamed}}).AssertRedirect(path)
	const missingColumn = `Join column "property_id" is missing from table "rooms".`
	auth.Post(path+"/preview", nil).AssertInvalidMessage("form", "invalid content: "+missingColumn)
	auth.Post(path+"/run", approval).AssertInvalidMessage("form", "invalid content: "+missingColumn)
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"key":"mapping"`).AssertSee(`"readyForCutover":false`)

	var mapping wpmigrations.MigrationMapping
	auth.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("detail.mapping", func(value wpmigrations.MigrationMapping) bool {
			mapping = value
			return len(value.Types) == 1
		}).Etc()
	})
	for i, field := range mapping.Types[0].Fields {
		if field.TableName == "rooms" {
			mapping.Types[0].Fields[i].JoinColumn = "listing_id"
		}
	}
	updated, err := json.Marshal(mapping)
	if err != nil {
		t.Fatal(err)
	}
	auth.Patch(path+"/mapping", url.Values{"mappingJson": {string(updated)}}).AssertRedirect(path)
	auth.Post(path+"/run", approval).AssertInvalid("form")
	auth.Post(path+"/run", previewApproval(t, auth, path)).AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.joins.0.column", "listing_id").
		AssertProp("detail.lastReport.skippedCount", 2).AssertProp("detail.lastReport.createdCount", 0)
	client.AssertDatabaseCount("documents", 2)
	client.AssertDatabaseCount("wp_migration_records", 2)
}

func TestWordPressRepeaterErrorsBlockOnlyAffectedProperties(t *testing.T) {
	client := migrationInstallation(t)
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.ActingAs(&admin)
	auth.Post(postTypesPath, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"},
		"acfGroupKey": {"group_property"},
		"fieldsJson": {`[
			{"key":"title","kind":"text","label":"Title","required":true},
			{"key":"rooms","kind":"repeater","label":"Rooms","fields":[
				{"key":"available","kind":"boolean","label":"Available"},
				{"key":"beds","kind":"repeater","label":"Beds","fields":[{"key":"size","acfFieldKey":"field_size","kind":"integer","label":"Size"}]}
			]},
			{"key":"price","kind":"decimal","label":"Price","acfFieldKey":"field_price"},
			{"key":"fees","kind":"repeater","label":"Fees","fields":[{"key":"cost","kind":"decimal","label":"Cost"}]}
		]`},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	const snapshot = `{"installation":"fixture","sites":[{"blog_id":7,"posts":[
		{"id":421,"type":"property","title":"Bad count","status":"publish","meta":{"rooms":"bad"}},
		{"id":422,"type":"property","title":"Bad room","status":"publish","meta":{"rooms":"1","rooms_0_available":"maybe"}},
		{"id":423,"type":"property","title":"Bad fee","status":"publish","meta":{"rooms":"0"}},
		{"id":424,"type":"property","title":"Good room","status":"publish","meta":{"rooms":"2","rooms_0_available":false,"rooms_0_beds":"2","rooms_0_beds_0_size":"0","_rooms_0_beds_0_size":"field_size","rooms_0_beds_1_size":"90","_rooms_0_beds_1_size":"field_size","price":"20","_price":"field_price","rooms_1_beds":0}},
		{"id":425,"type":"property","title":"Fractional count","status":"publish","meta":{"rooms":1.5}},
		{"id":426,"type":"property","title":"Empty rooms","status":"publish","meta":{"rooms":0,"rooms_9_unmapped":"ignore","rooms_3_beds_0_unmapped":"ignore"}},
		{"id":427,"type":"property","title":"Bad nested count","status":"publish","meta":{"rooms":1,"rooms_0_beds":201}},
		{"id":428,"type":"property","title":"Bad nested size","status":"publish","meta":{"rooms":1,"rooms_0_beds":1,"rooms_0_beds_0_size":"large","_rooms_0_beds_0_size":"field_size"}},
		{"id":429,"type":"property","title":"Other price","status":"publish","meta":{"price":"20","_price":"field_other"}},
		{"id":430,"type":"property","title":"Missing companion","status":"publish","meta":{"rooms":1,"rooms_0_beds":1,"rooms_0_beds_0_size":"80"}},
		{"id":431,"type":"property","title":"Missing middle room","status":"publish","meta":{"rooms":3,"rooms_0_available":true,"rooms_2_available":false}},
		{"id":432,"type":"property","title":"Missing bed","status":"publish","meta":{"rooms":1,"rooms_0_beds":1}},
		{"id":433,"type":"property","title":"Extra room","status":"publish","meta":{"rooms":0,"rooms_10_available":false}},
		{"id":434,"type":"property","title":"Extra bed","status":"publish","meta":{"rooms":1,"rooms_0_beds":0,"rooms_0_beds_2_size":"90"}},
		{"id":435,"type":"property","title":"No room count","status":"publish","meta":{"rooms_0_available":false}},
		{"id":436,"type":"property","title":"No bed count","status":"publish","meta":{"rooms":1,"rooms_0_available":true,"rooms_0_beds_0_size":"90"}},
		{"id":437,"type":"property","title":"Padded index","status":"publish","meta":{"rooms":1,"rooms_0_available":true,"rooms_00_available":false}},
		{"id":438,"type":"property","title":"Negative index","status":"publish","meta":{"rooms":1,"rooms_0_beds":0,"rooms_0_beds_-1_size":"90"}},
		{"id":439,"type":"property","title":"Overflow index","status":"publish","meta":{"rooms":0,"rooms_999999999999999999999_available":true}},
		{"id":440,"type":"property","title":"Orphan bed","status":"publish","meta":{"rooms":1,"rooms_0_available":true,"rooms_3_beds_0_size":"90"}},
		{"id":441,"type":"property","title":"No ancestor counts","status":"publish","meta":{"rooms_0_beds_0_size":"90"}},
		{"id":442,"type":"property","title":"Padded parent","status":"publish","meta":{"rooms":1,"rooms_0_available":true,"rooms_00_beds_0_size":"90"}}],
		"custom_tables":{"fees":[{"property_id":423,"id":9,"cost":"bad"},{"property_id":424,"id":10,"cost":"0"}]}}]}`
	const base = "/dashboard/migrations/wordpress"
	auth.Post(base, url.Values{"name": {"Repeater validation"}, "sourceText": {snapshot}}).AssertValid()
	var siteID string
	auth.Get(base).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("sites.0.id", func(id string) bool { siteID = id; return id != "" }).Etc()
	})
	path := base + "/" + siteID
	approval := previewApproval(t, auth, path)
	for _, mode := range []string{"dry_run", "execute"} {
		if mode == "execute" {
			client.AssertDatabaseCount("documents", 0)
			auth.Post(path+"/run", approval).AssertRedirect(path)
		}
		auth.Get(path).AssertProp("detail.lastReport.mode", mode).
			AssertProp("detail.lastReport.errorCount", 20).AssertProp("detail.lastReport.createdCount", 2).
			AssertProp("detail.lastReport.records.0.diagnostics.0", "rooms: invalid ACF repeater row count.").
			AssertProp("detail.lastReport.records.1.diagnostics.0", "rooms_0_available: invalid boolean value.").
			AssertProp("detail.lastReport.records.2.diagnostics.0", "fees[9].cost: invalid decimal value.").
			AssertProp("detail.lastReport.records.4.diagnostics.0", "rooms: invalid ACF repeater row count.").
			AssertProp("detail.lastReport.records.6.diagnostics.0", "rooms_0_beds: invalid ACF repeater row count.").
			AssertProp("detail.lastReport.records.7.diagnostics.0", "rooms_0_beds_0_size: invalid integer value.").
			AssertProp("detail.lastReport.records.8.diagnostics.0", "price: missing or incorrect ACF field key.").
			AssertProp("detail.lastReport.records.9.diagnostics.0", "rooms_0_beds_0_size: missing or incorrect ACF field key.").
			AssertProp("detail.lastReport.records.10.diagnostics.0", "rooms_1: missing ACF repeater row.").
			AssertProp("detail.lastReport.records.11.diagnostics.0", "rooms_0_beds_0: missing ACF repeater row.").
			AssertProp("detail.lastReport.records.12.diagnostics.0", "rooms_10: ACF row exceeds declared count.").
			AssertProp("detail.lastReport.records.13.diagnostics.0", "rooms_0_beds_2: ACF row exceeds declared count.").
			AssertProp("detail.lastReport.records.14.diagnostics.0", "rooms: missing ACF repeater row count.").
			AssertProp("detail.lastReport.records.15.diagnostics.0", "rooms_0_beds: missing ACF repeater row count.").
			AssertProp("detail.lastReport.records.16.diagnostics.0", "rooms: invalid ACF row index for available.").
			AssertProp("detail.lastReport.records.17.diagnostics.0", "rooms_0_beds: invalid ACF row index for size.").
			AssertProp("detail.lastReport.records.18.diagnostics.0", "rooms: invalid ACF row index for available.").
			AssertProp("detail.lastReport.records.19.diagnostics.0", "rooms_3: ACF row exceeds declared count.").
			AssertProp("detail.lastReport.records.20.diagnostics.0", "rooms: missing ACF repeater row count.").
			AssertProp("detail.lastReport.records.21.diagnostics.0", "rooms: invalid ACF row index for beds.")
	}
	client.AssertDatabaseCount("documents", 2)
	client.AssertDatabaseCount("wp_migration_records", 2)
	var documentID string
	content := "/dashboard/content/" + pt.ID
	auth.Get(content).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(entries []models.Entry) bool {
			for _, entry := range entries {
				if entry.Title == "Good room" {
					documentID = entry.ID
				}
			}
			return documentID != ""
		}).Etc()
	})
	rooms := pt.Fields[1]
	beds := rooms.Fields[1]
	bedRows := "entry.values." + rooms.ID + ".0.values." + beds.ID
	auth.Get(content+"/"+documentID+"/edit").AssertOK().
		AssertProp("entry.values."+rooms.ID+".0.values."+rooms.Fields[0].ID, false).
		AssertProp(bedRows+".0.values."+beds.Fields[0].ID, 0).
		AssertProp(bedRows+".1.values."+beds.Fields[0].ID, 90).
		AssertProp("entry.values."+rooms.ID+".1.values."+beds.ID, []string{})
	auth.Post(path+"/run", previewApproval(t, auth, path)).AssertRedirect(path)
	auth.Get(path).AssertProp("detail.lastReport.skippedCount", 2)
	client.AssertDatabaseCount("content_revisions", 2)
}
