package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestDraftlessUpdateRequiresPublishPermissionForEntryOwner(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	fields, err := json.Marshal([]models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}})
	if err != nil {
		t.Fatal(err)
	}
	var postType models.PostType
	admin.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"},
		"draftsDisabled": {"true"}, "fieldsJson": {string(fields)},
	}).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("postType", func(value models.PostType) bool {
			postType = value
			return value.ID != "" && value.DraftsDisabled && len(value.Fields) == 1
		}).Etc()
	})
	admin.Post(postTypesPath+"/"+postType.ID+"/activations", url.Values{
		"candidateId": {postType.CandidateID}, "activeId": {""},
	}).AssertValid()

	path := "/dashboard/content/" + postType.ID
	original, err := json.Marshal(map[string]string{postType.Fields[0].ID: "Original article"})
	if err != nil {
		t.Fatal(err)
	}
	admin.Post(path, url.Values{
		"schemaRevision": {postType.CandidateID}, "operationId": {"create-original"},
		"changesJson": {string(original)}, "clearJson": {"[]"},
	}).AssertValid()
	var entry models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool {
			entry = value
			return value.ID != "" && value.PublishedID != "" && value.PublicationState == "published"
		}).Etc()
	})

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{
		"name": {"Scoped editor"}, "email": {"scoped-editor@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "scoped-editor@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []models.Role{
		{Name: "All editors", Key: "all_editors", ContentScope: "all", ContentActions: map[string][]string{"articles": {"read", "update"}}},
		{Name: "Own publishers", Key: "own_publishers", ContentScope: "own", ContentActions: map[string][]string{"articles": {"publish"}}},
	} {
		created, err := models.CreateRole(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := models.AssignRole(ctx, user.ID, created.ID); err != nil {
			t.Fatal(err)
		}
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	base := path + "/" + entry.ID
	staff.Get(base+"/edit").AssertOK().AssertProp("entry.values."+postType.Fields[0].ID, "Original article")
	changed, err := json.Marshal(map[string]string{postType.Fields[0].ID: "Unauthorized change"})
	if err != nil {
		t.Fatal(err)
	}
	staff.Patch(base, url.Values{
		"schemaRevision": {postType.CandidateID}, "expectedDraft": {entry.DraftID},
		"operationId": {"unauthorized-update"}, "changesJson": {string(changed)}, "clearJson": {"[]"},
	}).AssertStatus(http.StatusNotFound)
	admin.Get(base+"/edit").AssertOK().AssertProp("entry.values."+postType.Fields[0].ID, "Original article").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return value.DraftID == entry.DraftID && value.PublishedID == entry.PublishedID && value.Status == entry.Status && value.PublicationState == entry.PublicationState
		}).Etc()
	})
}
