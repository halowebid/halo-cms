package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestRevisionHistoryAndDraftRestoration(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"History Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Unique: true},
		{Key: "internal_notes", Label: "Internal notes", Kind: "textarea"},
	})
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

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	workspace := "/dashboard/content/" + pt.ID

	// Create revision 1.
	v1Payload, _ := json.Marshal(map[string]any{
		ids["title"]: "Version One", ids["slug"]: "version-one", ids["internal_notes"]: "Secret v1",
	})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"histCreate00000000001"}, "changesJson": {string(v1Payload)}, "clearJson": {"[]"},
	}).AssertValid()

	var entries []models.Entry
	client.ActingAs(&admin).Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { entries = value; return len(value) == 1 }).Etc()
	})
	doc := entries[0]

	// Update to revision 2.
	v2Payload, _ := json.Marshal(map[string]any{
		ids["title"]: "Version Two", ids["slug"]: "version-two", ids["internal_notes"]: "Secret v2",
	})
	client.ActingAs(&admin).Patch(workspace+"/"+doc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "operationId": {"histUpdate00000000001"},
		"changesJson": {string(v2Payload)}, "clearJson": {"[]"},
	}).AssertValid()

	// Edit page lists both revisions newest first.
	var revisions []models.EntryRevision
	var currentEntry models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { currentEntry = value; return value.Title == "Version Two" }).
			Where("revisions", func(value []models.EntryRevision) bool { revisions = value; return len(value) == 2 }).Etc()
	})
	if !revisions[0].Current || revisions[1].Current {
		t.Fatalf("expected newest revision to be current, got %+v", revisions)
	}
	rev1ID := revisions[1].ID

	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/publish", url.Values{
		"expectedPublished": {""},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {currentEntry.DraftID},
	}).AssertValid()

	type variantPointers struct {
		ID          string `db:"id"`
		DraftID     string `db:"draft_id"`
		PublishedID string `db:"published_id"`
	}
	variant, err := db.Table("document_variants").WhereEq("document_id", doc.ID).First[variantPointers](client.Context())
	if err != nil || variant.PublishedID != currentEntry.DraftID {
		t.Fatalf("expected published revision %s, got %+v, err=%v", currentEntry.DraftID, variant, err)
	}

	// Stale expectedDraft is rejected.
	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/revisions/"+rev1ID+"/restore", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {rev1ID}, "operationId": {"histRestoreStale00001"},
	}).AssertInvalid("form")
	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/revisions/"+rev1ID+"/restore", url.Values{
		"schemaRevision": {"stale-schema"}, "expectedDraft": {currentEntry.DraftID}, "operationId": {"histRestoreSchema0001"},
	}).AssertInvalid("form")

	client.ActingAs(&admin).Post("/dashboard/users", url.Values{
		"name": {"Reader"}, "email": {"reader@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	reader := client.NewBrowser()
	reader.Post("/auth/login", url.Values{"email": {"reader@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	reader.Post(workspace+"/"+doc.ID+"/revisions/"+rev1ID+"/restore", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {currentEntry.DraftID}, "operationId": {"histRestoreDenied0001"},
	}).AssertStatus(403)

	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return value.DraftID == currentEntry.DraftID && value.Title == "Version Two"
		}).
			Where("revisions", func(value []models.EntryRevision) bool { return len(value) == 2 }).Etc()
	})
	client.AssertDatabaseHas("document_variants", db.Values{"id": variant.ID, "draft_id": currentEntry.DraftID, "published_id": variant.PublishedID})

	// Create an author who cannot read or mutate internal_notes.
	client.ActingAs(&admin).Post("/dashboard/users", url.Values{
		"name": {"Editor"}, "email": {"editor@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	editorUser, _ := model.Query[models.User]().WhereEq("email", "editor@example.com").First(client.Context())
	client.ActingAs(&admin).Post("/dashboard/roles", url.Values{
		"name": {"Scoped Editor"}, "key": {"scoped_editor"}, "manageContent": {"true"}, "contentScope": {"all"},
		"deniedFieldsJson": {`["articles.internal_notes"]`},
	}).AssertRedirect("/dashboard/users")
	rolesList, _ := models.ListRoles(client.Context())
	client.ActingAs(&admin).Post("/dashboard/roles/assignments", url.Values{
		"subject": {editorUser.ID}, "roleId": {rolesList[0].ID},
	}).AssertRedirect("/dashboard/users")

	editor := client.NewBrowser()
	editor.Post("/auth/login", url.Values{"email": {"editor@example.com"}, "password": {password}}).AssertRedirect("/dashboard")

	// Scoped editor does not see internal_notes in revision history.
	editor.Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("revisions", func(value []models.EntryRevision) bool {
			for _, rev := range value {
				if _, leaked := rev.Values[ids["internal_notes"]]; leaked {
					return false
				}
			}
			return len(value) == 2
		}).Etc()
	})

	// Scoped editor restores rev1: title & slug revert to v1, hidden internal_notes stays "Secret v2", and a 3rd revision is created.
	editor.Post(workspace+"/"+doc.ID+"/revisions/"+rev1ID+"/restore", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {currentEntry.DraftID}, "operationId": {"histRestore0000000001"},
	}).AssertValid()

	var afterRevs []models.EntryRevision
	var restoredEntry models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { restoredEntry = value; return value.Title == "Version One" }).
			Where("revisions", func(value []models.EntryRevision) bool { afterRevs = value; return len(value) == 3 }).Etc()
	})
	if !afterRevs[0].Current || afterRevs[0].Origin != "restore_revision" || afterRevs[0].ID == rev1ID || afterRevs[0].ID == currentEntry.DraftID || afterRevs[0].ParentID != currentEntry.DraftID || restoredEntry.DraftID != afterRevs[0].ID {
		t.Fatalf("expected new restore_revision snapshot based on current draft, got entry=%+v revision=%+v", restoredEntry, afterRevs[0])
	}
	client.AssertDatabaseHas("document_variants", db.Values{"id": variant.ID, "draft_id": restoredEntry.DraftID, "published_id": variant.PublishedID})
	var notes string
	_ = json.Unmarshal(restoredEntry.Values[ids["internal_notes"]], &notes)
	if notes != "Secret v2" {
		t.Fatalf("expected hidden internal_notes to remain 'Secret v2', got %q", notes)
	}

	// Another entry claims "version-two"; attempting to restore rev2 fails cleanly with unique field error.
	otherPayload, _ := json.Marshal(map[string]any{ids["title"]: "Other", ids["slug"]: "version-two"})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"histOtherDoc000000001"}, "changesJson": {string(otherPayload)}, "clearJson": {"[]"},
	}).AssertValid()

	rev2ID := afterRevs[1].ID
	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/revisions/"+rev2ID+"/restore", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {restoredEntry.DraftID}, "operationId": {"histRestoreDupSlug001"},
	}).AssertInvalid("slug")
}

func TestDraftAutosaveAndConflictRecovery(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Autosave Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "body", Label: "Body", Kind: "textarea"},
	})
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Note"}, "plural": {"Notes"}, "key": {"notes"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()

	var pt models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	workspace := "/dashboard/content/" + pt.ID

	initial, _ := json.Marshal(map[string]any{ids["title"]: "Draft 1", ids["body"]: "First"})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"autoCreate00000000001"}, "changesJson": {string(initial)}, "clearJson": {"[]"},
	}).AssertValid()

	var entries []models.Entry
	client.ActingAs(&admin).Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { entries = value; return len(value) == 1 }).Etc()
	})
	doc := entries[0]

	// Autosave creates a new revision with origin="autosave" and returns JSON draftId.
	autoChange, _ := json.Marshal(map[string]any{ids["body"]: "Autosaved body"})
	autoPayload := map[string]string{
		"schemaRevision": pt.CandidateID,
		"expectedDraft":  doc.DraftID,
		"operationId":    "autoSave0000000000001",
		"changesJson":    string(autoChange),
		"clearJson":      "[]",
	}
	res := client.ActingAs(&admin).PostJSON(workspace+"/"+doc.ID+"/autosave", autoPayload).AssertOK()
	var saved struct {
		DocumentID string `json:"documentId"`
		DraftID    string `json:"draftId"`
		SavedAt    string `json:"savedAt"`
	}
	if err := json.Unmarshal([]byte(res.Body), &saved); err != nil || saved.DraftID == "" || saved.DraftID == doc.DraftID {
		t.Fatalf("expected new draftId from autosave, got err=%v body=%s", err, res.Body)
	}

	// Replaying the same operationId is idempotent.
	replay := client.ActingAs(&admin).PostJSON(workspace+"/"+doc.ID+"/autosave", autoPayload).AssertOK()
	var replayed struct {
		DraftID string `json:"draftId"`
	}
	_ = json.Unmarshal([]byte(replay.Body), &replayed)
	if replayed.DraftID != saved.DraftID {
		t.Fatalf("expected idempotent replay draftId %s, got %s", saved.DraftID, replayed.DraftID)
	}

	// Stale expectedDraft returns 409 Conflict JSON for conflict recovery.
	staleChange, _ := json.Marshal(map[string]any{ids["body"]: "Conflicting edit"})
	conflictRes := client.ActingAs(&admin).PostJSON(workspace+"/"+doc.ID+"/autosave", map[string]string{
		"schemaRevision": pt.CandidateID,
		"expectedDraft":  doc.DraftID,
		"operationId":    "autoSaveStale00000001",
		"changesJson":    string(staleChange),
		"clearJson":      "[]",
	}).AssertStatus(409)
	var conflictBody struct {
		Conflict bool   `json:"conflict"`
		Error    string `json:"error"`
	}
	if err := json.Unmarshal([]byte(conflictRes.Body), &conflictBody); err != nil || !conflictBody.Conflict {
		t.Fatalf("expected conflict=true JSON body, got %s", conflictRes.Body)
	}

	// Clearing a required field returns 422 JSON with field errors.
	clearTitle, _ := json.Marshal([]string{ids["title"]})
	client.ActingAs(&admin).PostJSON(workspace+"/"+doc.ID+"/autosave", map[string]string{
		"schemaRevision": pt.CandidateID,
		"expectedDraft":  saved.DraftID,
		"operationId":    "autoSaveInvalid000001",
		"changesJson":    "{}",
		"clearJson":      string(clearTitle),
	}).AssertStatus(422)

	// Revision history records the autosave snapshot.
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("revisions", func(value []models.EntryRevision) bool {
			return len(value) == 2 && value[0].Origin == "autosave" && value[0].ID == saved.DraftID
		}).Etc()
	})
}
