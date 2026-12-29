package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestStarterCompanionAtomicity(t *testing.T) {
	client := tests.New(t)
	var starters []starterProps
	client.Get(postTypesPath + "/create").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("starters", func(value []starterProps) bool { starters = value; return len(value) == 5 }).Etc()
	})
	blog := starters[0].Definition
	fields, err := json.Marshal(blog.Fields)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"starterKey": {"blog_post"}, "label": {blog.Label}, "plural": {blog.Plural}, "key": {"invalid key"}, "kind": {blog.Kind}, "fieldsJson": {string(fields)}}
	client.From(postTypesPath+"/create").Post(postTypesPath, form).AssertInvalid("form")
	client.AssertDatabaseCount("post_types", 0)
	form.Set("key", blog.Key)
	form.Set("starterKey", "unknown")
	client.From(postTypesPath+"/create").Post(postTypesPath, form).AssertInvalid("form")
	client.AssertDatabaseCount("post_types", 0)
}
