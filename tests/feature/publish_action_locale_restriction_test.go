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

func TestPublishUsesLocalesGrantedByPublishingRoles(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	fields, err := json.Marshal([]models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true}})
	if err != nil {
		t.Fatal(err)
	}
	admin.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"},
		"localesJson": {`["en","fr"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fields)},
	}).AssertValid()
	var postType models.PostType
	admin.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { postType = value; return value.ID != "" }).Etc()
	})
	admin.Post(postTypesPath+"/"+postType.ID+"/activations", url.Values{
		"candidateId": {postType.CandidateID}, "activeId": {""},
	}).AssertValid()
	path := "/dashboard/content/" + postType.ID
	english, err := json.Marshal(map[string]string{postType.Fields[0].ID: "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	admin.Post(path, url.Values{
		"schemaRevision": {postType.CandidateID}, "operationId": {"create-english"},
		"locale": {"en"}, "changesJson": {string(english)}, "clearJson": {"[]"},
	}).AssertValid()
	var entry models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { entry = value; return value.ID != "" && value.DraftID != "" }).Etc()
	})
	base := path + "/" + entry.ID
	french, err := json.Marshal(map[string]string{postType.Fields[0].ID: "Bonjour"})
	if err != nil {
		t.Fatal(err)
	}
	admin.Patch(base, url.Values{
		"schemaRevision": {postType.CandidateID}, "expectedDraft": {""}, "operationId": {"create-french"},
		"locale": {"fr"}, "changesJson": {string(french)}, "clearJson": {"[]"},
	}).AssertValid()
	var translation models.Entry
	admin.Get(base + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { translation = value; return value.DraftID != "" }).Etc()
	})

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{
		"name": {"Locale staff"}, "email": {"locale-staff@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "locale-staff@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []struct{ name, key, actions, locale string }{
		{"English publisher", "english_publisher", `["read","publish"]`, "en"},
		{"French reader", "french_reader", `["read"]`, "fr"},
	} {
		admin.Post("/dashboard/roles", url.Values{
			"name": {role.name}, "key": {role.key}, "contentScope": {"all"},
			"contentActionsJson": {`{"articles":` + role.actions + `}`},
			"localeRestricted":   {"true"}, "allowedLocalesJson": {`["` + role.locale + `"]`},
		}).AssertRedirect("/dashboard/users")
	}
	roles, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assigned := 0
	for _, role := range roles {
		if role.Key == "english_publisher" || role.Key == "french_reader" {
			if _, err := models.AssignRole(ctx, user.ID, role.ID); err != nil {
				t.Fatal(err)
			}
			assigned++
		}
	}
	if assigned != 2 {
		t.Fatal("expected both locale roles")
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	staff.Get(base + "/edit?locale=fr").AssertOK()
	staff.Post(base+"/publish", url.Values{
		"schemaRevision": {postType.CandidateID}, "expectedDraft": {translation.DraftID},
		"expectedPublished": {""}, "locale": {"fr"},
	}).AssertStatus(http.StatusForbidden)
	admin.Get(base + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return value.DraftID == translation.DraftID && value.PublishedID == translation.PublishedID && value.Status == translation.Status
		}).Etc()
	})
	staff.Post(base+"/publish", url.Values{
		"schemaRevision": {postType.CandidateID}, "expectedDraft": {entry.DraftID},
		"expectedPublished": {""}, "locale": {"en"},
	}).AssertValid()
	admin.Get(base + "/edit?locale=en").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return value.PublishedID != "" && value.PublicationState == "published"
		}).Etc()
	})
}
