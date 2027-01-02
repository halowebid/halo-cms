package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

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
	RoleID   string `json:"roleId"`
}

func (f *newPasswordMember) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.RoleID, rule.Max(21)),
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
		search := strings.TrimSpace(r.URL.Query().Get("search"))
		statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
		roleFilter := strings.TrimSpace(r.URL.Query().Get("role"))
		sortBy := strings.TrimSpace(r.URL.Query().Get("sort"))
		if statusFilter != models.MemberActive && statusFilter != models.MemberInactive {
			statusFilter = ""
		}
		q := db.Table("users").LeftJoin("cms_password_members", "users.id", "=", "cms_password_members.user_id").
			Select("users.id", "users.name", "users.email", "cms_password_members.status")
		if search != "" {
			like := "%" + strings.ToLower(search) + "%"
			q = q.WhereRaw("(LOWER(users.name) LIKE ? OR LOWER(users.email) LIKE ?)", like, like)
		}
		if statusFilter != "" {
			q = q.WhereEq("cms_password_members.status", statusFilter)
		}
		if roleFilter != "" {
			assignedSubjects := db.Table("cms_role_assignments").
				Join("cms_roles", "cms_roles.id", "=", "cms_role_assignments.role_id").
				Select("cms_role_assignments.subject").WhereEq("cms_roles.id", roleFilter)
			q = q.WhereIn("users.id", assignedSubjects)
		}
		switch sortBy {
		case "email_desc":
			q = q.OrderByDesc("users.email")
		case "name_asc":
			q = q.OrderBy("users.name").OrderBy("users.email")
		case "name_desc":
			q = q.OrderByDesc("users.name").OrderBy("users.email")
		default:
			sortBy = "email_asc"
			q = q.OrderBy("users.email")
		}
		members, err := q.Paginate[managedPasswordUser](r, r.Page(20))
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
			"members":         members,
			"adminID":         installed.AdminUserID,
			"roles":           rolesList,
			"roleTypes":       roleTypes,
			"roleAssignments": assignments,
			"staffSearch":     search,
			"staffStatus":     statusFilter,
			"staffRole":       roleFilter,
			"staffSort":       sortBy,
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
	user := models.User{Name: input.Name, Email: input.Email, Password: password}
	if err := models.CreatePasswordMemberWithRole(r, user, input.RoleID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return private(web.Redirect(usersPath).WithStatus(http.StatusSeeOther).WithError("roleId", "Select an available role."))
		}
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

type bulkPasswordMembersForm struct {
	Action     string `json:"action"`
	UserIDsCSV string `json:"userIdsCsv"`
}

func (f *bulkPasswordMembersForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Action, rule.Required, rule.In("deactivate", "activate", "delete")),
		rule.Field(&f.UserIDsCSV, rule.Required, rule.Max(4096)),
	)
}

type BulkStaffOutcome struct {
	UserID string `json:"userId"`
	Status string `json:"status"` // succeeded | skipped | failed
	Reason string `json:"reason,omitempty"`
}

// BulkUpdatePasswordMembers applies deactivate/activate/delete across selected staff accounts
// with explicit row-level outcomes while protecting the current user and primary admin (U07).
func BulkUpdatePasswordMembers(r *web.Request) *web.Response {
	installed := installation(r)
	if installed.AuthMode != models.AuthLaravel || installed.AdminUserID == nil {
		return private(web.Abort(http.StatusNotFound))
	}
	form, err := r.Validate[bulkPasswordMembersForm]()
	if err != nil {
		return web.Fail(err)
	}
	currentSub := Subject(r)
	primaryAdminID := *installed.AdminUserID

	seen := map[string]bool{}
	var ids []string
	for _, part := range strings.Split(form.UserIDsCSV, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			ids = append(ids, trimmed)
		}
	}

	outcomes := make([]BulkStaffOutcome, 0, len(ids))
	succeeded, skipped, failed := 0, 0, 0

	for _, id := range ids {
		if id == primaryAdminID {
			skipped++
			outcomes = append(outcomes, BulkStaffOutcome{UserID: id, Status: "skipped", Reason: "protected_administrator"})
			continue
		}
		if id == currentSub {
			skipped++
			outcomes = append(outcomes, BulkStaffOutcome{UserID: id, Status: "skipped", Reason: "cannot_modify_self"})
			continue
		}
		userRow, uErr := db.Table("users").Join("cms_password_members", "cms_password_members.user_id", "=", "users.id").
			Select("users.id", "users.name").WhereEq("users.id", id).First[struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}](r)
		if db.IsNotFound(uErr) {
			failed++
			outcomes = append(outcomes, BulkStaffOutcome{UserID: id, Status: "failed", Reason: "not_found"})
			continue
		}
		if uErr != nil {
			failed++
			outcomes = append(outcomes, BulkStaffOutcome{UserID: id, Status: "failed", Reason: "lookup_error"})
			continue
		}

		switch form.Action {
		case "deactivate":
			if err := models.UpdatePasswordMember(r, id, userRow.Name, models.MemberInactive); err != nil {
				failed++
				outcomes = append(outcomes, BulkStaffOutcome{UserID: id, Status: "failed", Reason: "update_failed"})
				continue
			}
		case "activate":
			if err := models.UpdatePasswordMember(r, id, userRow.Name, models.MemberActive); err != nil {
				failed++
				outcomes = append(outcomes, BulkStaffOutcome{UserID: id, Status: "failed", Reason: "update_failed"})
				continue
			}
		case "delete":
			if err := db.Transaction(r, func(ctx context.Context) error {
				removed, err := db.Table("cms_password_members").WhereEq("user_id", id).Delete(ctx)
				if err != nil {
					return err
				}
				if removed != 1 {
					return models.ErrNotFound
				}
				if _, err := db.Table("cms_role_assignments").WhereEq("subject", id).Delete(ctx); err != nil {
					return err
				}
				_, err = db.Table("users").WhereEq("id", id).Delete(ctx)
				return err
			}); err != nil {
				failed++
				outcomes = append(outcomes, BulkStaffOutcome{UserID: id, Status: "failed", Reason: "delete_failed"})
				continue
			}
		}
		succeeded++
		outcomes = append(outcomes, BulkStaffOutcome{UserID: id, Status: "succeeded"})
	}

	if r.Header.Get("X-Inertia") == "" && (r.IsJSON() || strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json")) {
		return private(web.JSON(map[string]any{
			"action":    form.Action,
			"succeeded": succeeded,
			"skipped":   skipped,
			"failed":    failed,
			"outcomes":  outcomes,
		}))
	}
	inertia.Flash(r, "staffBulkResult", fmt.Sprintf("Staff accounts: %d updated, %d skipped, %d failed.", succeeded, skipped, failed))
	return private(web.Redirect(usersPath).WithStatus(http.StatusSeeOther))
}
