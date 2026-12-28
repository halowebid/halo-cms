package accounts

import (
	"net/http"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type passwordForm struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *passwordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, hash.Password),
	)
}

func PasswordLogin(r *web.Request) *web.Response {
	installed := installation(r)
	if installed.AuthMode != models.AuthLaravel || installed.AdminUserID == nil {
		return private(web.Abort(http.StatusNotFound))
	}
	input, err := r.Validate[passwordForm]()
	if err != nil {
		return installationFormError(r, "/auth/login", err)
	}
	user, err := auth.Validate[models.User](r, input.Email, input.Password)
	if err != nil {
		return installationFormError(r, "/auth/login", err)
	}
	if user == nil {
		return wrongPassword()
	}
	accessKey := ""
	if user.ID != *installed.AdminUserID {
		member, err := models.FindPasswordMember(r, user.ID)
		if db.IsNotFound(err) || err == nil && member.Status != models.MemberActive {
			return wrongPassword()
		}
		if err != nil {
			return private(web.Abort(http.StatusServiceUnavailable))
		}
		accessKey = member.AccessKey
	}
	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(passwordMemberKey, accessKey)
	return private(web.Redirect("/dashboard").WithStatus(http.StatusSeeOther))
}

const passwordMemberKey = "cms_password_member_key"

func wrongPassword() *web.Response {
	return private(web.Redirect("/auth/login").WithStatus(http.StatusSeeOther).
		WithError("email", "The email or password is incorrect."))
}
