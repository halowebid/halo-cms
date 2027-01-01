package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestEditorDiscardRejectsStaleAutosaveE21(t *testing.T) {
	for _, staleBase := range []string{"modified draft", "published draft"} {
		t.Run(staleBase, func(t *testing.T) {
			client, auth, _ := setupDeliveryEnv(t)
			pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
				{Key: "title", Label: "Title", Kind: "text", Required: true},
				{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
			})
			fields := map[string]string{}
			for _, field := range pt.Fields {
				fields[field.Key] = field.ID
			}
			values := func(title string, includeSlug bool) string {
				t.Helper()
				data := map[string]string{fields["title"]: title}
				if includeSlug {
					data[fields["slug"]] = "e21-article"
				}
				encoded, err := json.Marshal(data)
				if err != nil {
					t.Fatal(err)
				}
				return string(encoded)
			}
			workspace := "/dashboard/content/" + pt.ID
			auth.Post(workspace, url.Values{
				"schemaRevision": {pt.CandidateID}, "operationId": {"e21-create"},
				"changesJson": {values("Published A", true)}, "clearJson": {"[]"},
			}).AssertValid()
			var initial models.Entry
			auth.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entries.0", func(entry models.Entry) bool {
					initial = entry
					return entry.ID != "" && entry.DraftID != ""
				}).Etc()
			})
			path := workspace + "/" + initial.ID
			auth.Post(path+"/publish", url.Values{
				"schemaRevision": {pt.CandidateID}, "expectedDraft": {initial.DraftID}, "expectedPublished": {""},
			}).AssertValid()
			var published models.Entry
			auth.Get(path + "/edit").AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry", func(v models.Entry) bool { published = v; return v.Version != "" && v.DraftID == initial.DraftID }).Etc()
			})
			auth.Patch(path, url.Values{
				"schemaRevision": {pt.CandidateID}, "expectedDraft": {initial.DraftID}, "operationId": {"e21-edit-b"},
				"changesJson": {values("Draft B", false)}, "clearJson": {"[]"},
			}).AssertValid()
			var modified models.Entry
			auth.Get(path + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry", func(entry models.Entry) bool {
					modified = entry
					return entry.Title == "Draft B" && entry.DraftID != initial.DraftID
				}).Etc()
			})
			auth.Get(path + "/preview?revision=" + url.QueryEscape(modified.DraftID)).AssertOK().AssertSee("Draft B")
			client.NewBrowser().Get("/content/articles/" + initial.ID).AssertOK().AssertSee("Published A").AssertDontSee("Draft B")
			auth.Post(path+"/discard", url.Values{
				"schemaRevision": {pt.CandidateID}, "expectedDraft": {modified.DraftID},
			}).AssertValid()
			auth.Get(path + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry.title", func(title string) bool { return title == "Published A" }).Etc()
			})
			expectedDraft := modified.DraftID
			version := modified.Version
			if staleBase == "published draft" {
				expectedDraft = initial.DraftID
				version = published.Version
			}
			auth.Post(path+"/autosave", url.Values{
				"schemaRevision": {pt.CandidateID}, "expectedDraft": {expectedDraft}, "expectedVersion": {version}, "operationId": {"e21-delayed-autosave"},
				"changesJson": {values("Stale pending edit", false)}, "clearJson": {"[]"},
			}).AssertStatus(http.StatusConflict)
			auth.Get(path + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry.title", func(title string) bool { return title == "Published A" }).Etc()
			})
			client.NewBrowser().Get("/content/articles/" + initial.ID).AssertOK().AssertSee("Published A").AssertDontSee("Stale pending edit")
		})
	}
}

func TestEditorRestoreHistoryLeavesLivePublishedE21(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	fields := map[string]string{}
	for _, field := range pt.Fields {
		fields[field.Key] = field.ID
	}
	data, err := json.Marshal(map[string]string{fields["title"]: "History A", fields["slug"]: "e21-history"})
	if err != nil {
		t.Fatal(err)
	}
	workspace := "/dashboard/content/" + pt.ID
	auth.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"e21-history-create"}, "changesJson": {string(data)}, "clearJson": {"[]"},
	}).AssertValid()
	var initial models.Entry
	auth.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(entry models.Entry) bool { initial = entry; return entry.ID != "" && entry.DraftID != "" }).Etc()
	})
	path := workspace + "/" + initial.ID
	changed, err := json.Marshal(map[string]string{fields["title"]: "Published B"})
	if err != nil {
		t.Fatal(err)
	}
	auth.Patch(path, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {initial.DraftID}, "operationId": {"e21-history-edit"},
		"changesJson": {string(changed)}, "clearJson": {"[]"},
	}).AssertValid()
	var current models.Entry
	auth.Get(path + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool { current = entry; return entry.Title == "Published B" }).Etc()
	})
	auth.Post(path+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {current.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	auth.Post(path+"/revisions/"+initial.DraftID+"/restore", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {current.DraftID}, "operationId": {"e21-history-restore"},
	}).AssertValid()
	auth.Get(path + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.title", func(title string) bool { return title == "History A" }).
			Where("entry.publicationState", func(state string) bool { return state == "modified" }).Etc()
	})
	client.NewBrowser().Get("/content/articles/" + initial.ID).AssertOK().AssertSee("Published B").AssertDontSee("History A")
}
