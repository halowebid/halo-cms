package accounts

import (
	"net/http"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

const usersPath = "/dashboard/users"

type managedPasswordUser struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Email  string  `json:"email"`
	Status *string `json:"status"`
}

type newPasswordMember struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *newPasswordMember) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Min(12), hash.Password),
	)
}

type editPasswordMember struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (f *editPasswordMember) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Status, rule.Required, rule.In(models.MemberActive, models.MemberInactive)),
	)
}

func ShowUsers(r *web.Request) *web.Response {
	if installation(r).AuthMode == models.AuthOff {
		return private(inertia.Render("dashboard", inertia.Props{"section": "users"}))
	}
	return RequireAdmin(r, func(r *web.Request) *web.Response {
		installed := installation(r)
		if installed.AuthMode == models.AuthOIDC {
			return showOIDCMembers(r)
		}
		members, err := db.Table("users").LeftJoin("cms_password_members", "users.id", "=", "cms_password_members.user_id").
			Select("users.id", "users.name", "users.email", "cms_password_members.status").OrderBy("users.email").
			Paginate[managedPasswordUser](r, r.Page(20))
		if err != nil {
			return web.Fail(err)
		}
		rolesList, err := models.ListRoles(r)
		if err != nil {
			return web.Fail(err)
		}
		assignments, err := models.ListRoleAssignments(r)
		if err != nil {
			return web.Fail(err)
		}
		inertia.EncryptHistory(r)
		return private(inertia.Render("dashboard", inertia.Props{
			"section":         "users",
			"members":         members,
			"adminID":         installed.AdminUserID,
			"roles":           rolesList,
			"roleAssignments": assignments,
		}))
	})
}

func StorePasswordMember(r *web.Request) *web.Response {
	if installation(r).AuthMode != models.AuthLaravel {
		return private(web.Abort(http.StatusNotFound))
	}
	input, err := r.Validate[newPasswordMember]()
	if err != nil {
		return installationFormError(r, usersPath, err)
	}
	exists, err := db.Table("users").WhereRaw("LOWER(email) = ?", input.Email).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return private(web.Redirect(usersPath).WithStatus(http.StatusSeeOther).WithError("email", "This email is already in use."))
	}
	password, err := hash.Make(r, input.Password)
	if err != nil {
		return web.Fail(err)
	}
	if err := models.CreatePasswordMember(r, models.User{Name: input.Name, Email: input.Email, Password: password}); err != nil {
		if db.IsUniqueViolation(err) {
			return private(web.Redirect(usersPath).WithStatus(http.StatusSeeOther).WithError("email", "This email is already in use."))
		}
		return web.Fail(err)
	}
	return private(web.Redirect(usersPath).WithStatus(http.StatusSeeOther))
}

func UpdatePasswordMember(r *web.Request) *web.Response {
	installed := installation(r)
	id := r.PathValue("user")
	if installed.AuthMode != models.AuthLaravel || installed.AdminUserID == nil || id == *installed.AdminUserID {
		return private(web.Abort(http.StatusNotFound))
	}
	input, err := r.Validate[editPasswordMember]()
	if err != nil {
		return installationFormError(r, usersPath, err)
	}
	if err := models.UpdatePasswordMember(r, id, input.Name, input.Status); err != nil {
		if db.IsNotFound(err) {
			return private(web.Abort(http.StatusNotFound))
		}
		return web.Fail(err)
	}
	return private(web.Redirect(usersPath).WithStatus(http.StatusSeeOther))
}
