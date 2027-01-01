package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestEmailDraftAndPublication(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	min, max := 6, 24
	pt := createAndActivateType(t, auth, "Contact", "Contacts", "contacts", "collection", "", "", []models.Field{{Key: "email", Label: "Email", Kind: "email", Required: true, Unique: true, Constraints: &models.Constraints{MinLength: &min, MaxLength: &max}}})
	base := "/dashboard/content/" + pt.ID
	form := func(op, email string) url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {op}, "clearJson": {"[]"}, "changesJson": {fmt.Sprintf(`{"%s":%q}`, pt.Fields[0].ID, email)}}
	}
	for i, address := range []string{"short", "too-long-for-this-field@example.org"} {
		auth.From(base+"/create").Post(base, form(fmt.Sprintf("invalid-length-%d", i), address)).AssertInvalid("form", "email")
	}
	var draft models.Entry
	read := func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool { draft = v; return v.ID != "" }).Etc()
	}
	auth.Post(base, form("incomplete-address", "unfinished")).AssertValid().AssertInertiaMatches(read)
	path := base + "/" + draft.ID
	publish := func() url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {draft.DraftID}, "expectedPublished": {""}}
	}
	auth.From(path+"/edit").Post(path+"/publish", publish()).AssertInvalid("form", "email")
	auth.Get(path+"/edit").AssertProp("entry.values."+pt.Fields[0].ID, "unfinished").AssertPropMissing("entry.publishedId")
	update := form("complete-address", "Sales@example.org")
	update.Set("expectedDraft", draft.DraftID)
	auth.Patch(path, update).AssertValid().AssertInertiaMatches(read)
	auth.Post(path+"/publish", publish()).AssertRedirect(path + "/edit").AssertValid()
	auth.From(base+"/create").Post(base, form("duplicate-address", "sales@EXAMPLE.org")).AssertInvalid("form", "email")
	_, token, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{Name: "Contact writer", Audience: models.TokenAudienceContent, Grants: map[string][]string{"contacts": {"read", "read_draft", "create", "publish"}}, Creator: admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithHeader("Authorization", "Bearer "+token)
	api.PostJSON("/api/v2/contacts?status=draft", map[string]map[string]string{"data": {"email": "api-incomplete"}}).AssertStatus(201).AssertSee("api-incomplete")
	api.PostJSON("/api/v2/contacts", map[string]map[string]string{"data": {"email": "publish-incomplete"}}).AssertStatus(400)
	client.AssertDatabaseCount("documents", 2)
}
