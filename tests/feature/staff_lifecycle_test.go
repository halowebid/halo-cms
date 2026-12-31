package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
)

func extractLastNonEmptyLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if trimmed := strings.TrimSpace(lines[i]); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func TestStaffInvitationsAndSingleUsePasswordRecovery(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	emails := mailtest.New(client)

	// Create an Editor role to attach to the staff invitation.
	role, err := models.CreateRole(client.Context(), models.Role{
		Key:           "content-editor",
		Name:          "Content Editor",
		ManageContent: true,
	})
	if err != nil {
		t.Fatalf("create role: %v", err)
	}

	// 1. Admin invites editor@example.com with the Editor role (P02).
	auth.PostJSON("/dashboard/users/invitations", map[string]any{
		"email":  "editor@example.com",
		"name":   "Nadia Kusuma",
		"roleId": role.ID,
	}).AssertStatus(http.StatusCreated)

	// Extract raw invite token from delivered email.
	var inviteToken string
	emails.AssertSent(func(m mail.Message, email *mail.Email) bool {
		if email.HasTo("editor@example.com") && strings.Contains(m.Subject, "invited") {
			inviteToken = extractLastNonEmptyLine(m.Text)
			return inviteToken != ""
		}
		return false
	})

	// Raw token must NEVER be stored in cms_staff_tokens (only its SHA-256 hash).
	rawStored, err := db.Table("cms_staff_tokens").WhereEq("token_hash", inviteToken).Exists(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if rawStored {
		t.Fatal("raw invitation token must never be stored in database")
	}

	// 2. Weak password rejected; valid acceptance creates active staff user + role assignment.
	client.PostJSON("/auth/invitations/accept", map[string]any{
		"token":                 inviteToken,
		"password":              "short",
		"password_confirmation": "short",
	}).AssertStatus(http.StatusUnprocessableEntity)

	const initialPass = "initial editor password 2026"
	client.PostJSON("/auth/invitations/accept", map[string]any{
		"token":                 inviteToken,
		"password":              initialPass,
		"password_confirmation": initialPass,
	}).AssertStatus(http.StatusCreated)

	// Replaying the consumed invitation token must be rejected!
	client.PostJSON("/auth/invitations/accept", map[string]any{
		"token":                 inviteToken,
		"password":              initialPass,
		"password_confirmation": initialPass,
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Verify invited user exists, is active, and received the Editor role scope.
	editor, err := model.Query[models.User]().WhereEq("email", "editor@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("find invited editor: %v", err)
	}
	scope, err := models.ResolveAccessScope(client.Context(), editor.ID, editor.Email, false)
	if err != nil {
		t.Fatal(err)
	}
	if !scope.CanManageContent || scope.FullAdmin {
		t.Fatalf("expected invited editor to have CanManageContent without FullAdmin, got %+v", scope)
	}

	// Invited editor signs in and accesses /dashboard.
	client.Post("/auth/login", url.Values{
		"email":    {"editor@example.com"},
		"password": {initialPass},
	}).AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()

	// 3. Expired invitation token is rejected!
	auth.PostJSON("/dashboard/users/invitations", map[string]any{
		"email": "late@example.com",
		"name":  "Late Joiner",
	}).AssertStatus(http.StatusCreated)
	var expiredToken string
	emails.AssertSent(func(m mail.Message, email *mail.Email) bool {
		if email.HasTo("late@example.com") {
			expiredToken = extractLastNonEmptyLine(m.Text)
			return expiredToken != ""
		}
		return false
	})
	client.Travel(73 * time.Hour)
	client.PostJSON("/auth/invitations/accept", map[string]any{
		"token":                 expiredToken,
		"password":              "valid expired password 2026",
		"password_confirmation": "valid expired password 2026",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// 4. Password recovery (P01): unknown email returns 200 OK with ZERO emails sent (no enumeration).
	sentBefore := len(emails.Emails())
	client.PostJSON("/auth/password-reset/request", map[string]any{
		"email": "nonexistent@example.com",
	}).AssertOK()
	if len(emails.Emails()) != sentBefore {
		t.Fatalf("expected no email sent for unknown account, got %d new emails", len(emails.Emails())-sentBefore)
	}

	// Known active staff account receives single-use reset token.
	client.PostJSON("/auth/password-reset/request", map[string]any{
		"email": "editor@example.com",
	}).AssertOK()
	var resetToken string
	emails.AssertSent(func(m mail.Message, email *mail.Email) bool {
		if email.HasTo("editor@example.com") && strings.Contains(m.Subject, "Password reset") {
			resetToken = extractLastNonEmptyLine(m.Text)
			return resetToken != ""
		}
		return false
	})

	// Complete password reset with a new password.
	const newPass = "rotated strong editor pass 2026"
	client.PostJSON("/auth/password-reset/complete", map[string]any{
		"token":                 resetToken,
		"password":              newPass,
		"password_confirmation": newPass,
	}).AssertOK()

	// Replaying the consumed reset token must be rejected!
	client.PostJSON("/auth/password-reset/complete", map[string]any{
		"token":                 resetToken,
		"password":              "another strong password 2026",
		"password_confirmation": "another strong password 2026",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Prior active session was invalidated by access_key rotation!
	client.Get("/dashboard").AssertRedirect("/auth/login")

	// Old password no longer works; new password succeeds!
	client.Post("/auth/login", url.Values{
		"email":    {"editor@example.com"},
		"password": {initialPass},
	}).AssertInvalid("email")

	client.Post("/auth/login", url.Values{
		"email":    {"editor@example.com"},
		"password": {newPass},
	}).AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()
}
