package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestComponentsF16BoundsShapesAndCopies(t *testing.T) {
	client := tests.New(t)
	min, max := 2, 2
	pt := createAndActivateType(t, client, "Page", "Pages", "pages", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "single", Label: "Single", Kind: "group", Fields: []models.Field{{Key: "text", Label: "Text", Kind: "text", Required: true}}},
		{Key: "items", Label: "Items", Kind: "repeater", Constraints: &models.Constraints{MinItems: &min, MaxItems: &max}, Fields: []models.Field{{Key: "text", Label: "Text", Kind: "text", Required: true}}},
	})
	fields := map[string]models.Field{}
	for _, field := range pt.Fields {
		fields[field.Key] = field
	}
	workspace := "/dashboard/content/" + pt.ID
	encode := func(v interface{}) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	post := func(operation string, changes interface{}) *webtest.Response {
		return client.From(workspace+"/create").Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {operation}, "changesJson": {encode(changes)}, "clearJson": {"[]"}})
	}
	row := func(id, value string) map[string]interface{} {
		return map[string]interface{}{"id": id, "values": map[string]string{fields["items"].Fields[0].ID: value}}
	}
	base := map[string]interface{}{fields["title"].ID: "Page", fields["single"].ID: map[string]string{fields["single"].Fields[0].ID: "Single"}, fields["items"].ID: []interface{}{}}
	var empty models.Entry
	post("f16-empty", base).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool { empty = v; return v.ID != "" }).Etc()
	})
	client.Post(workspace+"/"+empty.ID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {empty.DraftID}, "expectedPublished": {""},
	}).AssertValid()
	base[fields["items"].ID] = []interface{}{row("one", "One")}
	post("f16-min", base).AssertInvalid("items")
	base[fields["items"].ID] = []interface{}{row("one", "One"), row("two", "Two"), row("three", "Three")}
	post("f16-max", base).AssertInvalid("items")
	base[fields["items"].ID] = []interface{}{row("one", "One"), row("two", "")}
	post("f16-nested", base).AssertInvalid("items.two.text")
	base[fields["single"].ID] = []interface{}{}
	base[fields["items"].ID] = []interface{}{row("one", "One"), row("copy", "One")}
	post("f16-shape", base).AssertInvalid("single")
	base[fields["single"].ID] = map[string]string{fields["single"].Fields[0].ID: "Single"}
	var created models.Entry
	post("f16-create", base).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool { created = v; return v.ID != "" }).Etc()
	})
	changes := map[string]interface{}{fields["items"].ID: []interface{}{row("copy", "Changed"), row("one", "One")}}
	client.Patch(workspace+"/"+created.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {created.DraftID}, "operationId": {"f16-copy-edit"}, "changesJson": {encode(changes)}, "clearJson": {"[]"}}).AssertValid()
	client.Get(workspace + "/" + created.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool {
			var rows []struct {
				ID     string            `json:"id"`
				Values map[string]string `json:"values"`
			}
			if err := json.Unmarshal(v.Values[fields["items"].ID], &rows); err != nil {
				t.Fatal(err)
			}
			return len(rows) == 2 && rows[0].ID == "copy" && rows[0].Values[fields["items"].Fields[0].ID] == "Changed" && rows[1].ID == "one" && rows[1].Values[fields["items"].Fields[0].ID] == "One"
		}).Etc()
	})
}
