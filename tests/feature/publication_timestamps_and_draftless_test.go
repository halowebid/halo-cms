package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestPublicationTimestampsAndDraftDisabledImmediateSave(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	scope := models.FullAccess(admin.Email)

	// 1. Draft-enabled type: verify publishedAt vs firstPublishedAt across publish, edit, republish, unpublish, republish (D08).
	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	titleID := articleType.Fields[0].ID

	initVals, _ := json.Marshal(map[string]any{titleID: "First Draft"})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"d08-art-1"}, "changesJson": {string(initVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	draftOnly, err := entries.Get(client.Context(), scope, articleType.ID, docID, "")
	if err != nil {
		t.Fatal(err)
	}
	if draftOnly.PublishedAt != "" || draftOnly.FirstPublishedAt != "" {
		t.Fatalf("unpublished draft must have empty timestamps, got pub=%q first=%q", draftOnly.PublishedAt, draftOnly.FirstPublishedAt)
	}

	// Publish at t1.
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articleType.CandidateID}, "expectedDraft": {draftOnly.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	pub1, _ := entries.Get(client.Context(), scope, articleType.ID, docID, "")
	if pub1.PublishedAt == "" || pub1.FirstPublishedAt == "" || pub1.PublishedAt != pub1.FirstPublishedAt {
		t.Fatalf("initial publish should set identical publishedAt and firstPublishedAt, got pub=%q first=%q", pub1.PublishedAt, pub1.FirstPublishedAt)
	}
	t1 := pub1.FirstPublishedAt

	// Travel +1h and edit draft (without publishing) -> publishedAt and firstPublishedAt remain t1!
	client.Travel(1 * time.Hour)
	editVals, _ := json.Marshal(map[string]any{titleID: "Edited Draft"})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "expectedDraft": {pub1.DraftID},
		"operationId": {"d08-art-2"}, "changesJson": {string(editVals)}, "clearJson": {"[]"},
	}).AssertValid()
	afterEdit, _ := entries.Get(client.Context(), scope, articleType.ID, docID, "")
	if afterEdit.PublishedAt != t1 || afterEdit.FirstPublishedAt != t1 {
		t.Fatalf("draft edit must not change publishedAt/firstPublishedAt: got pub=%q first=%q want=%q", afterEdit.PublishedAt, afterEdit.FirstPublishedAt, t1)
	}

	// Travel +1h and republish at t2 -> publishedAt advances to t2, firstPublishedAt stays t1!
	client.Travel(1 * time.Hour)
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articleType.CandidateID}, "expectedDraft": {afterEdit.DraftID}, "expectedPublished": {afterEdit.PublishedID},
	}).AssertValid()
	pub2, _ := entries.Get(client.Context(), scope, articleType.ID, docID, "")
	if pub2.PublishedAt == t1 || pub2.FirstPublishedAt != t1 {
		t.Fatalf("republish should advance publishedAt while preserving firstPublishedAt=%q, got pub=%q first=%q", t1, pub2.PublishedAt, pub2.FirstPublishedAt)
	}
	t2 := pub2.PublishedAt

	// Travel +1h and unpublish -> publishedAt cleared, firstPublishedAt STILL preserved at t1!
	client.Travel(1 * time.Hour)
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/unpublish", url.Values{
		"schemaRevision": {articleType.CandidateID}, "expectedDraft": {pub2.DraftID}, "expectedPublished": {pub2.PublishedID}, "mode": {"keep_draft"},
	}).AssertValid()
	unpub, _ := entries.Get(client.Context(), scope, articleType.ID, docID, "")
	if unpub.PublishedAt != "" || unpub.FirstPublishedAt != t1 {
		t.Fatalf("unpublish should clear publishedAt while preserving firstPublishedAt=%q, got pub=%q first=%q", t1, unpub.PublishedAt, unpub.FirstPublishedAt)
	}

	// Travel +1h and republish at t3 -> publishedAt advances to t3 (> t2), firstPublishedAt STILL equals t1!
	client.Travel(1 * time.Hour)
	auth.Post("/dashboard/content/"+articleType.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {articleType.CandidateID}, "expectedDraft": {unpub.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	pub3, _ := entries.Get(client.Context(), scope, articleType.ID, docID, "")
	if pub3.PublishedAt == "" || pub3.PublishedAt == t2 || pub3.FirstPublishedAt != t1 {
		t.Fatalf("republish after unpublish should set fresh publishedAt while preserving firstPublishedAt=%q, got pub=%q first=%q", t1, pub3.PublishedAt, pub3.FirstPublishedAt)
	}

	// 2. Draft-disabled type (`draftsDisabled: true`): every save is immediately live/current (D08)!
	fieldsJSON, _ := json.Marshal([]models.Field{{Key: "message", Label: "Message", Kind: "text", Required: true}, {Key: "email", Label: "Email", Kind: "email"}})
	res := auth.Post("/dashboard/post-types", url.Values{
		"label":          {"Announcement"},
		"plural":         {"Announcements"},
		"key":            {"announcements"},
		"kind":           {"collection"},
		"draftsDisabled": {"true"},
		"fieldsJson":     {string(fieldsJSON)},
	})
	var annType models.PostType
	res.AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("postType", func(v models.PostType) bool { annType = v; return v.ID != "" && v.DraftsDisabled }).Etc()
	})
	annTypeID := annType.ID
	auth.Post("/dashboard/post-types/"+annTypeID+"/activations", url.Values{
		"candidateId": {annType.CandidateID}, "activeId": {""},
	}).AssertValid()
	auth.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId": {annTypeID}, "publicRead": {"true"}, "allowedFieldsCsv": {"message"}, "apiVersion": {"1"},
	}).AssertValid()

	msgFieldID := annType.Fields[0].ID
	invalidEmail, err := json.Marshal(map[string]string{msgFieldID: "Invalid notice", annType.Fields[1].ID: "incomplete"})
	if err != nil {
		t.Fatal(err)
	}
	auth.From("/dashboard/content/"+annTypeID+"/create").Post("/dashboard/content/"+annTypeID, url.Values{"schemaRevision": {annType.CandidateID}, "operationId": {"draftless-email"}, "changesJson": {string(invalidEmail)}, "clearJson": {"[]"}}).AssertInvalid("form", "email")
	v1, _ := json.Marshal(map[string]any{msgFieldID: "Immediate Live Notice"})
	auth.Post("/dashboard/content/"+annTypeID, url.Values{
		"schemaRevision": {annType.CandidateID}, "operationId": {"d08-ann-1"}, "changesJson": {string(v1)}, "clearJson": {"[]"},
	}).AssertValid()

	// Without calling /publish, Delivery API immediately serves the saved announcement!
	client.Get("/api/v2/announcements").AssertOK().AssertSee("Immediate Live Notice")

	var annDocID string
	auth.Get("/dashboard/content/" + annTypeID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { annDocID = v; return v != "" }).Etc()
	})
	ann1, _ := entries.Get(client.Context(), scope, annTypeID, annDocID, "")
	if ann1.PublicationState != "published" || ann1.PublishedAt == "" || ann1.FirstPublishedAt != ann1.PublishedAt {
		t.Fatalf("draft-disabled create should be immediately published with timestamps, got %+v", ann1)
	}

	// Travel +2h and save an edit -> immediately current in Delivery API with new publishedAt and preserved firstPublishedAt!
	client.Travel(2 * time.Hour)
	v2, _ := json.Marshal(map[string]any{msgFieldID: "Updated Live Notice"})
	auth.Patch("/dashboard/content/"+annTypeID+"/"+annDocID, url.Values{
		"schemaRevision": {annType.CandidateID}, "expectedDraft": {ann1.DraftID},
		"operationId": {"d08-ann-2"}, "changesJson": {string(v2)}, "clearJson": {"[]"},
	}).AssertValid()
	client.Get("/api/v2/announcements").AssertOK().AssertSee("Updated Live Notice").AssertDontSee("Immediate Live Notice")
	ann2, _ := entries.Get(client.Context(), scope, annTypeID, annDocID, "")
	if ann2.PublicationState != "published" || ann2.PublishedAt == ann1.PublishedAt || ann2.FirstPublishedAt != ann1.FirstPublishedAt {
		t.Fatalf("draft-disabled update should stay immediately published and preserve firstPublishedAt, got before=%+v after=%+v", ann1, ann2)
	}
}
