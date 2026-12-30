package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/bootstrap"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

const assignmentPostTypesPath = "/dashboard/post-types"

type assignmentRequest struct {
	RevisionID    string   `json:"revisionId"`
	TermIDs       []string `json:"termIds"`
	PrimaryTermID string   `json:"primaryTermId"`
}

func TestTermAssignmentsPublishedArchive(t *testing.T) {
	client := tests.InstalledWithOptions(t, bootstrap.Options())
	ctx := client.Context()
	admin := models.FullAccess("admin")
	vocabulary, err := taxonomies.CreateVocabulary(ctx, admin, taxonomies.VocabularyInput{Key: "regions", Singular: "Region", Plural: "Regions", MaxDepth: 2})
	if err != nil {
		t.Fatal(err)
	}
	first, err := taxonomies.CreateTerm(ctx, admin, vocabulary.ID, taxonomies.TermInput{Name: "North", Slug: "north"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := taxonomies.CreateTerm(ctx, admin, vocabulary.ID, taxonomies.TermInput{Name: "South", Slug: "south"})
	if err != nil {
		t.Fatal(err)
	}
	fields, _ := json.Marshal([]models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}, {Key: "slug", Label: "Slug", Kind: "slug", Required: true}})
	client.Post(assignmentPostTypesPath, url.Values{"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fields)}}).AssertValid()
	var pt models.PostType
	client.Get(assignmentPostTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(v models.PostType) bool { pt = v; return v.ID != "" }).Etc()
	})
	client.Post(assignmentPostTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	ids := map[string]string{}
	for _, field := range pt.Fields {
		ids[field.Key] = field.ID
	}
	values, _ := json.Marshal(map[string]string{ids["title"]: "Public title", ids["slug"]: "public-title"})
	base := "/dashboard/content/" + pt.ID
	client.Post(base, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"term-assignment-create"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	var entry models.Entry
	client.Get(base).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(v models.Entry) bool { entry = v; return v.ID != "" }).Etc()
	})
	client.Post(base+"/"+entry.ID+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""}}).AssertValid()
	path := base + "/" + entry.ID + "/term-assignments"
	client.WithoutRedirects().PostJSON(path, assignmentRequest{RevisionID: entry.DraftID, TermIDs: []string{second.ID, first.ID}, PrimaryTermID: first.ID}).AssertStatus(303)
	client.AssertDatabaseHas("term_assignments", db.Values{"revision_id": entry.DraftID, "term_id": second.ID, "position": 0, "is_primary": false})
	client.AssertDatabaseHas("term_assignments", db.Values{"revision_id": entry.DraftID, "term_id": first.ID, "position": 1, "is_primary": true})
	archive := "/archive/regions/" + first.ID
	client.Get(archive).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("count", func(v int) bool { return v == 1 }).Where("items.0.title", func(v string) bool { return v == "Public title" }).Etc()
	})
	client.PostJSON(path, assignmentRequest{RevisionID: entry.DraftID, TermIDs: []string{first.ID, first.ID}, PrimaryTermID: first.ID}).AssertStatus(422)
	client.PostJSON(path, assignmentRequest{RevisionID: entry.DraftID, TermIDs: []string{second.ID}, PrimaryTermID: first.ID}).AssertStatus(422)
	client.PostJSON(path, assignmentRequest{RevisionID: "stale", TermIDs: []string{first.ID}, PrimaryTermID: first.ID}).AssertStatus(422)
	client.AssertDatabaseCount("term_assignments", 2)
	client.Post(base+"/"+entry.ID+"/unpublish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {entry.DraftID}, "mode": {"keep_draft"}}).AssertValid()
	client.Get(archive).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) { props.Where("count", func(v int) bool { return v == 0 }).Etc() })
}
