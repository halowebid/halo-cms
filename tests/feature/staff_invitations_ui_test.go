package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/mailtest"
	"go.laravel.com/webtest"
)

func TestStaffInvitationsWorkspaceUI(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	emails := mailtest.New(client)

	// Unauthenticated user redirects to login.
	client.Get("/dashboard/settings/invitations").AssertRedirect("/auth/login")

	// Admin invites a staff member via Inertia request.
	auth.WithHeader("X-Inertia", "true").Post("/dashboard/users/invitations", url.Values{
		"name":  {"Sam Editor"},
		"email": {"sam.editor@example.com"},
	}).AssertRedirect("/dashboard/settings/invitations")

	if len(emails.Emails()) != 1 {
		t.Fatalf("expected 1 invitation email sent, got %d", len(emails.Emails()))
	}

	// Workspace renders Inertia page with the newly sent invitation.
	auth.Get("/dashboard/settings/invitations").AssertOK().AssertProp("menuStaffInvitations", true).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("invitations.0.email", func(v string) bool { return v == "sam.editor@example.com" }).
			Where("invitations.0.name", func(v string) bool { return v == "Sam Editor" }).Etc()
	})
}
