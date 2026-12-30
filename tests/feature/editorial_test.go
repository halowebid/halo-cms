package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/editorial"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestEditorialWorkflowCommentsRevisionDiffAndBackupExport(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Editorial Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Create a writer without publish/approval rights.
	auth.Post("/dashboard/users", url.Values{
		"name": {"Writer"}, "email": {"writer@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	writerUser, _ := model.Query[models.User]().WhereEq("email", "writer@example.com").First(client.Context())
	auth.Post("/dashboard/roles", url.Values{
		"name": {"Writer"}, "key": {"writer"}, "manageContent": {"true"}, "publishContent": {"false"}, "contentScope": {"all"},
	}).AssertRedirect("/dashboard/users")
	rolesList, _ := models.ListRoles(client.Context())
	auth.Post("/dashboard/roles/assignments", url.Values{
		"subject": {writerUser.ID}, "roleId": {rolesList[0].ID},
	}).AssertRedirect("/dashboard/users")
	writer := client.NewBrowser()
	writer.Post("/auth/login", url.Values{"email": {"writer@example.com"}, "password": {password}}).AssertRedirect("/dashboard")

	// Create and activate Articles post type.
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "summary", Label: "Summary", Kind: "textarea"},
	})
	auth.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	// Create v1 draft.
	v1, _ := json.Marshal(map[string]any{ids["title"]: "Initial Headline", ids["summary"]: "Stable summary"})
	writer.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"ed-1"}, "changesJson": {string(v1)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID, rev1ID string
	writer.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { rev1ID = v; return v != "" }).Etc()
	})

	// Update title in v2 while leaving summary unchanged.
	v2, _ := json.Marshal(map[string]any{ids["title"]: "Updated Headline"})
	writer.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {rev1ID}, "operationId": {"ed-2"}, "changesJson": {string(v2)}, "clearJson": {"[]"},
	}).AssertValid()

	var rev2ID string
	writer.Get("/dashboard/content/" + pt.ID + "/" + docID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.draftId", func(v string) bool { rev2ID = v; return v != "" }).Etc()
	})

	// Compare v1 vs v2 revisions via JSON diff endpoint.
	diffResp := writer.Get("/dashboard/content/" + pt.ID + "/" + docID + "/revisions/compare?left=" + rev1ID + "&right=" + rev2ID)
	diffResp.AssertOK()
	diffResp.AssertSee(`"leftValue":"Initial Headline"`)
	diffResp.AssertSee(`"rightValue":"Updated Headline"`)
	diffResp.AssertSee(`"changed":true`)
	diffResp.AssertSee(`"changed":false`)

	// Writer submits for review, cannot approve (403), then admin approves.
	writer.Post("/dashboard/content/"+pt.ID+"/"+docID+"/review", url.Values{
		"stage": {"in_review"},
		"note":  {"Ready for copy review"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")

	writer.Post("/dashboard/content/"+pt.ID+"/"+docID+"/review", url.Values{
		"stage": {"approved"},
	}).AssertStatus(http.StatusForbidden)

	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/review", url.Values{
		"stage": {"approved"},
		"note":  {"Looks great"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")

	revState, err := editorial.GetReview(client.Context(), docID, "")
	if err != nil || revState.Stage != "approved" {
		t.Fatalf("expected approved review stage, got err=%v review=%+v", err, revState)
	}

	// Add and resolve editorial comment.
	writer.Post("/dashboard/content/"+pt.ID+"/"+docID+"/comments", url.Values{
		"body": {"Please double-check the second paragraph."},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")

	comments, err := editorial.ListComments(client.Context(), docID, "")
	if err != nil || len(comments) != 1 || comments[0].Resolved {
		t.Fatalf("expected 1 open comment, got err=%v comments=%+v", err, comments)
	}

	auth.Patch("/dashboard/content/"+pt.ID+"/"+docID+"/comments/"+comments[0].ID, url.Values{
		"resolved": {"true"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")

	commentsAfter, _ := editorial.ListComments(client.Context(), docID, "")
	if len(commentsAfter) != 1 || !commentsAfter[0].Resolved {
		t.Fatalf("expected comment to be resolved, got %+v", commentsAfter)
	}

	// Admin downloads full CMS JSON backup export; writer gets 403.
	writer.Get("/dashboard/backups/export.json").AssertStatus(http.StatusForbidden)
	export := auth.Get("/dashboard/backups/export.json")
	export.AssertOK().
		AssertHeader("Cache-Control", "no-store").
		AssertSee(`"version":"1.0"`).
		AssertSee(`"media":[]`).
		AssertSee(`"Updated Headline"`).
		AssertSee(`"Stable summary"`)

	const preview = "/dashboard/backups/preview"
	form := url.Values{"bundleJson": {export.Body}}
	client.NewBrowser().Post(preview, form).AssertRedirect("/auth/login")
	writer.Post(preview, form).AssertStatus(http.StatusForbidden)
	auth.PostJSON(preview, map[string]string{"bundleJson": export.Body}).AssertOK().AssertHeader("Cache-Control", "no-store").
		AssertSee(`"schemaConflicts":[]`).AssertSee(`"variants":1`).AssertDontSee("Updated Headline")
	for _, invalid := range []string{"{", `{"version":"2.0"}`, `{"version":"1.0"}`} {
		auth.Post(preview, url.Values{"bundleJson": {invalid}}).AssertInvalid("bundleJson")
	}
	export.AssertDontSee(`"taxonomies"`)
	var bundle models.BackupBundle
	if err := json.Unmarshal([]byte(export.Body), &bundle); err != nil {
		t.Fatal(err)
	}
	duplicate := bundle.PostTypes[0]
	duplicate.ID = "another-type"
	ambiguous := bundle
	ambiguous.PostTypes = append(ambiguous.PostTypes, duplicate)
	invalidKeys, err := json.Marshal(ambiguous)
	if err != nil {
		t.Fatal(err)
	}
	auth.Post(preview, url.Values{"bundleJson": {string(invalidKeys)}}).AssertInvalid("bundleJson")

	ambiguous.PostTypes[len(ambiguous.PostTypes)-1].Key = "another_type"
	conflictingLocale := bundle.Documents[0]
	conflictingLocale.Locale = "fr"
	conflictingLocale.TypeID = duplicate.ID
	ambiguous.Documents = append(ambiguous.Documents, conflictingLocale)
	invalidOwner, err := json.Marshal(ambiguous)
	if err != nil {
		t.Fatal(err)
	}
	auth.Post(preview, url.Values{"bundleJson": {string(invalidOwner)}}).AssertInvalid("bundleJson")

	other := bundle.Documents[0]
	other.Locale = "fr"
	bundle.Documents = append(bundle.Documents, other)
	bundle.Documents[0].Values["headline"] = "Private replacement"
	bundle.PostTypes[0].Fields[0].Kind = "integer"
	changed, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	auth.Post(preview, url.Values{"bundleJson": {string(changed)}}).AssertOK().
		AssertSee(`"schemaConflicts":["` + pt.ID + `"]`).
		AssertSee(`"documentConflicts":[{"id":"` + docID + `","locale":"` + bundle.Documents[0].Locale + `"}]`).
		AssertSee(`"missingVariants":[{"id":"` + docID + `","locale":"fr"}]`).
		AssertDontSee("Private replacement")
	auth.Post(preview, form).AssertOK().AssertSee(`"schemaConflicts":[]`).
		AssertSee(`"documentConflicts":[]`).AssertSee(`"missingVariants":[]`)

	if err := db.Table("document_variants").Insert(client.Context(), db.Values{
		"id": "other-variant", "document_id": docID, "locale": "fr",
		"draft_id": "", "published_id": "", "version": 1,
	}); err != nil {
		t.Fatal(err)
	}
	for _, draft := range []string{rev2ID, "missing-revision"} {
		if _, err := db.Table("document_variants").WhereEq("id", "other-variant").Update(client.Context(), db.Values{"draft_id": draft}); err != nil {
			t.Fatal(err)
		}
		auth.Get("/dashboard/backups/export.json").AssertStatus(http.StatusInternalServerError).
			AssertDontSee(`"Stable summary"`)
	}
	if _, err := db.Table("document_variants").WhereEq("id", "other-variant").Update(client.Context(), db.Values{"draft_id": ""}); err != nil {
		t.Fatal(err)
	}
	auth.Get("/dashboard/backups/export.json").AssertOK()

	for _, payload := range []string{"null", "[]", "{"} {
		if _, err := db.Table("content_revisions").WhereEq("id", rev2ID).Update(client.Context(), db.Values{"payload": payload}); err != nil {
			t.Fatal(err)
		}
		auth.Get("/dashboard/backups/export.json").AssertStatus(http.StatusInternalServerError).
			AssertDontSee(`"Stable summary"`)
	}
}
