package feature_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestRoleMatrixTypesAreVisibleToAdminsAndDelegatedEditsAreDenied(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	fields := []models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true}}
	createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", fields)
	createAndActivateType(t, admin, "Homepage", "Homepages", "homepage", "singleton", "", "", fields)

	type roleType struct {
		Key       string `json:"key"`
		Label     string `json:"label"`
		Singleton bool   `json:"singleton"`
	}
	admin.Get("/dashboard/roles").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("roleTypes", func(types []roleType) bool {
			return len(types) == 2 &&
				slices.Contains(types, roleType{Key: "articles", Label: "Article"}) &&
				slices.Contains(types, roleType{Key: "homepage", Label: "Homepage", Singleton: true})
		}).Etc()
	})

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{
		"name": {"Role delegate"}, "email": {"role-delegate@example.com"}, "password": {password},
	}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "role-delegate@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin.PostJSON("/dashboard/roles", map[string]string{
		"name": "Role delegate", "key": "role_delegate", "contentScope": "all",
		"adminPermissionsJson": `["roles.read","roles.update"]`,
		"contentActionsJson":   `{"articles":["read"]}`,
	}).AssertStatus(http.StatusCreated)
	admin.PostJSON("/dashboard/roles", map[string]string{
		"name": "Unassigned role", "key": "unassigned_role", "contentScope": "all",
	}).AssertStatus(http.StatusCreated)
	roles, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var delegate, target models.Role
	for _, role := range roles {
		switch role.Key {
		case "role_delegate":
			delegate = role
		case "unassigned_role":
			target = role
		}
	}
	if delegate.ID == "" || target.ID == "" {
		t.Fatal("delegate or target role not found")
	}
	if _, err := models.AssignRole(ctx, user.ID, delegate.ID); err != nil {
		t.Fatal(err)
	}
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	staff.Get("/dashboard/roles").AssertOK().AssertPropMissing("roleTypes")
	staff.PatchJSON("/dashboard/roles/"+target.ID, map[string]string{
		"name": "Unassigned role", "key": "unassigned_role", "contentScope": "all",
		"contentActionsJson": `{"articles":["read"]}`,
	}).AssertStatus(http.StatusForbidden)
	roles, err = models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.ID == target.ID {
			if role.ContentActions != nil {
				t.Fatalf("denied update changed role content actions: %v", role.ContentActions)
			}
			return
		}
	}
	t.Fatal("target role not found after denied update")
}
