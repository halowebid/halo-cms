package feature_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestRoleInertiaRedirectsU08(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	const path = "/dashboard/roles"
	form := map[string]string{
		"name": "Reviewers", "description": "Check incoming articles.", "key": "reviewers",
		"contentScope": "own", "manageContent": "true", "conditionKey": "creator",
		"localeFieldGrantsJson": `[{"typeKey":"articles","locale":"fr","fields":["title"]}]`,
	}
	auth.WithHeader("X-Inertia", "true").PostJSON(path, form).AssertRedirect("/dashboard/users")
	roles, err := models.ListRoles(client.Context())
	if err != nil || len(roles) != 1 {
		t.Fatalf("created roles: %v %v", roles, err)
	}
	grants, err := json.Marshal(roles[0].LocaleFieldGrants)
	if err != nil {
		t.Fatal(err)
	}
	form["localeFieldGrantsJson"] = string(grants)
	form["conditionKey"] = roles[0].ConditionKey
	form["description"] = "Check all submitted articles."
	auth.WithHeader("X-Inertia", "true").PatchJSON(path+"/"+roles[0].ID, form).AssertRedirect("/dashboard/users")
	roles, err = models.ListRoles(client.Context())
	wantGrants := []models.LocaleFieldGrant{{TypeKey: "articles", Locale: "fr", Fields: []string{"title"}}}
	if err != nil || len(roles) != 1 || roles[0].ConditionKey != "creator" || !reflect.DeepEqual(roles[0].LocaleFieldGrants, wantGrants) {
		t.Fatalf("role restrictions changed: %v %v", roles, err)
	}
	auth.Get("/dashboard/users").AssertOK().AssertSee(form["description"])
	auth.WithHeader("X-Inertia", "true").WithHeader("Accept", "application/json").Delete(path + "/" + roles[0].ID).AssertRedirect("/dashboard/users")
	roles, err = models.ListRoles(client.Context())
	if err != nil || len(roles) != 0 {
		t.Fatalf("remaining roles: %v %v", roles, err)
	}
}
