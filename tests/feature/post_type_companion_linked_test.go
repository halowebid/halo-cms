package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestLinkedStarterActivation(t *testing.T) {
	for index := range 5 {
		t.Run(string(rune('1'+index)), func(t *testing.T) {
			client := tests.New(t)
			var starters []starterProps
			client.Get(postTypesPath + "/create").AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("starters", func(value []starterProps) bool { starters = value; return len(value) == 5 }).Etc()
			})
			starter := starters[index]
			fields, err := json.Marshal(starter.Definition.Fields)
			if err != nil {
				t.Fatal(err)
			}
			client.Post(postTypesPath, url.Values{"starterKey": {starter.Key}, "label": {starter.Definition.Label}, "plural": {starter.Definition.Plural}, "key": {starter.Definition.Key}, "kind": {starter.Definition.Kind}, "fieldsJson": {string(fields)}}).AssertValid()
			var list []models.PostType
			client.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("types", func(value []models.PostType) bool { list = value; return true }).Etc()
			})
			var parent models.PostType
			linked := map[string]string{}
			for _, item := range list {
				if item.Key == starter.Definition.Key {
					parent = item
				} else {
					linked[item.Key] = item.CandidateID
				}
			}
			client.Get(postTypesPath + "/" + parent.ID + "/edit").AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("availableTypes", func(options []struct {
					Key             string `json:"key"`
					DraftRevisionID string `json:"draftRevisionId"`
				}) bool {
					for _, option := range options {
						if id, ok := linked[option.Key]; ok && option.DraftRevisionID != id {
							return false
						}
					}
					return true
				}).Etc()
			})
			encoded, err := json.Marshal(linked)
			if err != nil {
				t.Fatal(err)
			}
			client.Post(postTypesPath+"/"+parent.ID+"/activations", url.Values{"candidateId": {parent.CandidateID}, "linkedRevisionsJson": {string(encoded)}}).AssertValid()
			client.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("types", func(value []models.PostType) bool {
					for _, item := range value {
						if item.ActiveID != item.CandidateID || item.ActiveID == "" {
							return false
						}
					}
					return true
				}).Etc()
			})
		})
	}
}

func TestLinkedActivationRejectsInvalidSelection(t *testing.T) {
	client := tests.New(t)
	var starters []starterProps
	client.Get(postTypesPath + "/create").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("starters", func(value []starterProps) bool { starters = value; return len(value) == 5 }).Etc()
	})
	starter := starters[0]
	fields, err := json.Marshal(starter.Definition.Fields)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{"starterKey": {starter.Key}, "label": {starter.Definition.Label}, "plural": {starter.Definition.Plural}, "key": {starter.Definition.Key}, "kind": {starter.Definition.Kind}, "fieldsJson": {string(fields)}}).AssertValid()
	client.Post(postTypesPath, url.Values{"label": {"Other"}, "plural": {"Others"}, "key": {"other"}, "kind": {"collection"}, "fieldsJson": {`[{"key":"name","label":"Name","kind":"text"}]`}}).AssertValid()
	var list []models.PostType
	client.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types", func(value []models.PostType) bool { list = value; return true }).Etc()
	})
	var parent models.PostType
	linked := map[string]string{}
	var other string
	for _, item := range list {
		if item.Key == starter.Definition.Key {
			parent = item
		} else if item.Key == "other" {
			other = item.CandidateID
		} else {
			linked[item.Key] = item.CandidateID
		}
	}
	unrelated := make(map[string]string)
	stale := make(map[string]string)
	for key, revision := range linked {
		unrelated[key] = revision
		stale[key] = revision
	}
	unrelated["other"] = other
	stale["categories"] = "stale"
	unrelatedJSON, err := json.Marshal(unrelated)
	if err != nil {
		t.Fatal(err)
	}
	staleJSON, err := json.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	path := postTypesPath + "/" + parent.ID + "/activations"
	for _, payload := range []string{`[]`, `null`, string(unrelatedJSON), string(staleJSON), `{"categories":null}`, `{broken`} {
		client.From(postTypesPath+"/"+parent.ID+"/edit").Post(path, url.Values{"candidateId": {parent.CandidateID}, "linkedRevisionsJson": {payload}}).AssertInvalid("form")
		client.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("types", func(value []models.PostType) bool {
				for _, item := range value {
					if item.ActiveID != "" {
						return false
					}
				}
				return true
			}).Etc()
		})
	}
}
