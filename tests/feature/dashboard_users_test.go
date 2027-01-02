package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func TestDashboardManagesLaravelMembers(t *testing.T) {
	const path = "/dashboard/users"
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"},
		"email": {"admin@example.com"}, "password": {password}, "password_confirmation": {password},
		"site_name": {"Studio CMS"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	member := url.Values{"name": {"Member"}, "email": {"MEMBER@example.com"}, "password": {password}}
	client.Post(path, member).AssertRedirect("/auth/login")
	client.ActingAs(&admin).Get(path).AssertOK().AssertProp("adminID", admin.ID)
	client.ActingAs(&admin).Post(path, url.Values{"email": {"not-an-email"}}).AssertRedirect(path).AssertInvalid("email")
	client.ActingAs(&admin).Post(path, member).AssertRedirect(path)
	client.AssertDatabaseMissing("users", db.Values{"email": "member@example.com", "password": password})
	client.ActingAs(&admin).Post(path, member).AssertRedirect(path).AssertInvalid("email")
	user, err := model.Query[models.User]().WhereEq("email", "member@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post(path+"/"+admin.ID, url.Values{"name": {"Changed"}, "status": {"in_trash"}}).AssertStatus(404)
	client.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()
	client.Get("/account").AssertOK().AssertProp("profile.name", "Member")
	client.Get("/dashboard/settings").AssertStatus(403)
	client.Get(path).AssertStatus(403)
	client.Post(path, member).AssertStatus(403)
	client.ActingAs(&admin).Post(path+"/"+user.ID, url.Values{"name": {"New name"}, "status": {"in_trash"}}).AssertRedirect(path)
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "name": "New name"})
	client.Get("/dashboard").AssertRedirect("/auth/login")
	client.ActingAs(&admin).Post(path+"/"+user.ID, url.Values{"name": {"New name"}, "status": {"active"}}).AssertRedirect(path)
	client.Get("/dashboard").AssertRedirect("/auth/login")
	client.Post("/auth/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()
}

func TestDashboardUsersOffModeDoesNotExposeUserRecords(t *testing.T) {
	client := tests.New(t)
	client.Get("/dashboard/users").AssertOK().AssertProp("section", "users")
	client.Post("/dashboard/users", nil).AssertStatus(403)
}

func TestCreateStaffWithInitialRoleU05(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	role, err := models.CreateRole(ctx, models.Role{Key: "desk_writer", Name: "Desk writer", ManageContent: true, ContentScope: "own"})
	if err != nil {
		t.Fatal(err)
	}
	const path = "/dashboard/users"
	const email = "desk@example.com"
	form := url.Values{"name": {"Desk writer"}, "email": {email}, "password": {"sufficiently long password"}, "roleId": {"missing"}}
	auth.From(path).Post(path, form).AssertRedirect(path).AssertInvalid("roleId")
	client.AssertDatabaseMissing("users", db.Values{"email": email})
	form.Set("roleId", role.ID)
	auth.From(path).Post(path, form).AssertRedirect(path)
	user, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("cms_password_members", db.Values{"user_id": user.ID, "status": models.MemberActive})
	client.AssertDatabaseHas("cms_role_assignments", db.Values{"subject": user.ID, "role_id": role.ID})
	form.Set("email", "DESK@example.com")
	auth.From(path).Post(path, form).AssertRedirect(path).AssertInvalid("email")
	client.AssertDatabaseCount("cms_role_assignments", 1)
}
