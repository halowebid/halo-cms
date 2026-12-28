package accounts

import (
	"net/http"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/model"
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
	admin, err := model.Find[models.User](r, *installed.AdminUserID)
	if err != nil {
		return private(web.Abort(http.StatusServiceUnavailable))
	}
	if input.Email != admin.Email {
		return private(web.Redirect("/auth/login").WithStatus(http.StatusSeeOther).
			WithError("email", "The email or password is incorrect."))
	}
	if err := auth.Attempt(r, input.Email, input.Password, false); err != nil {
		return installationFormError(r, "/auth/login", err)
	}
	return private(web.Redirect("/dashboard").WithStatus(http.StatusSeeOther))
}
