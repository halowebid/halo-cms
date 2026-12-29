package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestEveryStarterCreatesCompanions(t *testing.T) {
	client := tests.New(t)
	var starters []starterProps
	client.Get(postTypesPath + "/create").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("starters", func(value []starterProps) bool { starters = value; return len(value) == 5 }).Etc()
	})
	for _, starter := range starters {
		encoded, err := json.Marshal(starter.Definition.Fields)
		if err != nil {
			t.Fatal(err)
		}
		client.Post(postTypesPath, url.Values{"starterKey": {starter.Key}, "label": {starter.Definition.Label}, "plural": {starter.Definition.Plural}, "key": {starter.Definition.Key}, "kind": {starter.Definition.Kind}, "fieldsJson": {string(encoded)}}).AssertValid()
		var list []models.PostType
		client.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("types", func(value []models.PostType) bool { list = value; return true }).Etc()
		})
		for _, field := range starter.Definition.Fields {
			if field.Kind != "relation" || field.Constraints == nil || field.Constraints.TargetTypeKey == starter.Definition.Key {
				continue
			}
			found := false
			for _, item := range list {
				if item.Key == field.Constraints.TargetTypeKey && item.ActiveID == "" && item.CandidateID != "" {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s: missing draft for %s", starter.Key, field.Constraints.TargetTypeKey)
			}
		}
	}
}
