package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestStarterCompanionReuseAndRollback(t *testing.T) {
	for _, incompatible := range []bool{false, true} {
		t.Run(map[bool]string{false: "reuse", true: "incompatible"}[incompatible], func(t *testing.T) {
			client := tests.New(t)
			kind := "collection"
			if incompatible {
				kind = "singleton"
			}
			client.Post(postTypesPath, url.Values{"label": {"Category"}, "plural": {"Categories"}, "key": {"categories"}, "kind": {kind}, "fieldsJson": {`[{"key":"name","label":"Name","kind":"text"}]`}}).AssertValid()
			var starters []starterProps
			client.Get(postTypesPath + "/create").AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("starters", func(value []starterProps) bool { starters = value; return len(value) == 5 }).Etc()
			})
			blog := starters[0].Definition
			fields, err := json.Marshal(blog.Fields)
			if err != nil {
				t.Fatal(err)
			}
			form := url.Values{"starterKey": {"blog_post"}, "label": {blog.Label}, "plural": {blog.Plural}, "key": {blog.Key}, "kind": {blog.Kind}, "fieldsJson": {string(fields)}}
			if incompatible {
				client.From(postTypesPath+"/create").Post(postTypesPath, form).AssertInvalid("form")
				client.AssertDatabaseCount("post_types", 1)
				return
			}
			client.Post(postTypesPath, form).AssertValid()
			client.AssertDatabaseCount("post_types", 3)
		})
	}
}

func TestStarterCreatesOnlyReferencedCompanions(t *testing.T) {
	client := tests.New(t)
	var starters []starterProps
	client.Get(postTypesPath + "/create").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("starters", func(value []starterProps) bool { starters = value; return len(value) == 5 }).Etc()
	})
	blog := starters[0].Definition
	fields := make([]models.Field, 0, len(blog.Fields))
	for _, field := range blog.Fields {
		if field.Constraints != nil && field.Constraints.TargetTypeKey == "categories" {
			continue
		}
		fields = append(fields, field)
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{"starterKey": {"blog_post"}, "label": {blog.Label}, "plural": {blog.Plural}, "key": {blog.Key}, "kind": {blog.Kind}, "fieldsJson": {string(encoded)}}).AssertValid()
	client.AssertDatabaseCount("post_types", 2)
}
