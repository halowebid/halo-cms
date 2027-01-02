package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestU14U15OwnerScopeAndForbiddenFields(t *testing.T) {
	for _, action := range []string{"publish", "trash"} {
		t.Run(action, func(t *testing.T) {
			client, admin, _ := setupDeliveryEnv(t)
			pt := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
				{Key: "title", Label: "Title", Kind: "text", Required: true},
				{Key: "notes", Label: "Notes", Kind: "text"},
			})
			ids := map[string]string{}
			for _, field := range pt.Fields {
				ids[field.Key] = field.ID
			}
			path := "/dashboard/content/" + pt.ID
			const password = "sufficiently long password"
			admin.Post("/dashboard/users", url.Values{"name": {"Author"}, "email": {"author@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
			user, err := model.Query[models.User]().WhereEq("email", "author@example.com").First(client.Context())
			if err != nil {
				t.Fatal(err)
			}
			role, err := models.CreateRole(client.Context(), models.Role{
				Key: "own-writer", Name: "Own Writer", ManageContent: true, PublishContent: true,
				ContentScope: "own", AllowedTypes: []string{"articles"}, DeniedFields: []string{"articles.notes"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := models.AssignRole(client.Context(), user.ID, role.ID); err != nil {
				t.Fatal(err)
			}
			author := client.NewBrowser()
			author.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")

			otherValues, err := json.Marshal(map[string]string{ids["title"]: "Other story", ids["notes"]: "Other secret"})
			if err != nil {
				t.Fatal(err)
			}
			admin.Post(path, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"other-create"}, "changesJson": {string(otherValues)}, "clearJson": {"[]"}}).AssertValid()
			ownValues, err := json.Marshal(map[string]string{ids["title"]: "Own story"})
			if err != nil {
				t.Fatal(err)
			}
			author.Post(path, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"own-create"}, "changesJson": {string(ownValues)}, "clearJson": {"[]"}}).AssertValid()

			var own, other models.Entry
			admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entries", func(items []models.Entry) bool {
					for _, item := range items {
						switch item.Title {
						case "Own story":
							own = item
						case "Other story":
							other = item
						}
					}
					return own.ID != "" && other.ID != ""
				}).Etc()
			})
			if own.ID == "" || other.ID == "" {
				t.Fatal("missing seeded entries")
			}
			for i := 0; i < 21; i++ {
				admin.Post(path, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {fmt.Sprintf("other-%d", i)}, "changesJson": {string(otherValues)}, "clearJson": {"[]"}}).AssertValid()
			}
			author.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Count("entries", 1).Where("entries.0.id", func(id string) bool { return id == own.ID }).Where("hasMore", func(more bool) bool { return !more }).Etc()
			})
			author.Get(path + "?page=2").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Count("entries", 0).Where("hasMore", func(more bool) bool { return !more }).Etc()
			})
			author.Get(path + "?search=Other").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Count("entries", 0).Etc()
			})
			author.Get("/dashboard").AssertOK().AssertProp("overview.drafts", 1)
			author.Get(path + "/" + other.ID + "/edit").AssertStatus(http.StatusNotFound)
			author.Patch(path+"/"+other.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {other.DraftID}, "operationId": {"other-denied"}, "changesJson": {string(ownValues)}, "clearJson": {"[]"}}).AssertStatus(http.StatusNotFound)

			note, err := json.Marshal(map[string]string{ids["notes"]: "Keep secret"})
			if err != nil {
				t.Fatal(err)
			}
			admin.Patch(path+"/"+own.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {own.DraftID}, "operationId": {"admin-note"}, "changesJson": {string(note)}, "clearJson": {"[]"}}).AssertValid()
			author.Get(path + "/" + own.ID + "/edit").AssertOK().AssertPropMissing("entry.values." + ids["notes"]).AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry", func(entry models.Entry) bool { own = entry; return entry.DraftID != "" }).Etc()
			})
			mixed, err := json.Marshal(map[string]string{ids["title"]: "Forbidden mixed update", ids["notes"]: "Overwrite secret"})
			if err != nil {
				t.Fatal(err)
			}
			author.Patch(path+"/"+own.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {own.DraftID}, "operationId": {"mixed-denied"}, "changesJson": {string(mixed)}, "clearJson": {"[]"}}).AssertStatus(http.StatusForbidden)
			clear, err := json.Marshal([]string{ids["notes"]})
			if err != nil {
				t.Fatal(err)
			}
			author.Patch(path+"/"+own.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {own.DraftID}, "operationId": {"clear-denied"}, "changesJson": {"{}"}, "clearJson": {string(clear)}}).AssertStatus(http.StatusForbidden)
			admin.Get(path+"/"+own.ID+"/edit").AssertOK().AssertProp("entry.values."+ids["title"], "Own story").AssertProp("entry.values."+ids["notes"], "Keep secret")
			allowed, err := json.Marshal(map[string]string{ids["title"]: "Allowed update"})
			if err != nil {
				t.Fatal(err)
			}
			author.Patch(path+"/"+own.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {own.DraftID}, "operationId": {"allowed-update"}, "changesJson": {string(allowed)}, "clearJson": {"[]"}}).AssertValid()
			admin.Get(path+"/"+own.ID+"/edit").AssertOK().AssertProp("entry.values."+ids["title"], "Allowed update").AssertProp("entry.values."+ids["notes"], "Keep secret")

			response := author.Post(path+"/bulk", url.Values{"action": {action}, "documentIdsCsv": {own.ID + "," + other.ID}}).AssertOK()
			var result entries.BulkResult
			if err := json.Unmarshal([]byte(response.Body), &result); err != nil {
				t.Fatal(err)
			}
			if result.Total != 2 || result.Succeeded != 1 || result.Failed != 1 || len(result.Outcomes) != 2 || result.Outcomes[0].DocumentID != own.ID || result.Outcomes[0].Status != "ok" || result.Outcomes[1].DocumentID != other.ID || result.Outcomes[1].Status != "not_found" {
				t.Errorf("unexpected bulk result: %+v", result)
			}
			admin.Get(path+"/"+other.ID+"/edit").AssertOK().AssertProp("entry.values."+ids["title"], "Other story").AssertProp("entry.values."+ids["notes"], "Other secret").AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry", func(entry models.Entry) bool {
					return entry.Status == other.Status && entry.PublishedID == other.PublishedID
				}).Etc()
			})
			admin.Get(path + "/" + own.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry", func(entry models.Entry) bool {
					if action == "publish" {
						return entry.PublishedID != ""
					}
					return entry.Status == "in_trash"
				}).Etc()
			})
		})
	}
}
