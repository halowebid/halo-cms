package feature_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestPrivilegedPermanentDeleteSeparateFromTrashAndRestore(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	pt := createAndActivateType(t, auth, "Post", "Posts", "posts", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Unique: true},
	})
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	vals, _ := json.Marshal(map[string]any{ids["title"]: "Disposable Post", ids["slug"]: "disposable-post"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"d18-create-1"}, "changesJson": {string(vals)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	loadDraft := func() models.Entry {
		entry, err := entries.Get(client.Context(), models.FullAccess(admin.Email), pt.ID, docID, "")
		if err != nil {
			t.Fatalf("get entry: %v", err)
		}
		return entry
	}

	// Publish, then unpublish, then trash and restore: restoring a trashed item must NEVER auto-republish (D18).
	e := loadDraft()
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {e.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	client.Get("/content/posts/disposable-post").AssertOK()

	e = loadDraft()
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/unpublish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {e.DraftID}, "expectedPublished": {e.PublishedID}, "mode": {"keep_draft"},
	}).AssertValid()

	e = loadDraft()
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/trash", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {e.DraftID}, "operationId": {"d18-trash-1"},
	}).AssertValid()

	e = loadDraft()
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/restore", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {e.DraftID}, "operationId": {"d18-restore-1"},
	}).AssertValid()
	if restored := loadDraft(); restored.PublishedID != "" || restored.Status != "draft" {
		t.Fatalf("restoring trashed entry should remain unpublished draft, got %+v", restored)
	}
	client.Get("/content/posts/disposable-post").AssertStatus(http.StatusNotFound)

	// Attempting permanent delete while NOT trashed is rejected (422).
	auth.Delete("/dashboard/content/" + pt.ID + "/" + docID + "/permanent?confirmId=" + docID).AssertInvalid("status")

	// Trash again, then verify non-admin scope is denied (separate privileged action).
	e = loadDraft()
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/trash", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {e.DraftID}, "operationId": {"d18-trash-2"},
	}).AssertValid()

	nonAdmin := models.AccessScope{Actor: "editor@example.com", CanManageContent: true, CanPublishContent: true}
	if err := entries.PermanentDelete(client.Context(), nonAdmin, pt.ID, docID, docID); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("expected non-admin permanent delete to be forbidden, got %v", err)
	}

	// Wrong confirmation ID rejected (422).
	auth.Delete("/dashboard/content/" + pt.ID + "/" + docID + "/permanent?confirmId=wrong-id").AssertInvalid("confirmId")

	// Privileged admin permanent delete succeeds (204), removes document/claims, and writes audit trail.
	auth.Delete("/dashboard/content/" + pt.ID + "/" + docID + "/permanent?confirmId=" + docID).AssertStatus(http.StatusNoContent)
	client.AssertDatabaseCount("documents", 0)
	client.AssertDatabaseCount("content_revisions", 0)
	client.AssertDatabaseCount("cms_audit_logs", 1)
}
