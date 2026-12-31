package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	edactions "github.com/halowebid/halo-cms/actions/editorial"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestReviewWorkflowStageRemovalFallbackLocaleIsolationAndTransfer(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	titleID := articleType.Fields[0].ID

	// Provision a non-publishing Writer staff member.
	writerRole, err := models.CreateRole(client.Context(), models.Role{
		Key:           "wf-writer",
		Name:          "Workflow Writer",
		ManageContent: true,
		ContentScope:  "all",
		AllowedTypes:  []string{"articles"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const writerPass = "writer workflow password 2026"
	pwHash, err := hash.Make(client.Context(), writerPass)
	if err != nil {
		t.Fatal(err)
	}
	if err := models.CreatePasswordMember(client.Context(), models.User{Name: "Sari Writer", Email: "sari@example.com", Password: pwHash}); err != nil {
		t.Fatal(err)
	}
	writerUser, err := model.Query[models.User]().WhereEq("email", "sari@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), writerUser.ID, writerRole.ID); err != nil {
		t.Fatal(err)
	}

	// Create 4-stage Workflow 1 bound to Articles.
	wf1, err := edactions.CreateWorkflow(client.Context(), edactions.WorkflowInput{
		Name:                 "Editorial Pipeline",
		RequiredPublishStage: "reviewed",
		TypeIDs:              []string{articleType.ID},
		Stages: []models.ReviewStage{
			{Key: "todo", Name: "To Do", Color: "slate"},
			{Key: "in_progress", Name: "In Progress", Color: "blue"},
			{Key: "ready_to_review", Name: "Ready to Review", Color: "amber"},
			{Key: "reviewed", Name: "Reviewed", Color: "green", RequirePublishRight: true},
		},
	})
	if err != nil {
		t.Fatalf("create wf1: %v", err)
	}

	// Create two articles: docA (stays in first stage `todo`) and docB (moves to later stage `ready_to_review`).
	makeDoc := func(op, title string) string {
		vals, _ := json.Marshal(map[string]any{titleID: title})
		auth.Post("/dashboard/content/"+articleType.ID, url.Values{
			"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {op}, "changesJson": {string(vals)}, "clearJson": {"[]"},
		}).AssertValid()
		var id string
		auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries", func(list []models.Entry) bool {
				for _, item := range list {
					if item.Title == title {
						id = item.ID
						return true
					}
				}
				return false
			}).Etc()
		})
		return id
	}
	docA := makeDoc("d16-doc-a", "First Stage Article")
	docB := makeDoc("d16-doc-b", "Later Stage Article")

	// Sign in as Writer to verify permitted vs role-denied transitions (D16).
	client.Post("/auth/login", url.Values{"email": {"sari@example.com"}, "password": {writerPass}}).AssertRedirect("/dashboard")

	// Writer CAN put docA explicitly in `todo` and advance docB to `ready_to_review`.
	client.Post("/dashboard/content/"+articleType.ID+"/"+docA+"/review", url.Values{
		"locale": {"en"}, "stage": {"todo"}, "note": {"Initial draft"},
	}).AssertValid()
	client.Post("/dashboard/content/"+articleType.ID+"/"+docB+"/review", url.Values{
		"locale": {"en"}, "stage": {"ready_to_review"}, "note": {"Ready for editor"},
	}).AssertValid()

	// Writer CANNOT transition docB to publish-gated `reviewed` stage -> 403 Forbidden!
	client.Post("/dashboard/content/"+articleType.ID+"/"+docB+"/review", url.Values{
		"locale": {"en"}, "stage": {"reviewed"}, "note": {"Attempt self-approval"},
	}).AssertStatus(http.StatusForbidden)

	// Assign Sari as reviewer on docB (Scenario 26).
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docB+"/assignee", url.Values{
		"locale": {"en"}, "assignee": {writerUser.ID},
	}).AssertValid()

	// 1. Delete current FIRST stage (`todo`) -> docA must fall back to NEXT surviving stage (`in_progress`)!
	wf1, err = edactions.UpdateWorkflow(client.Context(), wf1.ID, edactions.WorkflowInput{
		Name:                 wf1.Name,
		RequiredPublishStage: "reviewed",
		TypeIDs:              []string{articleType.ID},
		Stages: []models.ReviewStage{
			{Key: "in_progress", Name: "In Progress", Color: "blue"},
			{Key: "ready_to_review", Name: "Ready to Review", Color: "amber"},
			{Key: "reviewed", Name: "Reviewed", Color: "green", RequirePublishRight: true},
		},
	})
	if err != nil {
		t.Fatalf("remove first stage: %v", err)
	}
	revA, err := edactions.GetReviewForType(client.Context(), articleType.ID, docA, "en")
	if err != nil || revA.Stage != "in_progress" {
		t.Fatalf("expected docA in deleted first stage to fall back to NEXT stage (in_progress), got %+v (err=%v)", revA, err)
	}

	// 2. Delete OCCUPIED LATER stage (`ready_to_review`) -> docB must fall back to PREVIOUS surviving stage (`in_progress`)!
	wf1, err = edactions.UpdateWorkflow(client.Context(), wf1.ID, edactions.WorkflowInput{
		Name:                 wf1.Name,
		RequiredPublishStage: "reviewed",
		TypeIDs:              []string{articleType.ID},
		Stages: []models.ReviewStage{
			{Key: "in_progress", Name: "In Progress", Color: "blue"},
			{Key: "reviewed", Name: "Reviewed", Color: "green", RequirePublishRight: true},
		},
	})
	if err != nil {
		t.Fatalf("remove occupied later stage: %v", err)
	}
	revB, err := edactions.GetReviewForType(client.Context(), articleType.ID, docB, "en")
	if err != nil || revB.Stage != "in_progress" || revB.Assignee != writerUser.ID {
		t.Fatalf("expected docB in deleted later stage to fall back to PREVIOUS stage (in_progress) preserving assignee, got %+v (err=%v)", revB, err)
	}

	// 3. Locale creation isolation (Scenario 27): approve docB in `en`, then create `fr` variant ->
	// `fr` starts at workflow's first stage (`in_progress`) and does NOT inherit `en`'s `reviewed` approval!
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docB+"/review", url.Values{
		"locale": {"en"}, "stage": {"reviewed"}, "note": {"Approved EN"},
	}).AssertValid()
	frVals, _ := json.Marshal(map[string]any{titleID: "Article Francais"})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docB, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "operationId": {"d16-doc-b-fr"}, "changesJson": {string(frVals)}, "clearJson": {"[]"},
	}).AssertValid()
	revBFr, err := edactions.GetReviewForType(client.Context(), articleType.ID, docB, "fr")
	if err != nil || revBFr.Stage != "in_progress" {
		t.Fatalf("new fr locale must start in first workflow stage (in_progress), not inherit en approval; got %+v", revBFr)
	}
	// Publishing unapproved `fr` is blocked by the workflow gate!
	frEntry, err := entries.Get(client.Context(), models.FullAccess(admin.Email), articleType.ID, docB, "fr")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docB+"/publish", url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"},
		"expectedDraft": {frEntry.DraftID}, "expectedPublished": {frEntry.PublishedID},
	}).AssertInvalid("form")

	// 4. Workflow transfer (Scenario 28): create Workflow 2 and transfer Articles with explicit migrationStage ->
	// existing reviews move to Workflow 2's migrationStage while preserving assignee!
	wf2, err := edactions.CreateWorkflow(client.Context(), edactions.WorkflowInput{
		Name:                 "Compliance Pipeline",
		RequiredPublishStage: "legal_signoff",
		MigrationStage:       "triage",
		TypeIDs:              []string{articleType.ID},
		Stages: []models.ReviewStage{
			{Key: "triage", Name: "Triage", Color: "slate"},
			{Key: "legal_signoff", Name: "Legal Signoff", Color: "green", RequirePublishRight: true},
		},
	})
	if err != nil {
		t.Fatalf("create & transfer to wf2: %v", err)
	}
	revBAfterTransfer, err := edactions.GetReviewForType(client.Context(), articleType.ID, docB, "en")
	if err != nil || revBAfterTransfer.WorkflowID != wf2.ID || revBAfterTransfer.Stage != "triage" || revBAfterTransfer.Assignee != writerUser.ID {
		t.Fatalf("expected docB migrated to wf2 triage preserving assignee, got %+v (err=%v)", revBAfterTransfer, err)
	}

	// Verify audit trail captured stage remapping and workflow transfer!
	remapAudit, err := auditactions.Search(client.Context(), auditactions.Filter{Event: "workflow.stages_remapped"})
	if err != nil || len(remapAudit.Items) < 2 {
		t.Fatalf("expected >=2 workflow.stages_remapped audit entries, got %+v (err=%v)", remapAudit.Items, err)
	}
	transferAudit, err := auditactions.Search(client.Context(), auditactions.Filter{Event: "workflow.types_transferred"})
	if err != nil || len(transferAudit.Items) < 2 {
		t.Fatalf("expected >=2 workflow.types_transferred audit entries, got %+v (err=%v)", transferAudit.Items, err)
	}
}
