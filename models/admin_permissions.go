package models

import (
	"context"
	"slices"

	"go.laravel.com/db"
)

var adminPermissions = []string{
	"roles.read", "roles.create", "roles.update", "roles.delete",
	"settings.read", "settings.update",
	"plugins.read", "plugins.create", "plugins.update", "plugins.delete",
}

func validAdminPermissions(permissions []string) bool {
	for i, p := range permissions {
		if !slices.Contains(adminPermissions, p) || slices.Contains(permissions[:i], p) {
			return false
		}
	}
	return true
}

// Only installation administrators can change assigned roles or delegate administrative rights.
func ChangeUnassignedRole(ctx context.Context, id string, scope AccessScope, change func(context.Context) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		rows, err := db.Table("cms_roles").WhereEq("id", id).LockForUpdate().Get[roleRow](ctx)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return ErrNotFound
		}
		if err := ValidateRoleWithinScope(rows[0].toRole(), scope); err != nil {
			return err
		}
		assigned, err := db.Table("cms_role_assignments").WhereEq("role_id", id).Exists(ctx)
		if err != nil {
			return err
		}
		if assigned {
			return ErrForbidden
		}
		return change(ctx)
	})
}
