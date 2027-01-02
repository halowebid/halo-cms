package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestDocumentDiscardRejectsStaleDraftWithoutChangingVersions(t *testing.T) {
	client := tests.New(t)
	fields, err := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"},
		"kind": {"collection"}, "fieldsJson": {string(fields)},
	}).AssertValid()
	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()
	ids := map[string]string{}
	for _, field := range pt.Fields {
		ids[field.Key] = field.ID
	}
	initial, err := json.Marshal(map[string]string{ids["title"]: "Published", ids["slug"]: "published"})
	if err != nil {
		t.Fatal(err)
	}
	workspace := "/dashboard/content/" + pt.ID
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"discard-create-00001"},
		"changesJson": {string(initial)}, "clearJson": {"[]"},
	}).AssertValid()
	var original models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { original = value; return value.DraftID != "" }).Etc()
	})
	base := workspace + "/" + original.ID
	client.Post(base+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {original.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	changed, err := json.Marshal(map[string]string{ids["title"]: "New draft"})
	if err != nil {
		t.Fatal(err)
	}
	client.Patch(base, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {original.DraftID},
		"operationId": {"discard-update-00001"}, "changesJson": {string(changed)}, "clearJson": {"[]"},
	}).AssertValid()
	var current models.Entry
	client.Get(base + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			current = value
			return value.Title == "New draft" && value.DraftID != original.DraftID && value.PublishedID == original.DraftID
		}).Etc()
	})
	client.From(base+"/edit").Post(base+"/discard", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {original.DraftID},
	}).AssertInvalid()
	client.Get(base + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return value.Title == "New draft" && value.DraftID == current.DraftID && value.PublishedID == current.PublishedID
		}).Etc()
	})
	client.Get("/content/articles/published").AssertOK().AssertSee("Published").AssertDontSee("New draft")
}
