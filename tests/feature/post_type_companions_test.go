package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestStarterCompanionDrafts(t *testing.T) {
	client := tests.New(t)
	var starters []struct {
		Key        string          `json:"key"`
		Definition models.PostType `json:"definition"`
		Companions []struct {
			Key    string `json:"key"`
			Label  string `json:"label"`
			Plural string `json:"plural"`
		} `json:"companions"`
	}
	client.Get(postTypesPath + "/create").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("starters", func(value []struct {
			Key        string          `json:"key"`
			Definition models.PostType `json:"definition"`
			Companions []struct {
				Key    string `json:"key"`
				Label  string `json:"label"`
				Plural string `json:"plural"`
			} `json:"companions"`
		}) bool {
			starters = value
			return len(value) == 5
		}).Etc()
	})
	for _, starter := range starters {
		if len(starter.Companions) == 0 {
			t.Fatalf("%s has no companions", starter.Key)
		}
		for _, companion := range starter.Companions {
			found := false
			for _, field := range starter.Definition.Fields {
				if field.Kind == "relation" && field.Constraints != nil && field.Constraints.TargetTypeKey == companion.Key {
					found = true
				}
			}
			if !found || companion.Label == "" || companion.Plural == "" {
				t.Fatalf("%s missing companion relation: %+v", starter.Key, companion)
			}
		}
	}
	blog := starters[0]
	encoded, err := json.Marshal(blog.Definition.Fields)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"starterKey": {blog.Key}, "label": {blog.Definition.Label}, "plural": {blog.Definition.Plural}, "key": {blog.Definition.Key}, "kind": {blog.Definition.Kind}, "fieldsJson": {string(encoded)}}
	client.Post(postTypesPath, form).AssertValid()
	var list []models.PostType
	client.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types", func(value []models.PostType) bool { list = value; return true }).Etc()
	})
	if len(list) != len(blog.Companions)+1 {
		t.Fatalf("saved types: %+v", list)
	}
	var parent models.PostType
	for _, item := range list {
		if item.ActiveID != "" || item.CandidateID == "" {
			t.Fatalf("not a draft: %+v", item)
		}
		if item.Key == blog.Definition.Key {
			parent = item
		}
	}
	client.From(postTypesPath+"/"+parent.ID+"/edit").Post(postTypesPath+"/"+parent.ID+"/activations", url.Values{"candidateId": {parent.CandidateID}, "activeId": {""}}).AssertInvalid("form")
	for _, item := range list {
		if item.ID != parent.ID {
			client.Post(postTypesPath+"/"+item.ID+"/activations", url.Values{"candidateId": {item.CandidateID}, "activeId": {""}}).AssertValid()
		}
	}
	client.Post(postTypesPath+"/"+parent.ID+"/activations", url.Values{"candidateId": {parent.CandidateID}, "activeId": {""}}).AssertValid()
}
