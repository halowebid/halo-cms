package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestFlexibleLayoutsF17ZoneTypesOrderAndBounds(t *testing.T) {
	client := tests.New(t)
	min, max := 2, 2
	pt := createAndActivateType(t, client, "Page", "Pages", "pages", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "blocks", Label: "Blocks", Kind: "flexible", Constraints: &models.Constraints{MinItems: &min, MaxItems: &max}, Layouts: []models.FieldLayout{
			{Key: "hero", Label: "Hero", Fields: []models.Field{{Key: "headline", Label: "Headline", Kind: "text", Required: true}}},
			{Key: "note", Label: "Note", Fields: []models.Field{{Key: "body", Label: "Body", Kind: "text", Required: true}}},
		}},
		{Key: "other", Label: "Other", Kind: "flexible", Layouts: []models.FieldLayout{
			{Key: "private", Label: "Private", Fields: []models.Field{{Key: "text", Label: "Text", Kind: "text"}}},
		}},
	})
	fields := map[string]models.Field{}
	for _, field := range pt.Fields {
		fields[field.Key] = field
	}
	block := func(id, layout, fieldID, value string) map[string]interface{} {
		return map[string]interface{}{"id": id, "layout": layout, "values": map[string]string{fieldID: value}}
	}
	hero := block("h", "hero", fields["blocks"].Layouts[0].Fields[0].ID, "Hello")
	note := block("n", "note", fields["blocks"].Layouts[1].Fields[0].ID, "World")
	workspace := "/dashboard/content/" + pt.ID
	encode := func(v interface{}) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	post := func(operation string, blocks []interface{}) *webtest.Response {
		return client.From(workspace+"/create").Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {operation}, "changesJson": {encode(map[string]interface{}{fields["title"].ID: "Page", fields["blocks"].ID: blocks})}, "clearJson": {"[]"}})
	}
	post("f17-min", []interface{}{hero}).AssertInvalid("blocks")
	post("f17-max", []interface{}{hero, note, block("h2", "hero", fields["blocks"].Layouts[0].Fields[0].ID, "More")}).AssertInvalid("blocks")
	post("f17-unknown", []interface{}{hero, block("bad", "unknown", "", "")}).AssertInvalid("blocks.bad")
	post("f17-disallowed", []interface{}{hero, block("bad", "private", fields["other"].Layouts[0].Fields[0].ID, "Hidden")}).AssertInvalid("blocks.bad")
	post("f17-nested", []interface{}{hero, block("n", "note", fields["blocks"].Layouts[1].Fields[0].ID, "")}).AssertInvalid("blocks.n.body")
	var created models.Entry
	post("f17-create", []interface{}{hero, note}).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool { created = v; return v.ID != "" }).Etc()
	})
	client.Patch(workspace+"/"+created.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {created.DraftID}, "operationId": {"f17-reorder"}, "changesJson": {encode(map[string]interface{}{fields["blocks"].ID: []interface{}{note, hero}})}, "clearJson": {"[]"}}).AssertValid()
	client.Get(workspace + "/" + created.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool {
			var blocks []struct {
				ID     string            `json:"id"`
				Layout string            `json:"layout"`
				Values map[string]string `json:"values"`
			}
			if err := json.Unmarshal(v.Values[fields["blocks"].ID], &blocks); err != nil {
				t.Fatal(err)
			}
			return len(blocks) == 2 && blocks[0].ID == "n" && blocks[0].Layout == "note" && blocks[0].Values[fields["blocks"].Layouts[1].Fields[0].ID] == "World" && blocks[1].ID == "h" && blocks[1].Layout == "hero" && blocks[1].Values[fields["blocks"].Layouts[0].Fields[0].ID] == "Hello"
		}).Etc()
	})
}
