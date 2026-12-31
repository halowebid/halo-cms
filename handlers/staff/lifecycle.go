package staff

import (
	"errors"
	"net/http"

	staffactions "github.com/halowebid/halo-cms/actions/staff"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type inviteInput struct {
	Email  string `json:"email"`
	Name   string `json:"name"`
	RoleID string `json:"roleId"`
}

func (f *inviteInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.RoleID, rule.Max(21)),
	)
}

type acceptInviteInput struct {
	Token                string `json:"token"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *acceptInviteInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required, rule.Max(256)),
		rule.Field(&f.Password, rule.Required, rule.Min(12), rule.Max(128)),
		rule.Field(&f.PasswordConfirmation, rule.Required, rule.Same(&f.Password)),
	)
}

type resetRequestInput struct {
	Email string `json:"email"`
}

func (f *resetRequestInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
	)
}

type resetCompleteInput struct {
	Token                string `json:"token"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *resetCompleteInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required, rule.Max(256)),
		rule.Field(&f.Password, rule.Required, rule.Min(12), rule.Max(128)),
		rule.Field(&f.PasswordConfirmation, rule.Required, rule.Same(&f.Password)),
	)
}

func isInertiaRequest(r *web.Request) bool {
	return r.Header.Get("X-Inertia") != ""
}

func Workspace(r *web.Request) *web.Response {
	items, err := staffactions.ListInvitations(r)
	if err != nil {
		return web.Fail(err)
	}
	roles, err := models.ListRoles(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("staff/invitations", inertia.Props{
		"invitations": items,
		"roles":       roles,
	})
}

func IndexInvitations(r *web.Request) *web.Response {
	items, err := staffactions.ListInvitations(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"invitations": items}).WithHeader("Cache-Control", "no-store")
}

func StoreInvitation(r *web.Request) *web.Response {
	input, err := r.Validate[inviteInput]()
	if err != nil {
		return web.Fail(err)
	}
	inv, err := staffactions.CreateInvitation(r, accounts.Actor(r), input.Email, input.Name, input.RoleID)
	if err != nil {
		return respondError(r, err)
	}
	if isInertiaRequest(r) {
		return web.Redirect("/dashboard/settings/invitations").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(map[string]any{"invitation": inv}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func AcceptInvitation(r *web.Request) *web.Response {
	input, err := r.Validate[acceptInviteInput]()
	if err != nil {
		return web.Fail(err)
	}
	user, err := staffactions.AcceptInvitation(r, input.Token, input.Password)
	if err != nil {
		return respondError(r, err)
	}
	return web.JSON(map[string]any{
		"user": map[string]string{
			"id":    user.ID,
			"name":  user.Name,
			"email": user.Email,
		},
	}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func RequestPasswordReset(r *web.Request) *web.Response {
	input, err := r.Validate[resetRequestInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := staffactions.RequestPasswordReset(r, input.Email); err != nil {
		return respondError(r, err)
	}
	// Constant generic response prevents account enumeration (P01).
	return web.JSON(map[string]any{
		"message": "If an active account matches that email, password recovery instructions have been sent.",
	}).WithHeader("Cache-Control", "no-store")
}

func CompletePasswordReset(r *web.Request) *web.Response {
	input, err := r.Validate[resetCompleteInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := staffactions.CompletePasswordReset(r, input.Token, input.Password); err != nil {
		return respondError(r, err)
	}
	return web.JSON(map[string]any{
		"message": "Your password has been updated.",
	}).WithHeader("Cache-Control", "no-store")
}

func respondError(r *web.Request, err error) *web.Response {
	var valErr *models.ValidationError
	if errors.As(err, &valErr) {
		if isInertiaRequest(r) {
			for k, msgs := range valErr.Fields {
				if len(msgs) > 0 {
					return web.Invalid(k, msgs[0])
				}
			}
			return web.Invalid("form", valErr.Message)
		}
		return web.JSON(map[string]any{
			"message": valErr.Message,
			"errors":  valErr.Fields,
		}).WithStatus(http.StatusUnprocessableEntity).WithHeader("Cache-Control", "no-store")
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	return web.Fail(err)
}
