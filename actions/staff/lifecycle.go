package staff

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	netmail "net/mail"
	"strings"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/mail"
	"go.laravel.com/model"
)

const (
	inviteTokenTTL        = 72 * time.Hour
	passwordResetTokenTTL = 1 * time.Hour
)

type tokenRow struct {
	ID        string     `db:"id"`
	Kind      string     `db:"kind"`
	Email     string     `db:"email"`
	Name      string     `db:"name"`
	RoleID    string     `db:"role_id"`
	TokenHash string     `db:"token_hash"`
	ExpiresAt time.Time  `db:"expires_at"`
	UsedAt    *time.Time `db:"used_at"`
	CreatedBy string     `db:"created_by"`
	CreatedAt time.Time  `db:"created_at"`
}

func generateRawToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func siteDisplayName(ctx context.Context) string {
	installed, err := models.InstalledCMS(ctx)
	if err == nil {
		if name := strings.TrimSpace(installed.Settings().Name); name != "" {
			return name
		}
	}
	return "Halo CMS"
}

func rowToInvitation(r tokenRow) models.StaffInvitation {
	out := models.StaffInvitation{
		ID:        r.ID,
		Email:     r.Email,
		Name:      r.Name,
		RoleID:    r.RoleID,
		ExpiresAt: r.ExpiresAt.UTC().Format(time.RFC3339Nano),
		CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if r.UsedAt != nil {
		out.UsedAt = r.UsedAt.UTC().Format(time.RFC3339Nano)
	}
	return out
}

// ListInvitations returns staff invitations ordered newest first without exposing token hashes.
func ListInvitations(ctx context.Context) ([]models.StaffInvitation, error) {
	rows, err := db.Table("cms_staff_tokens").
		Select("id", "kind", "email", "name", "role_id", "token_hash", "expires_at", "used_at", "created_by", "created_at").
		WhereEq("kind", models.StaffTokenInvite).
		OrderByDesc("created_at").OrderBy("id").
		Get[tokenRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.StaffInvitation, 0, len(rows))
	for _, r := range rows {
		out = append(out, rowToInvitation(r))
	}
	return out, nil
}

// CreateInvitation issues a single-use, hashed staff invitation token and emails the recipient (P02).
func CreateInvitation(ctx context.Context, actor, email, name, roleID string) (models.StaffInvitation, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	roleID = strings.TrimSpace(roleID)

	addr, err := netmail.ParseAddress(email)
	if err != nil || strings.ToLower(addr.Address) != email || len(email) > 255 {
		return models.StaffInvitation{}, &models.ValidationError{
			Message: "Enter a valid staff email address.",
			Fields:  map[string][]string{"email": {"Enter a valid email address."}},
		}
	}
	if name == "" || len(name) > 120 {
		return models.StaffInvitation{}, &models.ValidationError{
			Message: "Enter a staff member name between 1 and 120 characters.",
			Fields:  map[string][]string{"name": {"Provide a name within 120 characters."}},
		}
	}

	exists, err := db.Table("users").WhereRaw("LOWER(email) = ?", email).Exists(ctx)
	if err != nil {
		return models.StaffInvitation{}, err
	}
	if exists {
		return models.StaffInvitation{}, &models.ValidationError{
			Message: "A staff account with this email already exists.",
			Fields:  map[string][]string{"email": {"This email address is already registered."}},
		}
	}

	if roleID != "" {
		roleExists, err := db.Table("cms_roles").WhereEq("id", roleID).Exists(ctx)
		if err != nil {
			return models.StaffInvitation{}, err
		}
		if !roleExists {
			return models.StaffInvitation{}, &models.ValidationError{
				Message: "Selected role does not exist.",
				Fields:  map[string][]string{"roleId": {"Choose an existing role."}},
			}
		}
	}

	id, err := nanoid.New()
	if err != nil {
		return models.StaffInvitation{}, err
	}
	rawToken, tokenHash, err := generateRawToken()
	if err != nil {
		return models.StaffInvitation{}, err
	}
	now := date.Now(ctx).UTC()
	expiresAt := now.Add(inviteTokenTTL)

	if err := db.Table("cms_staff_tokens").Insert(ctx, db.Values{
		"id":         id,
		"kind":       models.StaffTokenInvite,
		"email":      email,
		"name":       name,
		"role_id":    roleID,
		"token_hash": tokenHash,
		"expires_at": expiresAt,
		"used_at":    nil,
		"created_by": strings.TrimSpace(actor),
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		return models.StaffInvitation{}, err
	}

	siteName := siteDisplayName(ctx)
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	msg := mail.Message{
		Subject: fmt.Sprintf("You are invited to %s", siteName),
		Text: fmt.Sprintf(
			"Hello %s,\n\nYou have been invited to join %s as a staff member.\n\nUse this single-use invitation token to set your password before %s:\n\n%s\n",
			name, siteName, expiresAt.Format(time.RFC3339), rawToken,
		),
	}
	if err := mail.To(mail.Addr(email)).Send(sendCtx, msg); err != nil {
		// Clean up undelivered token so the operator can safely retry without dangling tokens.
		_, _ = db.Table("cms_staff_tokens").WhereEq("id", id).Delete(ctx)
		return models.StaffInvitation{}, errors.New("invitation email delivery failed")
	}

	if strings.TrimSpace(actor) != "" {
		_, _ = auditactions.Record(ctx, "staff.invitation.created", actor, "staff_invitation", id, map[string]any{
			"email":  email,
			"roleId": roleID,
		})
	}

	return models.StaffInvitation{
		ID:        id,
		Email:     email,
		Name:      name,
		RoleID:    roleID,
		ExpiresAt: expiresAt.Format(time.RFC3339Nano),
		CreatedBy: strings.TrimSpace(actor),
		CreatedAt: now.Format(time.RFC3339Nano),
	}, nil
}

// AcceptInvitation validates a single-use invitation token, creates the password staff account,
// optionally assigns the invited role, and marks the token consumed (P02).
func AcceptInvitation(ctx context.Context, rawToken, password string) (models.User, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return models.User{}, &models.ValidationError{
			Message: "Invitation token is required.",
			Fields:  map[string][]string{"token": {"Provide the invitation token."}},
		}
	}
	if len(password) < 12 {
		return models.User{}, &models.ValidationError{
			Message: "Password must be at least 12 characters.",
			Fields:  map[string][]string{"password": {"Choose a password with at least 12 characters."}},
		}
	}

	hashedPassword, err := hash.Make(ctx, password)
	if err != nil {
		return models.User{}, err
	}
	accessKey, err := nanoid.New()
	if err != nil {
		return models.User{}, err
	}

	tokenHash := hashToken(rawToken)
	now := date.Now(ctx).UTC()
	var createdUser models.User
	var inviteID, inviteRoleID string

	err = db.Transaction(ctx, func(ctx context.Context) error {
		row, err := db.Table("cms_staff_tokens").
			Select("id", "kind", "email", "name", "role_id", "token_hash", "expires_at", "used_at", "created_by", "created_at").
			WhereEq("kind", models.StaffTokenInvite).
			WhereEq("token_hash", tokenHash).
			First[tokenRow](ctx)
		if db.IsNotFound(err) {
			return &models.ValidationError{
				Message: "Invitation token is invalid or has expired.",
				Fields:  map[string][]string{"token": {"Invitation token is invalid or has expired."}},
			}
		}
		if err != nil {
			return err
		}
		if row.UsedAt != nil || !row.ExpiresAt.UTC().After(now) {
			return &models.ValidationError{
				Message: "Invitation token is invalid or has expired.",
				Fields:  map[string][]string{"token": {"Invitation token is invalid or has expired."}},
			}
		}

		// Atomic single-use consume guard to prevent concurrent replay.
		consumed, err := db.Table("cms_staff_tokens").
			WhereEq("id", row.ID).
			WhereNull("used_at").
			Update(ctx, db.Values{
				"used_at":    now,
				"updated_at": now,
			})
		if err != nil {
			return err
		}
		if consumed == 0 {
			return &models.ValidationError{
				Message: "Invitation token has already been used.",
				Fields:  map[string][]string{"token": {"Invitation token has already been used."}},
			}
		}

		emailExists, err := db.Table("users").WhereRaw("LOWER(email) = ?", row.Email).Exists(ctx)
		if err != nil {
			return err
		}
		if emailExists {
			return &models.ValidationError{
				Message: "An account with this email already exists.",
				Fields:  map[string][]string{"email": {"This email address is already registered."}},
			}
		}

		user := models.User{
			Name:     row.Name,
			Email:    row.Email,
			Password: hashedPassword,
		}
		if err := model.Create(ctx, &user); err != nil {
			return err
		}
		if err := db.Table("cms_password_members").Insert(ctx, db.Values{
			"user_id":    user.ID,
			"status":     models.MemberActive,
			"access_key": accessKey,
		}); err != nil {
			return err
		}
		if row.RoleID != "" {
			assignID, err := nanoid.New()
			if err != nil {
				return err
			}
			if err := db.Table("cms_role_assignments").Insert(ctx, db.Values{
				"id":         assignID,
				"subject":    user.ID,
				"role_id":    row.RoleID,
				"created_at": now,
			}); err != nil {
				return err
			}
		}
		createdUser = user
		inviteID = row.ID
		inviteRoleID = row.RoleID
		return nil
	})
	if err != nil {
		return models.User{}, err
	}

	_, _ = auditactions.Record(ctx, "staff.invitation.accepted", createdUser.Email, "user", createdUser.ID, map[string]any{
		"invitationId": inviteID,
		"roleId":       inviteRoleID,
	})
	return createdUser, nil
}

// RequestPasswordReset issues a single-use recovery token for an active password account.
// Unknown or inactive emails return nil silently to prevent email enumeration (P01).
func RequestPasswordReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return &models.ValidationError{
			Message: "Enter your email address.",
			Fields:  map[string][]string{"email": {"Email address is required."}},
		}
	}

	installed, err := models.InstalledCMS(ctx)
	if err != nil || installed.AuthMode != models.AuthLaravel {
		return nil
	}

	user, err := model.Query[models.User]().WhereRaw("LOWER(email) = ?", email).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	// Ensure non-admin password member is active before issuing a reset token.
	isAdmin := installed.AdminUserID != nil && *installed.AdminUserID == user.ID
	if !isAdmin {
		member, mErr := models.FindPasswordMember(ctx, user.ID)
		if mErr != nil || member.Status != models.MemberActive {
			return nil
		}
	}

	id, err := nanoid.New()
	if err != nil {
		return err
	}
	rawToken, tokenHash, err := generateRawToken()
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	expiresAt := now.Add(passwordResetTokenTTL)

	if err := db.Table("cms_staff_tokens").Insert(ctx, db.Values{
		"id":         id,
		"kind":       models.StaffTokenPasswordReset,
		"email":      strings.ToLower(user.Email),
		"name":       user.Name,
		"role_id":    "",
		"token_hash": tokenHash,
		"expires_at": expiresAt,
		"used_at":    nil,
		"created_by": "self-service",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		return err
	}

	siteName := siteDisplayName(ctx)
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	msg := mail.Message{
		Subject: fmt.Sprintf("Password reset for %s", siteName),
		Text: fmt.Sprintf(
			"Hello %s,\n\nA password reset was requested for your %s account.\n\nUse this single-use reset token before %s:\n\n%s\n",
			user.Name, siteName, expiresAt.Format(time.RFC3339), rawToken,
		),
	}
	if err := mail.To(mail.Addr(user.Email)).Send(sendCtx, msg); err != nil {
		_, _ = db.Table("cms_staff_tokens").WhereEq("id", id).Delete(ctx)
		return errors.New("password recovery email delivery failed")
	}

	_, _ = auditactions.Record(ctx, "staff.password_reset.requested", user.Email, "user", user.ID, map[string]any{})
	return nil
}

// CompletePasswordReset validates a single-use reset token, updates the password hash,
// rotates the member's access_key to invalidate existing sessions, and burns the token (P01).
func CompletePasswordReset(ctx context.Context, rawToken, newPassword string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return &models.ValidationError{
			Message: "Password reset token is required.",
			Fields:  map[string][]string{"token": {"Provide the password reset token."}},
		}
	}
	if len(newPassword) < 12 {
		return &models.ValidationError{
			Message: "Password must be at least 12 characters.",
			Fields:  map[string][]string{"password": {"Choose a password with at least 12 characters."}},
		}
	}

	hashedPassword, err := hash.Make(ctx, newPassword)
	if err != nil {
		return err
	}
	nextAccessKey, err := nanoid.New()
	if err != nil {
		return err
	}

	tokenHash := hashToken(rawToken)
	now := date.Now(ctx).UTC()
	var userID, userEmail string

	err = db.Transaction(ctx, func(ctx context.Context) error {
		row, err := db.Table("cms_staff_tokens").
			Select("id", "kind", "email", "name", "role_id", "token_hash", "expires_at", "used_at", "created_by", "created_at").
			WhereEq("kind", models.StaffTokenPasswordReset).
			WhereEq("token_hash", tokenHash).
			First[tokenRow](ctx)
		if db.IsNotFound(err) {
			return &models.ValidationError{
				Message: "Password reset token is invalid or has expired.",
				Fields:  map[string][]string{"token": {"Password reset token is invalid or has expired."}},
			}
		}
		if err != nil {
			return err
		}
		if row.UsedAt != nil || !row.ExpiresAt.UTC().After(now) {
			return &models.ValidationError{
				Message: "Password reset token is invalid or has expired.",
				Fields:  map[string][]string{"token": {"Password reset token is invalid or has expired."}},
			}
		}

		// Atomic single-use consume guard to prevent replay.
		consumed, err := db.Table("cms_staff_tokens").
			WhereEq("id", row.ID).
			WhereNull("used_at").
			Update(ctx, db.Values{
				"used_at":    now,
				"updated_at": now,
			})
		if err != nil {
			return err
		}
		if consumed == 0 {
			return &models.ValidationError{
				Message: "Password reset token has already been used.",
				Fields:  map[string][]string{"token": {"Password reset token has already been used."}},
			}
		}

		user, err := model.Query[models.User]().WhereRaw("LOWER(email) = ?", row.Email).First(ctx)
		if db.IsNotFound(err) {
			return &models.ValidationError{
				Message: "Password reset token is invalid or has expired.",
				Fields:  map[string][]string{"token": {"Password reset token is invalid or has expired."}},
			}
		}
		if err != nil {
			return err
		}
		if err := model.Update(ctx, &user, db.Values{"password": hashedPassword}); err != nil {
			return err
		}

		// Rotate access_key to immediately invalidate other active sessions for this member.
		if _, err := db.Table("cms_password_members").
			WhereEq("user_id", user.ID).
			Update(ctx, db.Values{"access_key": nextAccessKey}); err != nil {
			return err
		}

		// Burn any other unused password reset tokens for this account.
		if _, err := db.Table("cms_staff_tokens").
			WhereEq("kind", models.StaffTokenPasswordReset).
			WhereEq("email", row.Email).
			WhereNull("used_at").
			Update(ctx, db.Values{
				"used_at":    now,
				"updated_at": now,
			}); err != nil {
			return err
		}

		userID = user.ID
		userEmail = user.Email
		return nil
	})
	if err != nil {
		return err
	}

	_, _ = auditactions.Record(ctx, "staff.password_reset.completed", userEmail, "user", userID, map[string]any{})
	return nil
}
