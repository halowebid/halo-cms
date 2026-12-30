package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestPublishUnpublishDiscardLifecycleAndPreview(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Publishing Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())

	// Create a writer without publish permission.
	client.ActingAs(&admin).Post("/dashboard/users", url.Values{
		"name": {"Writer"}, "email": {"writer@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	writerUser, _ := model.Query[models.User]().WhereEq("email", "writer@example.com").First(client.Context())
	client.ActingAs(&admin).Post("/dashboard/roles", url.Values{
		"name": {"Writer"}, "key": {"writer"}, "manageContent": {"true"}, "publishContent": {"false"}, "contentScope": {"all"},
	}).AssertRedirect("/dashboard/users")
	rolesList, _ := models.ListRoles(client.Context())
	client.ActingAs(&admin).Post("/dashboard/roles/assignments", url.Values{
		"subject": {writerUser.ID}, "roleId": {rolesList[0].ID},
	}).AssertRedirect("/dashboard/users")

	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
		{Key: "body", Label: "Body", Kind: "textarea"},
	})
	client.ActingAs(&admin).Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	client.ActingAs(&admin).Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	client.ActingAs(&admin).Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	workspace := "/dashboard/content/" + pt.ID

	// 1. Save new draft A -> private draft, not published.
	draftA, _ := json.Marshal(map[string]any{ids["title"]: "Draft A", ids["slug"]: "story-a", ids["body"]: "Live body A"})
	client.ActingAs(&admin).Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"pubCreateA00000000001"}, "changesJson": {string(draftA)}, "clearJson": {"[]"},
	}).AssertValid()

	var list []models.Entry
	client.ActingAs(&admin).Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { list = value; return len(value) == 1 }).Etc()
	})
	doc := list[0]
	if doc.PublicationState != "draft" {
		t.Fatalf("expected initial state draft, got %q", doc.PublicationState)
	}
	if _, err := entries.GetPublishedBySlug(client.Context(), "articles", "story-a", ""); err != models.ErrNotFound {
		t.Fatalf("unpublished draft must not be visible publicly, got err=%v", err)
	}

	// Writer without publish permission gets 403 on /publish.
	writer := client.NewBrowser()
	writer.Post("/auth/login", url.Values{"email": {"writer@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	writer.Post(workspace+"/"+doc.ID+"/publish", url.Values{
		"expectedPublished": {""},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {doc.DraftID},
	}).AssertStatus(403)

	// 2. Admin publishes A -> publicationState == "published", live returns A.
	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/publish", url.Values{
		"expectedPublished": {""},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {doc.DraftID},
	}).AssertValid()

	pubA, err := entries.GetPublishedBySlug(client.Context(), "articles", "story-a", "")
	if err != nil || pubA.Title != "Draft A" {
		t.Fatalf("expected published Draft A, got err=%v doc=%+v", err, pubA)
	}

	// 3. Edit to revision B -> state is "modified"; draft preview shows B while published stays A!
	draftB, _ := json.Marshal(map[string]any{ids["title"]: "Draft B", ids["body"]: "Modified body B"})
	client.ActingAs(&admin).Patch(workspace+"/"+doc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "operationId": {"pubEditB0000000000001"},
		"changesJson": {string(draftB)}, "clearJson": {"[]"},
	}).AssertValid()

	var modEntry models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { modEntry = value; return value.PublicationState == "modified" }).Etc()
	})
	pubStillA, err := entries.GetPublishedBySlug(client.Context(), "articles", "story-a", "")
	if err != nil || pubStillA.Title != "Draft A" {
		t.Fatalf("live published content must stay Draft A while draft B is modified, got %+v", pubStillA)
	}
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/preview?revision=" + modEntry.DraftID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("document.title", func(v string) bool { return v == "Draft B" }).
			Where("document.isPreview", func(v bool) bool { return v }).Etc()
	})

	// 4. Discard changes -> draft reverts to A ("published"), live stays A.
	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/discard", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {modEntry.DraftID},
	}).AssertValid()
	var afterDiscard models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			afterDiscard = value
			return value.Title == "Draft A" && value.PublicationState == "published"
		}).Etc()
	})

	// 5. Edit to C, then Unpublish with keep_draft -> live removed, draft stays C.
	draftC, _ := json.Marshal(map[string]any{ids["title"]: "Draft C"})
	client.ActingAs(&admin).Patch(workspace+"/"+doc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {afterDiscard.DraftID}, "operationId": {"pubEditC0000000000001"},
		"changesJson": {string(draftC)}, "clearJson": {"[]"},
	}).AssertValid()
	var entryC models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { entryC = value; return value.Title == "Draft C" }).Etc()
	})

	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/unpublish", url.Values{
		"expectedPublished": {entryC.PublishedID},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {entryC.DraftID}, "mode": {"keep_draft"},
	}).AssertValid()
	if _, err := entries.GetPublishedBySlug(client.Context(), "articles", "story-a", ""); err != models.ErrNotFound {
		t.Fatalf("expected 404 after unpublish, got %v", err)
	}
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.title", func(v string) bool { return v == "Draft C" }).
			Where("entry.publicationState", func(v string) bool { return v == "draft" }).Etc()
	})

	// 6. Publish C, edit to D, Unpublish with replace_with_published -> live removed, draft becomes C!
	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/publish", url.Values{
		"expectedPublished": {""},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {entryC.DraftID},
	}).AssertValid()
	draftD, _ := json.Marshal(map[string]any{ids["title"]: "Draft D"})
	client.ActingAs(&admin).Patch(workspace+"/"+doc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {entryC.DraftID}, "operationId": {"pubEditD0000000000001"},
		"changesJson": {string(draftD)}, "clearJson": {"[]"},
	}).AssertValid()
	var entryD models.Entry
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { entryD = value; return value.Title == "Draft D" }).Etc()
	})
	client.ActingAs(&admin).Post(workspace+"/"+doc.ID+"/unpublish", url.Values{
		"expectedPublished": {entryD.PublishedID},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {entryD.DraftID}, "mode": {"replace_with_published"},
	}).AssertValid()
	client.ActingAs(&admin).Get(workspace + "/" + doc.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.title", func(v string) bool { return v == "Draft C" }).
			Where("entry.publicationState", func(v string) bool { return v == "draft" }).Etc()
	})
}
