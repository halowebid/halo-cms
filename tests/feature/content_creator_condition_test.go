package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestU12CreatorConditionRestrictsUpdatesAndOwnership(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	path := "/dashboard/content/" + pt.ID
	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Author"}, "email": {"u12-author@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "u12-author@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	role, err := models.CreateRole(client.Context(), models.Role{
		Key: "creator-writer", Name: "Creator Writer", ManageContent: true,
		ContentScope: "all", ConditionKey: "creator", AllowedTypes: []string{"articles"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(client.Context(), user.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	author := client.NewBrowser()
	author.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	values := func(title string) string {
		t.Helper()
		data, err := json.Marshal(map[string]string{pt.Fields[0].ID: title})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	admin.Post(path, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"u12-other-create"}, "changesJson": {values("Other story")}, "clearJson": {"[]"}}).AssertValid()
	author.Post(path, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"u12-own-create"}, "changesJson": {values("Own story")}, "clearJson": {"[]"}}).AssertValid()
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
	otherOwner, err := db.Table("documents").Select("creator").WhereEq("id", other.ID).First[struct {
		Creator string `db:"creator"`
	}](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if otherOwner.Creator == "" || otherOwner.Creator == "staff:"+user.ID {
		t.Fatal("other entry must have a different owner")
	}
	client.AssertDatabaseHas("documents", db.Values{"id": own.ID, "creator": "staff:" + user.ID})

	t.Run("other owner", func(t *testing.T) {
		author.Patch(path+"/"+other.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {other.DraftID}, "operationId": {"u12-other-update"}, "changesJson": {values("Stolen story")}, "clearJson": {"[]"}}).AssertStatus(http.StatusNotFound)
		admin.Get(path+"/"+other.ID+"/edit").AssertOK().AssertProp("entry.values."+pt.Fields[0].ID, "Other story")
		client.AssertDatabaseHas("documents", db.Values{"id": other.ID, "creator": otherOwner.Creator})
	})
	t.Run("forge owner", func(t *testing.T) {
		author.Patch(path+"/"+own.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {own.DraftID}, "operationId": {"u12-forge-owner"}, "changesJson": {values("Forged story")}, "clearJson": {"[]"}, "creator": {otherOwner.Creator}}).AssertInvalid("form")
		client.AssertDatabaseHas("documents", db.Values{"id": own.ID, "creator": "staff:" + user.ID})
		admin.Get(path+"/"+own.ID+"/edit").AssertOK().AssertProp("entry.values."+pt.Fields[0].ID, "Own story")
	})
	t.Run("own update", func(t *testing.T) {
		author.Patch(path+"/"+own.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {own.DraftID}, "operationId": {"u12-own-update"}, "changesJson": {values("Updated story")}, "clearJson": {"[]"}}).AssertValid()
		admin.Get(path+"/"+own.ID+"/edit").AssertOK().AssertProp("entry.values."+pt.Fields[0].ID, "Updated story")
		client.AssertDatabaseHas("documents", db.Values{"id": own.ID, "creator": "staff:" + user.ID})
	})
}
