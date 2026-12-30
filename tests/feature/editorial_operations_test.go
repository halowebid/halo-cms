package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/editorial"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/releases"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func setupEditorialEnv(t *testing.T) (*laraveltest.Client, *laraveltest.Client, models.User, *laraveltest.Client, models.User) {
	t.Helper()
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Editorial Ops"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("load admin: %v", err)
	}
	auth := client.ActingAs(&admin)

	auth.Post("/dashboard/users", url.Values{
		"name": {"Writer"}, "email": {"writer@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	writerUser, err := model.Query[models.User]().WhereEq("email", "writer@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("load writer: %v", err)
	}
	auth.Post("/dashboard/roles", url.Values{
		"name": {"Writer"}, "key": {"writer"}, "manageContent": {"true"}, "publishContent": {"false"}, "contentScope": {"all"},
	}).AssertRedirect("/dashboard/users")
	rolesList, _ := models.ListRoles(client.Context())
	auth.Post("/dashboard/roles/assignments", url.Values{
		"subject": {writerUser.ID}, "roleId": {rolesList[0].ID},
	}).AssertRedirect("/dashboard/users")
	writer := client.NewBrowser()
	writer.Post("/auth/login", url.Values{"email": {"writer@example.com"}, "password": {password}}).AssertRedirect("/dashboard")

	return client, auth, admin, writer, writerUser
}

func TestLivePreviewAuthorizedAutosaveAndExpiry(t *testing.T) {
	client, auth, _, _, _ := setupEditorialEnv(t)

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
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

	titleID := pt.Fields[0].ID
	v1, _ := json.Marshal(map[string]any{titleID: "Draft One"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"lp-1"}, "changesJson": {string(v1)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID, draftID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})

	liveURL := "/dashboard/content/" + pt.ID + "/" + docID + "/preview/live?revision=" + draftID
	// Anonymous visitors are redirected to login and never see draft content.
	client.NewBrowser().Get(liveURL).AssertRedirect("/auth/login").AssertDontSee("Draft One")

	// Opening the edit page grants preview access for the current draft revision.
	auth.Get("/dashboard/content/" + pt.ID + "/" + docID + "/edit").AssertOK()
	auth.Get(liveURL).AssertOK().
		AssertHeader("Cache-Control", "no-store").
		AssertHeader("X-Robots-Tag", "noindex, nofollow").
		AssertSee(`"Draft One"`)

	// Autosave rotates the preview grant to the new draft revision.
	v2, _ := json.Marshal(map[string]any{titleID: "Draft Two Live"})
	autoResp := auth.PostJSON("/dashboard/content/"+pt.ID+"/"+docID+"/autosave", map[string]string{
		"schemaRevision": pt.CandidateID, "expectedDraft": draftID, "operationId": "lp-2",
		"changesJson": string(v2), "clearJson": "[]",
	})
	autoResp.AssertOK()
	var saved struct {
		DraftID string `json:"draftId"`
	}
	if err := json.Unmarshal([]byte(autoResp.Body), &saved); err != nil || saved.DraftID == "" {
		t.Fatalf("expected autosave draftId, got body=%s err=%v", autoResp.Body, err)
	}
	auth.Get(liveURL).AssertStatus(http.StatusNotFound)
	nextLiveURL := "/dashboard/content/" + pt.ID + "/" + docID + "/preview/live?revision=" + saved.DraftID
	auth.Get(nextLiveURL).AssertOK().AssertSee(`"Draft Two Live"`)

	// Preview grant expires after 10 minutes.
	client.Travel(11 * time.Minute)
	auth.Get(nextLiveURL).AssertStatus(http.StatusNotFound)
}

func TestStructuredRevisionComparisonDetectsMovedRowsAndFieldRename(t *testing.T) {
	_, auth, _, _, _ := setupEditorialEnv(t)

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "subtitle", Label: "Subtitle", Kind: "text"},
		{
			Key: "rooms", Label: "Rooms", Kind: "repeater",
			Fields: []models.Field{{Key: "room_name", Label: "Room name", Kind: "text", Required: true}},
		},
	})
	auth.Post(postTypesPath, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	fieldIDs := map[string]string{}
	var roomNameID string
	for _, f := range pt.Fields {
		fieldIDs[f.Key] = f.ID
		if f.Key == "rooms" && len(f.Fields) > 0 {
			roomNameID = f.Fields[0].ID
		}
	}

	v1, _ := json.Marshal(map[string]any{
		fieldIDs["title"]:    "Garden House",
		fieldIDs["subtitle"]: "Original subtitle",
		fieldIDs["rooms"]: []map[string]any{
			{"id": "row-a", "values": map[string]any{roomNameID: "Kitchen"}},
			{"id": "row-b", "values": map[string]any{roomNameID: "Study"}},
		},
	})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"cmp-1"}, "changesJson": {string(v1)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID, rev1ID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { rev1ID = v; return v != "" }).Etc()
	})

	// Rename subtitle display label ("Subtitle" -> "Summary") and activate the updated schema.
	renamedFields := make([]models.Field, len(pt.Fields))
	copy(renamedFields, pt.Fields)
	for i := range renamedFields {
		if renamedFields[i].Key == "subtitle" {
			renamedFields[i].Label = "Summary"
		}
	}
	renamedJSON, _ := json.Marshal(renamedFields)
	auth.Patch(postTypesPath+"/"+pt.ID, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"},
		"candidateId": {pt.CandidateID}, "activeId": {pt.CandidateID}, "fieldsJson": {string(renamedJSON)},
	}).AssertValid()
	var updatedPT models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { updatedPT = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {updatedPT.CandidateID}, "activeId": {pt.CandidateID},
	}).AssertValid()

	// Reorder existing repeater rows and append a third row.
	v2, _ := json.Marshal(map[string]any{
		fieldIDs["rooms"]: []map[string]any{
			{"id": "row-b", "values": map[string]any{roomNameID: "Study"}},
			{"id": "row-a", "values": map[string]any{roomNameID: "Kitchen"}},
			{"id": "row-c", "values": map[string]any{roomNameID: "Sunroom"}},
		},
	})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
		"schemaRevision": {updatedPT.CandidateID}, "expectedDraft": {rev1ID}, "operationId": {"cmp-2"},
		"changesJson": {string(v2)}, "clearJson": {"[]"},
	}).AssertValid()

	var rev2ID string
	auth.Get("/dashboard/content/" + pt.ID + "/" + docID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.draftId", func(v string) bool { rev2ID = v; return v != "" }).Etc()
	})

	resp := auth.Get("/dashboard/content/" + pt.ID + "/" + docID + "/revisions/compare?left=" + rev1ID + "&right=" + rev2ID)
	resp.AssertOK()
	var diff models.RevisionDiff
	if err := json.Unmarshal([]byte(resp.Body), &diff); err != nil {
		t.Fatalf("decode diff: %v", err)
	}
	foundRename := false
	rowStatuses := map[string]string{}
	for _, f := range diff.Fields {
		if f.FieldID == fieldIDs["subtitle"] && f.Renamed && f.LeftLabel == "Subtitle" && f.RightLabel == "Summary" {
			foundRename = true
		}
		if f.FieldKey == "rooms" {
			for _, r := range f.Rows {
				rowStatuses[r.RowID] = r.Status
			}
		}
	}
	if !foundRename {
		t.Fatalf("expected renamed field metadata for subtitle -> summary, got %+v", diff.Fields)
	}
	if rowStatuses["row-a"] != "moved" || rowStatuses["row-b"] != "moved" || rowStatuses["row-c"] != "added" {
		t.Fatalf("expected moved/moved/added row diffs, got %+v", rowStatuses)
	}
}

func TestReviewWorkflowTransferPublishGateLocaleIsolationAndAssignment(t *testing.T) {
	client, auth, _, writer, writerUser := setupEditorialEnv(t)

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	auth.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"},
		"localesJson": {`["en","fr"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	// Create Editorial workflow requiring "reviewed" stage before publish.
	edStagesJSON, _ := json.Marshal([]models.ReviewStage{
		{Key: "todo", Name: "To do", Color: "slate"},
		{Key: "ready", Name: "Ready to review", Color: "amber"},
		{Key: "reviewed", Name: "Reviewed", Color: "green", RequirePublishRight: true},
	})
	typeIDsJSON, _ := json.Marshal([]string{pt.ID})
	auth.Post("/dashboard/workflows", url.Values{
		"name": {"Editorial"}, "requiredPublishStage": {"reviewed"},
		"stagesJson": {string(edStagesJSON)}, "typeIdsJson": {string(typeIDsJSON)},
	}).AssertRedirect("/dashboard/workflows")

	// Writer cannot manage workflows.
	writer.Get("/dashboard/workflows").AssertStatus(http.StatusForbidden)

	titleID := pt.Fields[0].ID
	enVals, _ := json.Marshal(map[string]any{titleID: "English Headline"})
	writer.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"wf-1"}, "changesJson": {string(enVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID, enDraftID string
	writer.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { enDraftID = v; return v != "" }).Etc()
	})

	// Publishing before reaching the required stage is blocked.
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {enDraftID}, "expectedPublished": {""}, "locale": {"en"},
	}).AssertInvalid("form")

	// Writer cannot move directly into publish-gated stage; admin can.
	writer.Post("/dashboard/content/"+pt.ID+"/"+docID+"/review", url.Values{
		"stage": {"reviewed"}, "locale": {"en"},
	}).AssertStatus(http.StatusForbidden)
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/review", url.Values{
		"stage": {"reviewed"}, "locale": {"en"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=en")
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {enDraftID}, "expectedPublished": {""}, "locale": {"en"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=en")

	// Scenario 28: Reassigning reviewer does not mark a published entry Modified or touch updated_at.
	var beforeDoc struct {
		UpdatedAt time.Time `db:"updated_at"`
	}
	beforeDoc, err := db.Table("documents").Select("updated_at").WhereEq("id", docID).First[struct {
		UpdatedAt time.Time `db:"updated_at"`
	}](client.Context())
	if err != nil {
		t.Fatalf("read document timestamp: %v", err)
	}
	client.Travel(2 * time.Minute)
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/assignee", url.Values{
		"assignee": {writerUser.ID}, "locale": {"en"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=en")
	// Reject nonexistent assignee while keeping the existing assignment intact.
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/assignee", url.Values{
		"assignee": {"nonexistent-user-id"}, "locale": {"en"},
	}).AssertInvalid("assignee")

	enRev, err := editorial.GetReviewForType(client.Context(), pt.ID, docID, "en")
	if err != nil || enRev.Assignee != writerUser.ID {
		t.Fatalf("expected preserved assignee %q, got err=%v review=%+v", writerUser.ID, err, enRev)
	}
	afterDoc, _ := db.Table("documents").Select("updated_at").WhereEq("id", docID).First[struct {
		UpdatedAt time.Time `db:"updated_at"`
	}](client.Context())
	if !afterDoc.UpdatedAt.Equal(beforeDoc.UpdatedAt) {
		t.Fatalf("expected document updated_at unchanged after reassignment, before=%v after=%v", beforeDoc.UpdatedAt, afterDoc.UpdatedAt)
	}
	auth.Get("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("entry.publicationState", "published").Etc()
	})
	// Being assigned does not grant publish rights.
	writer.Post("/dashboard/content/"+pt.ID+"/"+docID+"/unpublish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {enDraftID}, "expectedPublished": {enDraftID}, "locale": {"en"},
	}).AssertStatus(http.StatusForbidden)

	// Scenario 27: Creating French translation starts at default stage without resetting English approval.
	frVals, _ := json.Marshal(map[string]any{titleID: "Titre Francais"})
	writer.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"fr"}, "operationId": {"wf-fr-1"}, "changesJson": {string(frVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var frDraftID string
	writer.Get("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.draftId", func(v string) bool { frDraftID = v; return v != "" }).
			Equals("editorialReview.stage", "todo").Etc()
	})
	// French cannot publish yet, while English retains "reviewed".
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {frDraftID}, "expectedPublished": {""}, "locale": {"fr"},
	}).AssertInvalid("form")
	enAfterFR, _ := editorial.GetReviewForType(client.Context(), pt.ID, docID, "en")
	if enAfterFR.Stage != "reviewed" {
		t.Fatalf("expected English to retain reviewed stage, got %q", enAfterFR.Stage)
	}

	// Move French to "ready", edit French again -> review decision stays "ready".
	writer.Post("/dashboard/content/"+pt.ID+"/"+docID+"/review", url.Values{
		"stage": {"ready"}, "locale": {"fr"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=fr")
	frVals2, _ := json.Marshal(map[string]any{titleID: "Titre Francais 2"})
	writer.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {frDraftID}, "locale": {"fr"},
		"operationId": {"wf-fr-2"}, "changesJson": {string(frVals2)}, "clearJson": {"[]"},
	}).AssertValid()
	frReview, _ := editorial.GetReviewForType(client.Context(), pt.ID, docID, "fr")
	if frReview.Stage != "ready" {
		t.Fatalf("expected second French edit not to reset stage, got %q", frReview.Stage)
	}

	// Scenario 26: Transfer Articles from Editorial to Legal workflow.
	legalStagesJSON, _ := json.Marshal([]models.ReviewStage{
		{Key: "legal_draft", Name: "Legal draft", Color: "slate"},
		{Key: "legal_check", Name: "Legal check", Color: "amber"},
		{Key: "legal_signed", Name: "Legal signed", Color: "green", RequirePublishRight: true},
	})
	auth.Post("/dashboard/workflows", url.Values{
		"name": {"Legal"}, "requiredPublishStage": {"legal_signed"},
		"stagesJson": {string(legalStagesJSON)}, "typeIdsJson": {string(typeIDsJSON)},
	}).AssertRedirect("/dashboard/workflows")

	workflows, _ := editorial.ListWorkflows(client.Context())
	var legalWF models.ReviewWorkflow
	for _, wf := range workflows {
		if wf.Name == "Editorial" && len(wf.TypeIDs) != 0 {
			t.Fatalf("expected Editorial workflow to lose Article binding, got %+v", wf.TypeIDs)
		}
		if wf.Name == "Legal" {
			legalWF = wf
		}
	}
	enTransferred, _ := editorial.GetReviewForType(client.Context(), pt.ID, docID, "en")
	if enTransferred.Stage != "legal_draft" {
		t.Fatalf("expected transferred entry moved to legal_draft, got %+v", enTransferred)
	}

	// Deleting an occupied stage moves entries to the closest preceding stage.
	writer.Post("/dashboard/content/"+pt.ID+"/"+docID+"/review", url.Values{
		"stage": {"legal_check"}, "locale": {"fr"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=fr")
	trimmedLegalStages, _ := json.Marshal([]models.ReviewStage{
		{Key: "legal_draft", Name: "Legal draft", Color: "slate"},
		{Key: "legal_signed", Name: "Legal signed", Color: "green", RequirePublishRight: true},
	})
	auth.Patch("/dashboard/workflows/"+legalWF.ID, url.Values{
		"name": {"Legal"}, "requiredPublishStage": {"legal_signed"},
		"stagesJson": {string(trimmedLegalStages)}, "typeIdsJson": {string(typeIDsJSON)},
	}).AssertRedirect("/dashboard/workflows")
	frAfterDelete, _ := editorial.GetReviewForType(client.Context(), pt.ID, docID, "fr")
	if frAfterDelete.Stage != "legal_draft" {
		t.Fatalf("expected entry on removed stage to move to preceding stage legal_draft, got %+v", frAfterDelete)
	}
}

func TestCoordinatedReleasesDeduplicationModesUnpublishAndRecovery(t *testing.T) {
	client, auth, admin, writer, _ := setupEditorialEnv(t)

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	})
	auth.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"},
		"localesJson": {`["en","fr"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fieldsJSON)},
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

	// Create Doc A with EN + FR drafts.
	enVals, _ := json.Marshal(map[string]any{ids["title"]: "Launch Post", ids["slug"]: "launch-post"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"rel-1"}, "changesJson": {string(enVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docAID, enDraftA string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docAID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { enDraftA = v; return v != "" }).Etc()
	})
	frVals, _ := json.Marshal(map[string]any{ids["title"]: "Article Lancement", ids["slug"]: "article-lancement"})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docAID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"fr"}, "operationId": {"rel-2"}, "changesJson": {string(frVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var frDraftA string
	auth.Get("/dashboard/content/" + pt.ID + "/" + docAID + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.draftId", func(v string) bool { frDraftA = v; return v != "" }).Etc()
	})

	adminScope := models.FullAccess("staff:" + admin.ID)

	// Scenario 29: Bulk add deduplication + action switching without affecting sibling locales.
	rel, err := releases.Create(client.Context(), adminScope, releases.ReleaseInput{
		Name: "Launch Wave", Mode: models.ReleaseModeAllRequired, Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("create release: %v", err)
	}
	res1, err := releases.AddItems(client.Context(), adminScope, rel.ID, []releases.ItemInput{
		{TypeID: pt.ID, DocumentID: docAID, Locale: "en", Action: models.ReleaseActionPublish},
	})
	if err != nil || res1.AddedCount != 1 || res1.DuplicateCount != 0 {
		t.Fatalf("expected 1 added 0 dup, got %+v err=%v", res1, err)
	}
	res2, err := releases.AddItems(client.Context(), adminScope, rel.ID, []releases.ItemInput{
		{TypeID: pt.ID, DocumentID: docAID, Locale: "en", Action: models.ReleaseActionPublish},
		{TypeID: pt.ID, DocumentID: docAID, Locale: "en", Action: models.ReleaseActionUnpublish},
		{TypeID: pt.ID, DocumentID: docAID, Locale: "fr", Action: models.ReleaseActionPublish},
		{TypeID: pt.ID, DocumentID: docAID, Locale: "fr", Action: models.ReleaseActionPublish},
	})
	if err != nil || res2.AddedCount != 1 || res2.DuplicateCount != 3 {
		t.Fatalf("expected 1 added and 3 duplicates, got %+v err=%v", res2, err)
	}
	var enItemID, frItemID string
	for _, it := range res2.Items {
		if it.Locale == "en" {
			enItemID = it.ID
		} else if it.Locale == "fr" {
			frItemID = it.ID
		}
	}
	auth.Patch("/dashboard/releases/"+rel.ID+"/items/"+enItemID, url.Values{"action": {"unpublish"}}).AssertRedirect("/dashboard/releases")
	afterSwitch, _ := releases.Get(client.Context(), adminScope, rel.ID)
	for _, it := range afterSwitch.Items {
		if it.ID == enItemID && it.Action != models.ReleaseActionUnpublish {
			t.Fatalf("expected en item action unpublish, got %+v", it)
		}
		if it.ID == frItemID && it.Action != models.ReleaseActionPublish {
			t.Fatalf("expected fr item action unchanged (publish), got %+v", it)
		}
	}
	// Switch back to publish and execute coordinated EN+FR release atomically.
	auth.Patch("/dashboard/releases/"+rel.ID+"/items/"+enItemID, url.Values{"action": {"publish"}}).AssertRedirect("/dashboard/releases")
	// Writer cannot execute or delete releases.
	writer.Post("/dashboard/releases/"+rel.ID+"/execute", url.Values{}).AssertStatus(http.StatusForbidden)
	writer.Delete("/dashboard/releases/" + rel.ID).AssertStatus(http.StatusForbidden)

	auth.Post("/dashboard/releases/"+rel.ID+"/execute", url.Values{}).AssertRedirect("/dashboard/releases")
	doneRel, _ := releases.Get(client.Context(), adminScope, rel.ID)
	if doneRel.Status != models.ReleaseStatusDone || doneRel.PublishedCount != 2 {
		t.Fatalf("expected coordinated release done with 2 published, got %+v", doneRel)
	}
	// Completed release cannot execute twice or be deleted.
	auth.Post("/dashboard/releases/"+rel.ID+"/execute", url.Values{}).AssertInvalid("form")
	auth.Delete("/dashboard/releases/" + rel.ID).AssertInvalid("form")
	// Both EN and FR are now live!
	client.Get("/content/articles/launch-post?locale=en").AssertOK()
	client.Get("/content/articles/article-lancement?locale=fr").AssertOK()

	// Test all_required atomic rollback on concurrent edit + allow_partial + Scenario 31 unpublish.
	docBVals, _ := json.Marshal(map[string]any{ids["title"]: "Doc B", ids["slug"]: "doc-b"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"rel-b"}, "changesJson": {string(docBVals)}, "clearJson": {"[]"},
	}).AssertValid()
	docCVals, _ := json.Marshal(map[string]any{ids["title"]: "Doc C", ids["slug"]: "doc-c"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"rel-c"}, "changesJson": {string(docCVals)}, "clearJson": {"[]"},
	}).AssertValid()

	var docBID, docBDraft, docCID, docCDraft string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		var list []models.Entry
		props.Where("entries", func(v []models.Entry) bool { list = v; return len(v) >= 3 }).Etc()
		for _, e := range list {
			if e.Title == "Doc B" {
				docBID, docBDraft = e.ID, e.DraftID
			}
			if e.Title == "Doc C" {
				docCID, docCDraft = e.ID, e.DraftID
			}
		}
	})

	// Create atomic release pinning Doc B and Doc C, then concurrently edit Doc C.
	atomicRel, _ := releases.Create(client.Context(), adminScope, releases.ReleaseInput{
		Name: "Atomic Conflict", Mode: models.ReleaseModeAllRequired,
		ScheduledAt: "2026-12-31T12:00:00Z", Timezone: "UTC",
	})
	_, _ = releases.AddItems(client.Context(), adminScope, atomicRel.ID, []releases.ItemInput{
		{TypeID: pt.ID, DocumentID: docBID, Locale: "en", Action: models.ReleaseActionPublish},
		{TypeID: pt.ID, DocumentID: docCID, Locale: "en", Action: models.ReleaseActionPublish},
	})
	docCVals2, _ := json.Marshal(map[string]any{ids["title"]: "Doc C Edited"})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docCID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {docCDraft}, "locale": {"en"},
		"operationId": {"rel-c-2"}, "changesJson": {string(docCVals2)}, "clearJson": {"[]"},
	}).AssertValid()

	// Manual run of blocked atomic release is refused; scheduled run fails and rolls back Doc B too!
	auth.Post("/dashboard/releases/"+atomicRel.ID+"/execute", url.Values{}).AssertInvalid("form")
	client.TravelTo(time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC))
	if _, err := releases.ProcessDue(client.Context(), nil); err != nil {
		t.Fatalf("process due atomic: %v", err)
	}
	failedAtomic, _ := releases.Get(client.Context(), adminScope, atomicRel.ID)
	if failedAtomic.Status != models.ReleaseStatusFailed || failedAtomic.PublishedCount != 0 {
		t.Fatalf("expected atomic rollback failure with 0 published, got %+v", failedAtomic)
	}
	// Doc B must NOT have been published.
	client.Get("/content/articles/doc-b?locale=en").AssertStatus(http.StatusNotFound)
	// Failed release can be deleted without deleting its entries.
	auth.Delete("/dashboard/releases/" + atomicRel.ID).AssertRedirect("/dashboard/releases")
	auth.Get("/dashboard/content/" + pt.ID + "/" + docBID + "/edit?locale=en").AssertOK()

	// Partial release: Doc B ready + Doc C stale -> partial outcome!
	partialRel, _ := releases.Create(client.Context(), adminScope, releases.ReleaseInput{
		Name: "Partial Run", Mode: models.ReleaseModeAllowPartial, Timezone: "UTC",
	})
	_, _ = releases.AddItems(client.Context(), adminScope, partialRel.ID, []releases.ItemInput{
		{TypeID: pt.ID, DocumentID: docBID, Locale: "en", Action: models.ReleaseActionPublish, SchemaRevision: pt.CandidateID, ExpectedDraft: docBDraft},
		{TypeID: pt.ID, DocumentID: docCID, Locale: "en", Action: models.ReleaseActionPublish, SchemaRevision: pt.CandidateID, ExpectedDraft: docCDraft},
	})
	partialDone, err := releases.Execute(client.Context(), adminScope, partialRel.ID, nil)
	if err != nil {
		t.Fatalf("execute partial: %v", err)
	}
	if partialDone.Status != models.ReleaseStatusPartial || partialDone.PublishedCount != 1 || partialDone.SkippedCount != 1 {
		t.Fatalf("expected partial release with 1 published 1 skipped, got %+v", partialDone)
	}
	client.Get("/content/articles/doc-b?locale=en").AssertOK()

	// Scenario 31: Already unpublished entry satisfies unpublish; trashed entry is skipped (not successful).
	unpubRel, _ := releases.Create(client.Context(), adminScope, releases.ReleaseInput{
		Name: "Unpublish Check", Mode: models.ReleaseModeAllowPartial, Timezone: "UTC",
	})
	_, _ = releases.AddItems(client.Context(), adminScope, unpubRel.ID, []releases.ItemInput{
		{TypeID: pt.ID, DocumentID: docAID, Locale: "en", Action: models.ReleaseActionUnpublish, SchemaRevision: pt.CandidateID, ExpectedDraft: enDraftA, ExpectedPublished: enDraftA},
		{TypeID: pt.ID, DocumentID: docBID, Locale: "en", Action: models.ReleaseActionUnpublish, SchemaRevision: pt.CandidateID, ExpectedDraft: docBDraft, ExpectedPublished: docBDraft},
	})
	// Unpublish Doc A manually beforehand, and trash Doc B.
	auth.Post("/dashboard/content/"+pt.ID+"/"+docAID+"/unpublish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {enDraftA}, "expectedPublished": {enDraftA}, "locale": {"en"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docAID + "/edit?locale=en")
	auth.Post("/dashboard/content/"+pt.ID+"/"+docBID+"/trash", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {docBDraft}, "operationId": {"trash-b"}, "locale": {"en"},
	}).AssertValid()

	unpubDone, err := releases.Execute(client.Context(), adminScope, unpubRel.ID, nil)
	if err != nil {
		t.Fatalf("execute unpublish check: %v", err)
	}
	if unpubDone.Status != models.ReleaseStatusPartial || unpubDone.UnpublishedCount != 1 || unpubDone.SkippedCount != 1 {
		t.Fatalf("expected 1 already-unpublished and 1 skipped trashed, got %+v", unpubDone)
	}
	for _, it := range unpubDone.Items {
		if it.DocumentID == docAID && (it.Outcome != models.ReleaseOutcomeUnpublished || it.OutcomeDetail != "already_unpublished") {
			t.Fatalf("expected already_unpublished outcome for doc A, got %+v", it)
		}
		if it.DocumentID == docBID && (it.Outcome != models.ReleaseOutcomeSkipped || it.OutcomeDetail != "entry_in_trash") {
			t.Fatalf("expected entry_in_trash skip for doc B, got %+v", it)
		}
	}
	_ = frDraftA
}

func TestScheduledReleasesMissedWindowAndGroupedWebhooks(t *testing.T) {
	client, auth, admin, _, _ := setupEditorialEnv(t)

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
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

	makeDoc := func(op, title, slug string) string {
		vals, _ := json.Marshal(map[string]any{ids["title"]: title, ids["slug"]: slug})
		auth.Post("/dashboard/content/"+pt.ID, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {op}, "changesJson": {string(vals)}, "clearJson": {"[]"},
		}).AssertValid()
		var docID string
		auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			var list []models.Entry
			props.Where("entries", func(v []models.Entry) bool { list = v; return len(v) > 0 }).Etc()
			for _, e := range list {
				if e.Title == title {
					docID = e.ID
				}
			}
		})
		return docID
	}

	docOnTime := makeDoc("sch-1", "On Time", "on-time")
	docMissed := makeDoc("sch-2", "Missed Window", "missed-window")
	docGrouped := makeDoc("sch-3", "Grouped Hook", "grouped-hook")
	adminScope := models.FullAccess("staff:" + admin.ID)

	// Scenario 30: Freeze time at 12:00:00 UTC.
	// 11:55:00 UTC is inside the 5-minute window -> runs immediately.
	// 11:54:59 UTC nonempty is outside -> Failed (missed_schedule).
	// 11:54:59 UTC empty is outside -> Done.
	relInWindow, err := releases.Create(client.Context(), adminScope, releases.ReleaseInput{
		Name: "In Window", Mode: models.ReleaseModeAllRequired,
		ScheduledAt: "2026-12-31T18:55:00", Timezone: "Asia/Jakarta", // 11:55:00Z
	})
	if err != nil {
		t.Fatalf("create in-window release: %v", err)
	}
	_, _ = releases.AddItems(client.Context(), adminScope, relInWindow.ID, []releases.ItemInput{
		{TypeID: pt.ID, DocumentID: docOnTime, Action: models.ReleaseActionPublish},
	})

	relMissed, _ := releases.Create(client.Context(), adminScope, releases.ReleaseInput{
		Name: "Missed Nonempty", Mode: models.ReleaseModeAllRequired,
		ScheduledAt: "2026-12-31T11:54:59Z", Timezone: "UTC",
	})
	_, _ = releases.AddItems(client.Context(), adminScope, relMissed.ID, []releases.ItemInput{
		{TypeID: pt.ID, DocumentID: docMissed, Action: models.ReleaseActionPublish},
	})

	relMissedEmpty, _ := releases.Create(client.Context(), adminScope, releases.ReleaseInput{
		Name: "Missed Empty", Mode: models.ReleaseModeAllRequired,
		ScheduledAt: "2026-12-31T11:54:59Z", Timezone: "UTC",
	})

	// Scenario 32: Webhook 1 subscribes to release.completed + entry.publish; Webhook 2 only to entry.publish.
	var mu sync.Mutex
	hook1Events := []string{}
	hook2Events := []string{}
	srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hook1Events = append(hook1Events, r.Header.Get("X-Halo-Event"))
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv1.Close()
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hook2Events = append(hook2Events, r.Header.Get("X-Halo-Event"))
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv2.Close()

	_, _, err = integrations.CreateWebhook(client.Context(), "Both", srv1.URL, []string{"release.completed", "entry.publish"}, "s1", true)
	if err != nil {
		t.Fatalf("create hook1: %v", err)
	}
	_, _, err = integrations.CreateWebhook(client.Context(), "Entry Only", srv2.URL, []string{"entry.publish"}, "s2", true)
	if err != nil {
		t.Fatalf("create hook2: %v", err)
	}

	client.TravelTo(time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC))
	processed, err := releases.ProcessDue(client.Context(), srv1.Client())
	if err != nil || processed != 3 {
		t.Fatalf("expected 3 processed releases, got %d err=%v", processed, err)
	}

	gotInWindow, _ := releases.Get(client.Context(), adminScope, relInWindow.ID)
	gotMissed, _ := releases.Get(client.Context(), adminScope, relMissed.ID)
	gotEmpty, _ := releases.Get(client.Context(), adminScope, relMissedEmpty.ID)

	if gotInWindow.Status != models.ReleaseStatusDone || gotInWindow.PublishedCount != 1 {
		t.Fatalf("expected 11:55 release done, got %+v", gotInWindow)
	}
	if gotMissed.Status != models.ReleaseStatusFailed || gotMissed.FailureReason != "missed_schedule" || gotMissed.PublishedCount != 0 {
		t.Fatalf("expected 11:54:59 nonempty release failed(missed_schedule), got %+v", gotMissed)
	}
	if gotEmpty.Status != models.ReleaseStatusDone {
		t.Fatalf("expected 11:54:59 empty release done, got %+v", gotEmpty)
	}
	client.Get("/content/articles/on-time").AssertOK()
	client.Get("/content/articles/missed-window").AssertStatus(http.StatusNotFound)

	// Ungrouped release sent both release.completed AND entry.publish to Hook 1, and entry.publish to Hook 2.
	mu.Lock()
	h1Before := append([]string(nil), hook1Events...)
	h2Before := append([]string(nil), hook2Events...)
	hook1Events = nil
	hook2Events = nil
	mu.Unlock()
	if !containsEvent(h1Before, "release.completed") || !containsEvent(h1Before, "entry.publish") {
		t.Fatalf("expected ungrouped hook1 to receive both release.completed and entry.publish, got %v", h1Before)
	}
	if !containsEvent(h2Before, "entry.publish") {
		t.Fatalf("expected ungrouped hook2 to receive entry.publish, got %v", h2Before)
	}

	// Grouped release: Hook 1 receives ONLY release.completed; Hook 2 STILL receives entry.publish.
	relGrouped, _ := releases.Create(client.Context(), adminScope, releases.ReleaseInput{
		Name: "Grouped Run", Mode: models.ReleaseModeAllRequired, Timezone: "UTC", GroupNotifications: true,
	})
	_, _ = releases.AddItems(client.Context(), adminScope, relGrouped.ID, []releases.ItemInput{
		{TypeID: pt.ID, DocumentID: docGrouped, Action: models.ReleaseActionPublish},
	})
	if _, err := releases.Execute(client.Context(), adminScope, relGrouped.ID, srv1.Client()); err != nil {
		t.Fatalf("execute grouped release: %v", err)
	}
	mu.Lock()
	h1Grouped := append([]string(nil), hook1Events...)
	h2Grouped := append([]string(nil), hook2Events...)
	hook1Events = nil
	hook2Events = nil
	mu.Unlock()
	if len(h1Grouped) != 1 || h1Grouped[0] != "release.completed" {
		t.Fatalf("expected grouped hook1 to receive only release.completed, got %v", h1Grouped)
	}
	if len(h2Grouped) != 1 || h2Grouped[0] != "entry.publish" {
		t.Fatalf("expected entry-only hook2 to still receive entry.publish, got %v", h2Grouped)
	}

	// Deduplicated webhook delivery: repeating the same delivery key sends zero duplicate requests.
	integrations.DispatchEventWithOptions(client.Context(), "entry.publish", map[string]any{"documentId": docGrouped}, integrations.DispatchOptions{
		DeliveryKey: "dedup-test-1", HTTPClient: srv2.Client(),
	})
	integrations.DispatchEventWithOptions(client.Context(), "entry.publish", map[string]any{"documentId": docGrouped}, integrations.DispatchOptions{
		DeliveryKey: "dedup-test-1", HTTPClient: srv2.Client(),
	})
	mu.Lock()
	h2Dedup := append([]string(nil), hook2Events...)
	mu.Unlock()
	if len(h2Dedup) != 1 {
		t.Fatalf("expected exactly 1 deduplicated delivery, got %v", h2Dedup)
	}

	// Render both new admin Inertia pages cleanly.
	auth.Get("/dashboard/releases").AssertOK().AssertHeader("Cache-Control", "no-store")
	auth.Get("/dashboard/workflows").AssertOK().AssertHeader("Cache-Control", "no-store")
}

func containsEvent(list []string, target string) bool {
	for _, ev := range list {
		if ev == target {
			return true
		}
	}
	return false
}
