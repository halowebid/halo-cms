package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestMarkdownPublicationRechecksChangedConstraints(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{{Key: "body", Label: "Body", Kind: "markdown", Required: true}})
	pt.ActiveID = pt.CandidateID
	workspace := "/dashboard/content/" + pt.ID
	for i, value := range []string{"# short", "long enough but no heading"} {
		payload, err := json.Marshal(map[string]string{pt.Fields[0].ID: value})
		if err != nil {
			t.Fatal(err)
		}
		auth.Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"markdown-old-" + string(rune('a'+i))}, "changesJson": {string(payload)}, "clearJson": {"[]"}}).AssertValid()
	}
	var drafts []models.Entry
	auth.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(v []models.Entry) bool { drafts = v; return len(v) == 2 }).Etc()
	})
	min := 10
	pt.Fields[0].Constraints = &models.Constraints{MinLength: &min, Pattern: `^#`}
	fields, err := json.Marshal(pt.Fields)
	if err != nil {
		t.Fatal(err)
	}
	designer := postTypesPath + "/" + pt.ID
	auth.Patch(designer, url.Values{"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "candidateId": {pt.CandidateID}, "activeId": {pt.ActiveID}, "fieldsJson": {string(fields)}}).AssertValid()
	var updated models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { updated = value; return value.ID != "" }).Etc()
	})
	auth.Post(designer+"/activations", url.Values{"candidateId": {updated.CandidateID}, "activeId": {pt.ActiveID}}).AssertValid()
	for _, draft := range drafts {
		auth.From(workspace+"/"+draft.ID+"/edit").Post(workspace+"/"+draft.ID+"/publish", url.Values{"schemaRevision": {updated.CandidateID}, "expectedDraft": {draft.DraftID}, "expectedPublished": {""}}).AssertInvalid("form", "body")
		client.AssertDatabaseHas("document_variants", db.Values{"document_id": draft.ID, "draft_id": draft.DraftID, "published_id": ""})
		client.Get("/api/v2/articles/" + draft.ID).AssertStatus(403)
	}
}
