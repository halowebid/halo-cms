package feature_test

import (
	"net/url"
	"slices"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
)

func TestRoleActionGrantsU08(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	const path = "/dashboard/roles"
	admin.Post("/dashboard/users", url.Values{"name": {"Delegate"}, "email": {"delegate@example.com"}, "password": {"sufficiently long password"}}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "delegate@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	actor := client.NewBrowser()
	actor.Post("/auth/login", url.Values{"email": {user.Email}, "password": {"sufficiently long password"}}).AssertRedirect("/dashboard")
	actor.Get(path).AssertStatus(403)
	admin.PostJSON(path, map[string]string{"name": "Role reviewer", "key": "reviewer", "adminPermissionsJson": `["roles.read","roles.create"]`}).AssertStatus(201)
	roles, err := models.ListRoles(ctx)
	if err != nil || len(roles) != 1 || !slices.Equal(roles[0].AdminPermissions, []string{"roles.read", "roles.create"}) {
		t.Fatalf("roles %v: %v", roles, err)
	}
	reviewer := roles[0]
	if _, err = models.AssignRole(ctx, user.ID, reviewer.ID); err != nil {
		t.Fatal(err)
	}
	actor.Get(path).AssertOK().AssertSee("Role reviewer").AssertDontSee("admin@example.com")
	actor.Get("/dashboard/users").AssertStatus(403)
	form := map[string]string{"name": "Helper", "key": "helper"}
	actor.PostJSON(path, form).AssertStatus(201)
	actor.PostJSON(path, map[string]string{"name": "Forged", "key": "forged", "adminPermissionsJson": `["plugins.update"]`}).AssertStatus(403)
	actor.PostJSON(path, map[string]string{"name": "Forged", "key": "forged", "manageContent": "true"}).AssertStatus(403)
	roles, err = models.ListRoles(ctx)
	if err != nil || len(roles) != 2 {
		t.Fatalf("roles %v: %v", roles, err)
	}
	var target string
	for _, role := range roles {
		if role.Key == "helper" {
			target = path + "/" + role.ID
		}
	}
	if target == "" {
		t.Fatal("missing helper")
	}
	actor.PatchJSON(target, form).AssertStatus(403)
	actor.Delete(target).AssertStatus(403)
	reviewer.AdminPermissions = []string{"roles.read", "roles.update"}
	if _, err = models.UpdateRole(ctx, reviewer.ID, reviewer); err != nil {
		t.Fatal(err)
	}
	actor.PostJSON(path, form).AssertStatus(403)
	actor.PatchJSON(path+"/"+reviewer.ID, form).AssertStatus(403)
	form["name"] = "Assistant"
	actor.PatchJSON(target, form).AssertOK()
	actor.Delete(target).AssertStatus(403)
	reviewer.AdminPermissions = []string{"roles.read", "roles.delete"}
	if _, err = models.UpdateRole(ctx, reviewer.ID, reviewer); err != nil {
		t.Fatal(err)
	}
	actor.PatchJSON(target, form).AssertStatus(403)
	actor.Delete(path + "/" + reviewer.ID + "?force=true").AssertStatus(403)
	actor.Delete(target).AssertRedirect(path)
}
