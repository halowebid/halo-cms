package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
)

func TestDashboardApprovesAndRevokesVerifiedOIDCMembers(t *testing.T) {
	const path = "/dashboard/users"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"APP_URL": "https://halo-cms.example", "AUTH_MODE": "oidc",
		"OIDC_CLIENTS_CLIENT_ID": "cms-test-client", "OIDC_CLIENTS_CLIENT_SECRET": "test-client-secret",
	}))
	adminSubject := "oidc-admin"
	if err := (models.Installation{AuthMode: models.AuthOIDC, OIDCSubject: &adminSubject}).Save(client.Context()); err != nil {
		t.Fatal(err)
	}
	const subject = "oidc-member"
	request, err := models.RequestOIDCAccess(client.Context(), subject)
	if err != nil {
		t.Fatal(err)
	}
	memberForm := url.Values{"status": {models.MemberActive}}
	endpoint := path + "/requests/" + request.ID
	client.Get("/auth/access-request").AssertStatus(404)
	client.Post(endpoint, memberForm).AssertRedirect("/auth/login")
	client.WithSession(map[string]any{"cms_oidc_access_request": request.ID}).Get("/auth/access-request").AssertOK().AssertProp("reference", request.ID)
	client.WithSession(map[string]any{"yopem_subject": subject, "cms_oidc_member_key": request.AccessKey}).Get("/dashboard").AssertRedirect("/auth/login")

	admin := client.WithSession(map[string]any{"yopem_subject": adminSubject})
	admin.Get(postTypesPath).AssertOK().AssertInertia("post-types/index")
	admin.Get(path).AssertOK().AssertProp("oidcMembers.data.0.id", request.ID).AssertProp("menuStaffInvitations", false)
	admin.Get("/dashboard/settings/invitations").AssertStatus(404)
	admin.Get(path + "/invitations").AssertStatus(404)
	admin.Post(path+"/invitations", url.Values{"email": {"new@example.com"}, "name": {"New staff"}}).AssertStatus(404)
	client.Post("/auth/invitations/accept", url.Values{}).AssertStatus(404)
	admin.Post(endpoint, url.Values{"status": {"admin"}}).AssertRedirect(path).AssertInvalid("status")
	admin.Post(endpoint, memberForm).AssertRedirect(path)
	active, err := models.FindOIDCMember(client.Context(), subject)
	if err != nil {
		t.Fatal(err)
	}
	member := client.WithSession(map[string]any{"yopem_subject": subject, "cms_oidc_member_key": active.AccessKey})
	member.Get("/dashboard").AssertOK().AssertProp("menuManageCMS", false).AssertPropMissing("overview")
	member.Get("/account").AssertOK()
	member.Get("/dashboard/settings").AssertStatus(403)
	member.Get(postTypesPath).AssertStatus(403)
	member.Post(postTypesPath, nil).AssertStatus(403)
	member.Post(endpoint, url.Values{"status": {models.MemberInactive}}).AssertStatus(403)
	admin.WithSession(map[string]any{"yopem_subject": adminSubject}).Post(endpoint, url.Values{"status": {models.MemberInactive}}).AssertRedirect(path)
	member.WithSession(map[string]any{"yopem_subject": subject, "cms_oidc_member_key": active.AccessKey}).Get("/dashboard").AssertRedirect("/auth/login")
}
