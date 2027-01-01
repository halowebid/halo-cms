package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
)

func TestDeliveryTypeNameConflicts(t *testing.T) {
	client := tests.New(t)
	fields := []models.Field{{Key: "title", Label: "Title", Kind: "text"}}
	original := createAndActivateType(t, client, "News article", "News articles", "news_articles", "collection", "", "", fields)
	for _, key := range []string{"news__articles", "newsarticles", "news_articles_connection"} {
		client.Post(postTypesPath, url.Values{"label": {"Article"}, "plural": {"Articles"}, "key": {key}, "kind": {"collection"}, "fieldsJson": {`[{"key":"title","label":"Title","kind":"text"}]`}}).AssertValid()
		types, err := posttypes.List(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		var draft models.PostType
		for _, pt := range types {
			if pt.Key == key {
				draft = pt
			}
		}
		if draft.ID == "" {
			t.Fatal("missing draft", key)
		}
		path := postTypesPath + "/" + draft.ID
		client.From(path+"/edit").Post(path+"/activations", url.Values{"candidateId": {draft.CandidateID}}).AssertInvalid("form")
		client.AssertDatabaseHas("post_types", db.Values{"id": draft.ID, "active_id": "", "candidate_id": draft.CandidateID})
	}
	client.AssertDatabaseHas("post_types", db.Values{"id": original.ID, "active_id": original.CandidateID})
	createAndActivateType(t, client, "News archive", "News archives", "news_archives", "collection", "", "", fields)
}
