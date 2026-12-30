package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestPublicationIntegrity(t *testing.T) {
	const setupToken = "test-setup-token-with-at-least-32-bytes"
	const postTypesPath = "/dashboard/post-types"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"integrity@example.com"},
		"password": {"sufficiently long password"}, "password_confirmation": {"sufficiently long password"},
		"site_name": {"Integrity"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "integrity@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	fields, _ := json.Marshal([]models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}})
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"integrity_articles"}, "kind": {"collection"}, "fieldsJson": {string(fields)},
	}).AssertValid()
	var pt models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	workspace := "/dashboard/content/" + pt.ID
	values, _ := json.Marshal(map[string]string{pt.Fields[0].ID: "First"})
	client.ActingAs(&admin).Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"integrity-create-00001"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	var docs []models.Entry
	client.ActingAs(&admin).Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { docs = value; return len(value) == 1 }).Etc()
	})
	doc := docs[0]
	base := workspace + "/" + doc.ID
	preview := base + "/preview?revision=" + url.QueryEscape(doc.DraftID)
	client.NewBrowser().Get(preview).AssertRedirect("/auth/login")
	editor := client.NewBrowser().ActingAs(&admin)
	editor.Get(preview).AssertStatus(404)
	editor.Get(base + "/edit").AssertOK()
	editor.Get(preview).AssertOK().AssertHeader("Cache-Control", "no-store")
	editor.Travel(10 * time.Minute)
	editor.Get(preview).AssertStatus(404)
	editor.Get(base + "/edit").AssertOK()
	editor.Get(preview).AssertOK()
	client.ActingAs(&admin).Get(base + "/preview?revision=wrong").AssertStatus(404)
	client.ActingAs(&admin).Get(base + "/preview").AssertStatus(404)
	client.ActingAs(&admin).Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}}).AssertInvalid()
	client.ActingAs(&admin).Post(base+"/publish", url.Values{"expectedDraft": {doc.DraftID}, "expectedPublished": {""}}).AssertInvalid()
	client.ActingAs(&admin).Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {"wrong"}}).AssertInvalid()
	if _, err := entries.GetPublishedBySlug(client.Context(), "integrity_articles", doc.ID, ""); err != models.ErrNotFound {
		t.Fatalf("stale publish changed live state: %v", err)
	}
	client.ActingAs(&admin).Post(base+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {""}}).AssertValid()
	client.ActingAs(&admin).Post(base+"/unpublish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {""}}).AssertInvalid()
	if _, err := entries.GetPublishedBySlug(client.Context(), "integrity_articles", doc.ID, ""); err != nil {
		t.Fatalf("stale withdrawal changed live state: %v", err)
	}
	client.ActingAs(&admin).Post(base+"/unpublish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {doc.DraftID}}).AssertValid()
	client.ActingAs(&admin).Get(base + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.draftId", func(value string) bool { return value == doc.DraftID }).Etc()
	})
}
