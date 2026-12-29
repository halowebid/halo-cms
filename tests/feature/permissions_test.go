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

	// Users dashboard exposes configured roles and assignments for administration.
	client.ActingAs(&admin).Get("/dashboard/users").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("roles", func(value []models.Role) bool { return len(value) == 1 && value[0].Key == "schema_designer" }).
			Where("roleAssignments", func(value []models.RoleAssignment) bool {
				return len(value) == 1 && value[0].Subject == designerUser.ID
			}).Etc()
	})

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
	workspace := "/dashboard/content/" + pt.ID
	save := url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"adminSecretDraft00001"}, "changesJson": {string(entryJSON)}, "clearJson": {"[]"},
	}
	var draft models.Entry
	client.ActingAs(&admin).Post(workspace, save).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			draft = value
			return value.ID != "" && value.DraftID != ""
		}).Etc()
	})
	save.Set("operationId", "deniedDraftEdit000001")
	save.Set("expectedDraft", draft.DraftID)
	save.Set("changesJson", `{"`+pt.Fields[0].ID+`":"Unauthorized edit"}`)
	designer.Patch(workspace+"/"+draft.ID, save).AssertStatus(403)
	client.AssertDatabaseCount("content_revisions", 1)
	client.ActingAs(&admin).Get(workspace+"/"+draft.ID+"/edit").AssertProp("entry.draftId", draft.DraftID).
		AssertProp("entry.values."+pt.Fields[0].ID, "Secret Draft")

	// Designer still cannot inspect private records or open the content workspace (403).
	designer.Get("/dashboard/content/" + pt.ID).AssertStatus(403)
	designer.Post("/dashboard/roles", url.Values{"name": {"Escalated"}, "key": {"escalated"}}).AssertStatus(403)
}

func TestFieldLevelAccessAndOwnershipScope(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Editorial"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Admin creates Article type with a restricted internal_notes field.
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "body", Label: "Body", Kind: "textarea", Required: true},
		{Key: "internal_notes", Label: "Internal notes", Kind: "textarea", Required: true},
	})
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()

	var pt models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + pt.ID
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	// Admin creates an entry with internal notes.
	adminPayload, _ := json.Marshal(map[string]any{
		ids["title"]: "Admin Story", ids["body"]: "Top secret", ids["internal_notes"]: "Admin private note",
	})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"adminStory00000000001"}, "changesJson": {string(adminPayload)}, "clearJson": {"[]"},
	}).AssertValid()
	var adminEntries []models.Entry
	client.ActingAs(&admin).Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { adminEntries = value; return len(value) == 1 }).Etc()
	})
	adminDoc := adminEntries[0]

	// Create two authors (Alice and Bob) and assign an own-content Author role denying internal_notes.
	for _, u := range []struct{ name, email string }{{"Alice", "alice@example.com"}, {"Bob", "bob@example.com"}} {
		client.ActingAs(&admin).Post("/dashboard/users", url.Values{
			"name": {u.name}, "email": {u.email}, "password": {password},
		}).AssertRedirect("/dashboard/users")
	}
	aliceUser, _ := model.Query[models.User]().WhereEq("email", "alice@example.com").First(client.Context())
	bobUser, _ := model.Query[models.User]().WhereEq("email", "bob@example.com").First(client.Context())

	client.ActingAs(&admin).Post("/dashboard/roles", url.Values{
		"name":             {"Author"},
		"key":              {"author"},
		"manageContent":    {"true"},
		"contentScope":     {"own"},
		"allowedTypesJson": {`["articles"]`},
		"deniedFieldsJson": {`["articles.internal_notes"]`},
	}).AssertRedirect("/dashboard/users")
	rolesList, _ := models.ListRoles(client.Context())
	authorRole := rolesList[0]
	for _, userID := range []string{aliceUser.ID, bobUser.ID} {
		client.ActingAs(&admin).Post("/dashboard/roles/assignments", url.Values{
			"subject": {userID}, "roleId": {authorRole.ID},
		}).AssertRedirect("/dashboard/users")
	}

	alice := client.NewBrowser()
	alice.Post("/auth/login", url.Values{"email": {"alice@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	bob := client.NewBrowser()
	bob.Post("/auth/login", url.Values{"email": {"bob@example.com"}, "password": {password}}).AssertRedirect("/dashboard")

	// Alice cannot design post types (403) and initially sees 0 drafts in overview and list.
	alice.Get(postTypesPath).AssertStatus(403)
	alice.Get("/dashboard").AssertOK().AssertProp("overview.drafts", 0)
	alice.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("entries", 0).Etc()
	})
	// Alice cannot access Admin's entry (404).
	alice.Get(workspace + "/" + adminDoc.ID + "/edit").AssertStatus(404)

	// Alice cannot submit denied field internal_notes (403).
	forgedField, _ := json.Marshal(map[string]any{
		ids["title"]: "Alice Story", ids["body"]: "Hello", ids["internal_notes"]: "Forged",
	})
	alice.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"aliceForgedField00001"}, "changesJson": {string(forgedField)}, "clearJson": {"[]"},
	}).AssertStatus(403)

	// Alice creates her own article without internal_notes (required skipped for denied field).
	alicePayload, _ := json.Marshal(map[string]any{
		ids["title"]: "Alice Story", ids["body"]: "Written by Alice",
	})
	alice.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"aliceCreateStory00001"}, "changesJson": {string(alicePayload)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit")

	var aliceEntries []models.Entry
	alice.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("entries", 1).Where("entries", func(value []models.Entry) bool { aliceEntries = value; return true }).Etc()
	})
	aliceDoc := aliceEntries[0]
	alice.Get("/dashboard").AssertOK().AssertProp("overview.drafts", 1)

	// Bob still sees 0 drafts and gets 404 on Alice's entry.
	bob.Get("/dashboard").AssertOK().AssertProp("overview.drafts", 0)
	bob.Get(workspace + "/" + aliceDoc.ID + "/edit").AssertStatus(404)

	// Admin adds internal_notes to Alice's article; Alice cannot see it, and updating title preserves it!
	editorNote, _ := json.Marshal(map[string]any{ids["internal_notes"]: "Editorial review note"})
	client.ActingAs(&admin).Patch(workspace+"/"+aliceDoc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {aliceDoc.DraftID}, "operationId": {"adminAddNote000000001"}, "changesJson": {string(editorNote)}, "clearJson": {"[]"},
	}).AssertValid()

	var aliceReloaded models.Entry
	alice.Get(workspace + "/" + aliceDoc.ID + "/edit").AssertOK().
		AssertPropMissing("entry.values." + ids["internal_notes"]).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entry", func(value models.Entry) bool { aliceReloaded = value; return true }).
				Count("postType.fields", 2).Etc()
		})

	aliceTitleUpdate, _ := json.Marshal(map[string]any{ids["title"]: "Alice Revised Story"})
	alice.Patch(workspace+"/"+aliceDoc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {aliceReloaded.DraftID}, "operationId": {"aliceUpdateTitle00001"}, "changesJson": {string(aliceTitleUpdate)}, "clearJson": {"[]"},
	}).AssertValid()

	// Admin verifies Alice's edit preserved the hidden internal_notes intact.
	client.ActingAs(&admin).Get(workspace+"/"+aliceDoc.ID+"/edit").AssertOK().
		AssertProp("entry.values."+ids["title"], "Alice Revised Story").
		AssertProp("entry.values."+ids["internal_notes"], "Editorial review note")
}
