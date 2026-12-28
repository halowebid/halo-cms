package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestRoleSeparationBetweenDesignActivationAndContent(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Role Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Create a staff member who will receive draft-only schema design access (B02).
	client.ActingAs(&admin).Post("/dashboard/users", url.Values{
		"name": {"Designer"}, "email": {"designer@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	designerUser, err := model.Query[models.User]().WhereEq("email", "designer@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Create draft-only schema designer role via admin endpoint.
	client.ActingAs(&admin).Post("/dashboard/roles", url.Values{
		"name":          {"Schema Designer"},
		"key":           {"schema_designer"},
		"designTypes":   {"true"},
		"activateTypes": {"false"},
		"manageContent": {"false"},
		"contentScope":  {"own"},
	}).AssertRedirect("/dashboard/users")

	rolesList, err := models.ListRoles(client.Context())
	if err != nil || len(rolesList) != 1 {
		t.Fatalf("expected 1 role, got %v %+v", err, rolesList)
	}
	client.ActingAs(&admin).Post("/dashboard/roles/assignments", url.Values{
		"subject": {designerUser.ID},
		"roleId":  {rolesList[0].ID},
	}).AssertRedirect("/dashboard/users")

	// Sign in as Schema Designer.
	designer := client.NewBrowser()
	designer.Post("/auth/login", url.Values{"email": {"designer@example.com"}, "password": {password}}).AssertRedirect("/dashboard")

	// Designer sees design permission, no private overview counts or content navigation.
	designer.Get("/dashboard").AssertOK().
		AssertProp("menuDesignTypes", true).
		AssertProp("menuActivateTypes", false).
		AssertProp("menuManageContent", false).
		AssertPropMissing("overview").
		AssertPropMissing("contentNavigation")

	// Designer can draft a new post type, but cannot activate it (403) or access entries (403).
	fieldsJSON, _ := json.Marshal([]models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}})
	designer.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid().AssertInertia("post-types/edit")

	var pt models.PostType
	designer.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	designer.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertStatus(403)

	// Admin activates it and creates a private draft.
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()
	entryJSON, _ := json.Marshal(map[string]any{pt.Fields[0].ID: "Secret Draft"})
	client.ActingAs(&admin).Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"adminSecretDraft00001"}, "changesJson": {string(entryJSON)}, "clearJson": {"[]"},
	}).AssertValid()

	// Designer still cannot inspect private records or open the content workspace (403).
	designer.Get("/dashboard/content/" + pt.ID).AssertStatus(403)
	designer.Post("/dashboard/roles", url.Values{"name": {"Escalated"}, "key": {"escalated"}}).AssertStatus(403)
}
