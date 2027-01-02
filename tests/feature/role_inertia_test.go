package feature_test

import (
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestRoleInertiaRedirectsU08(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	const path = "/dashboard/roles"
	form := map[string]string{"name": "Reviewers", "description": "Check incoming articles.", "key": "reviewers", "contentScope": "own", "manageContent": "true"}
	auth.WithHeader("X-Inertia", "true").PostJSON(path, form).AssertRedirect("/dashboard/users")
	roles, err := models.ListRoles(client.Context())
	if err != nil || len(roles) != 1 {
		t.Fatalf("created roles: %v %v", roles, err)
	}
	form["description"] = "Check all submitted articles."
	auth.WithHeader("X-Inertia", "true").PatchJSON(path+"/"+roles[0].ID, form).AssertRedirect("/dashboard/users")
	auth.Get("/dashboard/users").AssertOK().AssertSee(form["description"])
	auth.WithHeader("X-Inertia", "true").WithHeader("Accept", "application/json").Delete(path + "/" + roles[0].ID).AssertRedirect("/dashboard/users")
	roles, err = models.ListRoles(client.Context())
	if err != nil || len(roles) != 0 {
		t.Fatalf("remaining roles: %v %v", roles, err)
	}
}
