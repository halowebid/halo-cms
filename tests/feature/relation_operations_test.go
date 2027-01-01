package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestRelationOperationsOnDraftAPI(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	title := models.Field{Key: "title", Label: "Title", Kind: "text"}
	authors := createAndActivateType(t, auth, "Writer", "Writers", "writers", "collection", "", "", []models.Field{title})
	articles := createAndActivateType(t, auth, "Story", "Stories", "stories", "collection", "", "", []models.Field{title, {Key: "writers", Label: "Writers", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "writers", Cardinality: "many", InverseKey: "stories", InverseCardinality: "many"}}})
	create := func(pt models.PostType, name string) string {
		var id string
		auth.Post("/dashboard/content/"+pt.ID, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"relation-ops-" + name}, "clearJson": {"[]"}, "changesJson": {fmt.Sprintf(`{"%s":%q}`, pt.Fields[0].ID, name)}}).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entry.id", func(v string) bool { id = v; return id != "" }).Etc()
		})
		return id
	}
	a, b, c := create(authors, "Ada"), create(authors, "Grace"), create(authors, "Marie")
	story := create(articles, "Story")
	_, token, err := integrations.CreateTokenWithOptions(client.Context(), integrations.TokenOptions{Name: "Story writer", Audience: models.TokenAudienceContent, Grants: map[string][]string{"stories": {"read", "read_draft", "update"}, "writers": {"read", "read_draft"}}, Creator: admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithHeader("Authorization", "Bearer "+token)
	path := "/api/v2/stories/" + story + "?status=draft"
	update := func(op string, status int) {
		t.Helper()
		api.PutJSON(path, map[string]map[string]json.RawMessage{"data": {"writers": json.RawMessage(op)}}).AssertStatus(status)
	}
	check := func(ids ...string) {
		t.Helper()
		res := auth.Get("/dashboard/content/" + articles.ID + "/" + story + "/edit").AssertOK()
		key := "entry.values." + articles.Fields[1].ID
		for i, id := range ids {
			res.AssertProp(fmt.Sprintf("%s.%d", key, i), id)
		}
		res.AssertPropMissing(fmt.Sprintf("%s.%d", key, len(ids)))
	}
	update(fmt.Sprintf(`{"set":[%q]}`, a), 200)
	check(a)
	update(fmt.Sprintf(`{"connect":[%q]}`, b), 200)
	check(a, b)
	update(fmt.Sprintf(`{"connect":[{"documentId":%q,"position":{"before":%q}}]}`, c, b), 200)
	check(a, c, b)
	update(fmt.Sprintf(`{"disconnect":[%q]}`, c), 200)
	check(a, b)
	update(fmt.Sprintf(`{"set":[%q,%q]}`, b, c), 200)
	check(b, c)
	auth.Get("/dashboard/content/" + authors.ID + "/" + a + "/edit").AssertPropMissing("inverseRelations.0.selectedIds.0")
	auth.Get("/dashboard/content/"+authors.ID+"/"+b+"/edit").AssertProp("inverseRelations.0.selectedIds.0", story)
	for _, bad := range []string{
		fmt.Sprintf(`{"connect":[{"documentId":%q,"position":null}]}`, a),
		`{"set":null}`, `{"unknown":[]}`, `{"connect":["missing"]}`, fmt.Sprintf(`{"set":[],"connect":[%q]}`, a), fmt.Sprintf(`{"disconnect":[%q],"connect":[%q]}`, b, b), fmt.Sprintf(`{"connect":[{"documentId":%q,"position":{"before":"missing"}}]}`, a)} {
		update(bad, 400)
		check(b, c)
	}
	update(fmt.Sprintf(`{"disconnect":[%q],"connect":[{"documentId":%q,"position":{"start":true}}]}`, b, a), 200)
	check(a, c)
	update(`{"set":[]}`, 200)
	check()
}
