package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestConditionalVisibilityValidatesAndKeepsHiddenValues(t *testing.T) {
	client := tests.New(t)
	pt := createAndActivateType(t, client, "Property", "Properties", "properties", "collection", "", "", []models.Field{
		{Key: "has_garage", Label: "Has garage", Kind: "boolean"},
		{Key: "spaces", Label: "Spaces", Kind: "integer", Required: true, Conditions: []models.FieldCondition{{FieldKey: "has_garage", Operator: "equals", Value: "true"}}},
	})
	ids := map[string]string{}
	for _, field := range pt.Fields {
		ids[field.Key] = field.ID
	}
	workspace := "/dashboard/content/" + pt.ID
	post := func(operation string, values map[string]json.RawMessage) *url.Values {
		t.Helper()
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		form := url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {operation}, "changesJson": {string(raw)}, "clearJson": {"[]"}}
		return &form
	}

	client.From(workspace+"/create").Post(workspace, *post("f18-hidden-invalid", map[string]json.RawMessage{
		ids["has_garage"]: json.RawMessage(`false`), ids["spaces"]: json.RawMessage(`"invalid"`),
	})).AssertInvalid("spaces")
	client.From(workspace+"/create").Post(workspace, *post("f18-visible-missing", map[string]json.RawMessage{
		ids["has_garage"]: json.RawMessage(`true`),
	})).AssertInvalid("spaces")
	client.Post(workspace, *post("f18-hidden-valid", map[string]json.RawMessage{
		ids["has_garage"]: json.RawMessage(`false`), ids["spaces"]: json.RawMessage(`2`),
	})).AssertValid().AssertInertia("entries/edit")

	var entry models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { entry = value; return value.ID != "" }).Etc()
	})
	client.Get(workspace + "/" + entry.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return string(value.Values[ids["has_garage"]]) == "false" && string(value.Values[ids["spaces"]]) == "2"
		}).Etc()
	})
}
