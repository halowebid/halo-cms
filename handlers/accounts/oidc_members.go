package accounts

import (
	"net/http"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

const (
	oidcMemberKey     = "cms_oidc_member_key"
	oidcRequestKey    = "cms_oidc_access_request"
	accessRequestPath = "/auth/access-request"
)

type oidcMemberAccessForm struct {
	Status string `json:"status"`
}

func (f *oidcMemberAccessForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, rule.Required, rule.In(models.MemberActive, models.MemberInactive)))
}

func ShowAccessRequest(r *web.Request) *web.Response {
	id, ok := r.Session().Value[string](oidcRequestKey)
	if installation(r).AuthMode != models.AuthOIDC || !ok || id == "" {
		return private(web.Abort(http.StatusNotFound))
	}
	request, err := models.OIDCRequest(r, id)
	if db.IsNotFound(err) {
		return private(web.Abort(http.StatusNotFound))
	}
	if err != nil {
		return failure(http.StatusServiceUnavailable)
	}
	inertia.WithoutSSR(r)
	inertia.EncryptHistory(r)
	return private(inertia.Render("access-request", inertia.Props{"reference": request.ID, "revoked": request.Status == models.MemberInactive}))
}

func UpdateOIDCMemberAccess(r *web.Request) *web.Response {
	if installation(r).AuthMode != models.AuthOIDC {
		return private(web.Abort(http.StatusNotFound))
	}
	input, err := r.Validate[oidcMemberAccessForm]()
	if err != nil {
		return installationFormError(r, usersPath, err)
	}
	if err := models.SetOIDCMemberAccess(r, r.PathValue("request"), input.Status); err != nil {
		if db.IsNotFound(err) {
			return private(web.Abort(http.StatusNotFound))
		}
		return web.Fail(err)
	}
	return private(web.Redirect(usersPath).WithStatus(http.StatusSeeOther))
}

func showOIDCMembers(r *web.Request) *web.Response {
	members, err := db.Table("cms_oidc_members").Select("id", "status").OrderBy("id").Paginate[struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}](r, r.Page(20))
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
	roleTypes, err := ListRoleTypes(r)
	if err != nil {
		return web.Fail(err)
	}
	inertia.EncryptHistory(r)
	return private(inertia.Render("dashboard", inertia.Props{
		"section":         "users",
		"oidcMembers":     members,
		"roles":           rolesList,
		"roleTypes":       roleTypes,
		"roleAssignments": assignments,
	}))
}

func oidcMemberSignIn(r *web.Request, login pendingLogin, subject string) (string, *web.Response) {
	if login.Return != "" {
		member, err := models.FindOIDCMember(r, subject)
		if err == nil && member.Status == models.MemberActive {
			return member.AccessKey, nil
		}
		r.Session().Put(guestReturnKey, login.Return)
		return "", private(web.Redirect(login.Return).WithStatus(http.StatusSeeOther))
	}
	member, err := models.RequestOIDCAccess(r, subject)
	if err != nil {
		return "", failure(http.StatusServiceUnavailable)
	}
	if member.Status == models.MemberActive {
		return member.AccessKey, nil
	}
	r.Session().Regenerate()
	r.Session().Forget(subjectKey, profileKey, oidcMemberKey)
	r.Session().Put(oidcRequestKey, member.ID)
	return "", private(web.Redirect(accessRequestPath).WithStatus(http.StatusSeeOther))
}

func oidcIdentityAllowed(r *web.Request, installed models.Installation, subject string) bool {
	if isInstallationAdmin(installed, subject) {
		return true
	}
	key, ok := r.Session().Value[string](oidcMemberKey)
	if !ok || key == "" {
		return false
	}
	member, err := models.FindOIDCMember(r, subject)
	return err == nil && member.Status == models.MemberActive && member.AccessKey == key
}
