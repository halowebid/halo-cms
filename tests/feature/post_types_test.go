package feature_test

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

const postTypesPath = "/dashboard/post-types"

func TestPostTypeAccess(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"}, "password": {password}, "password_confirmation": {password}, "site_name": {"Studio CMS"}, "site_language": {"en"}, "site_timezone": {"UTC"}}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Get(postTypesPath).AssertRedirect("/auth/login")
	client.Post(postTypesPath, nil).AssertRedirect("/auth/login")
	client.ActingAs(&admin).Get(postTypesPath + "/create").AssertOK().AssertInertia("post-types/create")
	client.ActingAs(&admin).Post("/dashboard/users", url.Values{"name": {"Member"}, "email": {"member@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	member := client.NewBrowser()
	member.Post("/auth/login", url.Values{"email": {"member@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	member.Get("/dashboard").AssertOK().AssertPropMissing("contentNavigation")
	member.Get(postTypesPath).AssertStatus(403)
	member.Post(postTypesPath, nil).AssertStatus(403)
	member.Post(postTypesPath+"/properties/activations", nil).AssertStatus(403)
	member.Post("/dashboard/content/properties", nil).AssertStatus(403)
	client.AssertDatabaseCount("content_revisions", 0)
}

func TestPostTypePrivateDraft(t *testing.T) {
	database := filepath.Join(t.TempDir(), "garden.sqlite")
	client := openSetupDatabase(t, setupToken, database)
	client.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertRedirect("/setup")
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"off"}, "site_name": {"Garden"},
		"site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	definition := url.Values{"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"}, "fieldsJson": {`[{"id":"","key":"title","kind":"text","label":"Title","required":true},{"id":"","key":"featured","kind":"boolean","label":"Featured","required":false}]`}}
	definition.Set("author", "other")
	client.From(postTypesPath+"/create").Post(postTypesPath, definition).AssertInvalid("form")
	definition.Del("author")
	definition.Add("label", "Another label")
	client.From(postTypesPath+"/create").Post(postTypesPath, definition).AssertInvalid("form")
	definition.Set("label", "Property")
	client.AssertDatabaseCount("post_types", 0)
	client.Post(postTypesPath, definition).AssertValid().AssertInertia("post-types/edit")
	var id string
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("types", 1).Where("types.0.id", func(value string) bool { id = value; return id != "" }).Etc()
	})
	designer := postTypesPath + "/" + id
	workspace := "/dashboard/content/" + id
	client.Get(workspace).AssertStatus(404)
	client.Get("/dashboard").AssertPropMissing("contentNavigation.0")
	loadType := func() models.PostType {
		t.Helper()
		var result models.PostType
		client.Get(designer + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("postType", func(value models.PostType) bool { result = value; return result.ID == id }).Etc()
		})
		return result
	}
	activate := func(pt models.PostType) {
		t.Helper()
		client.Post(designer+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {pt.ActiveID}}).AssertRedirect(workspace).AssertValid()
	}
	pt := loadType()
	if len(pt.Fields) != 2 || pt.Fields[0].ID == "" || pt.Fields[1].ID == "" {
		t.Fatal("missing field identities")
	}
	client.PostJSON(designer+"/activations", map[string]string{"candidateId": pt.CandidateID, "publish": "yes"}).AssertStatus(422).AssertInvalid("form")
	client.Get(workspace).AssertStatus(404)
	activate(pt)
	client.Get("/dashboard").AssertOK().AssertProp("contentNavigation.0.id", id).AssertProp("contentNavigation.0.plural", "Properties").AssertPropMissing("contentNavigation.0.fields")
	client.Get("/").AssertPropMissing("contentNavigation")
	client.Get(workspace + "/create").AssertInertia("entries/create")
	title, featured := pt.Fields[0].ID, pt.Fields[1].ID
	save := url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"createGardenHouse0001"}, "changesJson": {`{"` + title + `":"Garden House","` + featured + `":false}`}, "clearJson": {"[]"}}
	save.Set("status", "published")
	client.From(workspace+"/create").Post(workspace, save).AssertInvalid("form")
	client.AssertDatabaseCount("documents", 0)
	save.Del("status")
	client.Post(workspace, save).AssertValid().AssertInertia("entries/edit")
	client.Post(workspace, save).AssertValid().AssertInertia("entries/edit")
	client.AssertDatabaseCount("content_revisions", 1)
	loadEntries := func(path string) []models.Entry {
		t.Helper()
		var result []models.Entry
		client.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries", func(value []models.Entry) bool { result = value; return result != nil }).Etc()
		})
		return result
	}
	list := loadEntries(workspace + "?search=Garden")
	if len(list) != 1 {
		t.Fatal("expected one matching draft")
	}
	entry := list[0]
	path := workspace + "/" + entry.ID
	pt = loadType()
	fields, err := json.Marshal(append(pt.Fields, models.Field{Key: "area", Label: "Floor area", Kind: "integer"}))
	if err != nil {
		t.Fatal(err)
	}
	definition.Set("candidateId", pt.CandidateID)
	definition.Set("activeId", pt.ActiveID)
	definition.Set("fieldsJson", "[]")
	client.From(designer+"/edit").Patch(designer, definition).AssertInvalid("form")
	client.AssertDatabaseCount("type_revisions", 1)
	client.Get(path+"/edit").AssertOK().AssertProp("entry.values."+featured, false)
	definition.Set("fieldsJson", string(fields))
	client.Patch(designer, definition).AssertValid().AssertRedirect(designer + "/edit")
	next := loadType()
	client.From(designer+"/edit").Patch(designer, definition).AssertInvalid("form")
	client.From(designer+"/edit").Post(designer+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {pt.ActiveID},
	}).AssertInvalid("form")
	client.AssertDatabaseCount("type_revisions", 2)
	client.Get(workspace).AssertProp("postType.activeId", pt.ActiveID)
	activate(next)
	client.NewBrowser().Get(path+"/edit").AssertOK().AssertProp("entry.id", entry.ID).AssertProp("entry.values."+title, "Garden House").AssertProp("entry.values."+featured, false).AssertProp("postType.fields.2.label", "Floor area")
	save.Set("expectedDraft", entry.DraftID)
	save.Set("operationId", "staleGardenHouse00001")
	client.From(path+"/edit").Patch(path, save).AssertInvalid("form")
	client.AssertDatabaseCount("content_revisions", 1)
	action := url.Values{"schemaRevision": {next.CandidateID}, "expectedDraft": {entry.DraftID}, "operationId": {"copyGardenHouse000001"}}
	client.Post(path+"/duplicates", action).AssertValid().AssertInertia("entries/edit")
	list = loadEntries(workspace)
	if len(list) != 2 {
		t.Fatal("missing independent draft")
	}
	for _, duplicate := range list {
		if duplicate.ID == entry.ID {
			continue
		}
		copyPath := workspace + "/" + duplicate.ID
		action.Set("expectedDraft", duplicate.DraftID)
		for _, operation := range []string{"trash", "restore"} {
			action.Set("operationId", operation+"GardenHouse000001")
			client.Post(copyPath+"/"+operation, action).AssertValid().AssertRedirect(workspace)
		}
		client.Get(copyPath+"/edit").AssertOK().AssertProp("entry.status", "draft").AssertProp("entry.values."+featured, false)
	}
	client.Get("/properties").AssertStatus(404)
	reopened := openSetupDatabase(t, setupToken, database)
	reopened.Get(path+"/edit").AssertOK().AssertProp("entry.id", entry.ID).
		AssertProp("entry.values."+featured, false).AssertProp("entry.values."+title, "Garden House")
}

func TestSingletonWorkspaceAndRequiredFieldErrors(t *testing.T) {
	client := tests.New(t)
	definition := url.Values{
		"label":      {"Homepage"},
		"plural":     {"Homepage"},
		"key":        {"homepage"},
		"kind":       {"singleton"},
		"fieldsJson": {`[{"id":"","key":"headline","kind":"text","label":"Headline","required":true},{"id":"","key":"note","kind":"textarea","label":"Note","required":false}]`},
	}
	client.Post(postTypesPath, definition).AssertValid().AssertInertia("post-types/edit")
	var singleton models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { singleton = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + singleton.ID
	client.Post(postTypesPath+"/"+singleton.ID+"/activations", url.Values{"candidateId": {singleton.CandidateID}, "activeId": {""}}).AssertValid().AssertRedirect(workspace)

	// Opening a singleton directly renders the create form when no entry exists yet.
	client.Get(workspace).AssertOK().AssertInertia("entries/create")

	// Missing required headline returns both form and field-level error.
	headlineID := singleton.Fields[0].ID
	missing := url.Values{"schemaRevision": {singleton.CandidateID}, "operationId": {"singletonMissing00001"}, "changesJson": {`{}`}, "clearJson": {"[]"}}
	client.From(workspace).Post(workspace, missing).AssertInvalid("form", "headline")
	client.AssertDatabaseCount("documents", 0)

	// Creating the singleton entry succeeds and opening workspace renders edit directly.
	create := url.Values{"schemaRevision": {singleton.CandidateID}, "operationId": {"singletonCreate000001"}, "changesJson": {`{"` + headlineID + `":"Welcome"}`}, "clearJson": {"[]"}}
	client.Post(workspace, create).AssertValid().AssertInertia("entries/edit").AssertProp("entry.values."+headlineID, "Welcome")

	var entry models.Entry
	client.Get(workspace).AssertOK().AssertInertia("entries/edit").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { entry = value; return value.ID != "" }).Etc()
	})
	client.Get(workspace + "/create").AssertRedirect(workspace + "/" + entry.ID + "/edit")

	// Clearing a required field on update is rejected at that field.
	clearRequired := url.Values{"schemaRevision": {singleton.CandidateID}, "expectedDraft": {entry.DraftID}, "operationId": {"singletonClear0000001"}, "changesJson": {`{}`}, "clearJson": {`["` + headlineID + `"]`}}
	client.From(workspace+"/"+entry.ID+"/edit").Patch(workspace+"/"+entry.ID, clearRequired).AssertInvalid("form", "headline")

	// Duplicating a singleton is rejected.
	dup := url.Values{"schemaRevision": {singleton.CandidateID}, "expectedDraft": {entry.DraftID}, "operationId": {"singletonDup000000001"}}
	client.From(workspace+"/"+entry.ID+"/edit").Post(workspace+"/"+entry.ID+"/duplicates", dup).AssertInvalid("form")
}

func TestEntriesStatusFilter(t *testing.T) {
	client := tests.New(t)
	definition := url.Values{
		"label":      {"Note"},
		"plural":     {"Notes"},
		"key":        {"notes"},
		"kind":       {"collection"},
		"fieldsJson": {`[{"id":"","key":"title","kind":"text","label":"Title","required":true}]`},
	}
	client.Post(postTypesPath, definition).AssertValid()
	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + pt.ID
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()

	titleID := pt.Fields[0].ID
	for i, name := range []string{"Keep", "Remove"} {
		client.Post(workspace, url.Values{
			"schemaRevision": {pt.CandidateID},
			"operationId":    {"createNote000000000" + string(rune('1'+i))},
			"changesJson":    {`{"` + titleID + `":"` + name + `"}`},
			"clearJson":      {"[]"},
		}).AssertValid()
	}
	var listed []models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { listed = value; return len(value) == 2 }).Etc()
	})
	var toTrash models.Entry
	for _, item := range listed {
		if item.Title == "Remove" {
			toTrash = item
		}
	}
	client.Post(workspace+"/"+toTrash.ID+"/trash", url.Values{
		"schemaRevision": {pt.CandidateID},
		"expectedDraft":  {toTrash.DraftID},
		"operationId":    {"trashNote00000000001"},
	}).AssertValid().AssertRedirect(workspace)

	client.Get(workspace + "?status=draft").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("entries", 1).Where("entries.0.title", func(v string) bool { return v == "Keep" }).Etc()
	})
	client.Get(workspace + "?status=in_trash").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("entries", 1).Where("entries.0.title", func(v string) bool { return v == "Remove" }).Etc()
	})
	client.Get(workspace+"?status=published").AssertOK().AssertProp("status", "")
}
