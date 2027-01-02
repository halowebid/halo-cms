package feature_test

import (
	"context"
	"errors"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
)

func TestDelegatedRoleWritesRecheckAuthority(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	grant, err := models.CreateRole(ctx, models.Role{Key: "delegate_grant", Name: "Delegate grant", AdminPermissions: []string{"roles.create", "roles.update", "roles.delete"}, DesignTypes: true})
	if err != nil {
		t.Fatal(err)
	}
	assignment, err := models.AssignRole(ctx, "delegate", grant.ID)
	if err != nil {
		t.Fatal(err)
	}
	target, err := models.CreateRole(ctx, models.Role{Key: "delegate_target", Name: "Delegate target", DesignTypes: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, permission := range []string{"roles.create", "roles.update", "roles.delete"} {
		err = models.WithDelegatedRoleAuthority(ctx, "delegate", "staff:delegate", permission, func(ctx context.Context, scope models.AccessScope) error {
			return models.ValidateRoleWithinScope(target, scope)
		})
		if err != nil {
			t.Fatalf("%s with authority: %v", permission, err)
		}
	}
	grant.DesignTypes = false
	grant.AdminPermissions = []string{"roles.update", "roles.delete"}
	if _, err = models.UpdateRole(ctx, grant.ID, grant); err != nil {
		t.Fatal(err)
	}
	err = models.WithDelegatedRoleAuthority(ctx, "delegate", "staff:delegate", "roles.create", func(context.Context, models.AccessScope) error { t.Fatal("revoked create called"); return nil })
	if !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("revoked create: %v", err)
	}
	err = models.WithDelegatedRoleAuthority(ctx, "delegate", "staff:delegate", "roles.update", func(ctx context.Context, scope models.AccessScope) error {
		return models.ChangeUnassignedRole(ctx, target.ID, scope, func(context.Context) error { t.Fatal("outside ceiling called"); return nil })
	})
	if !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("reduced ceiling: %v", err)
	}
	if err = models.RevokeRoleAssignment(ctx, assignment); err != nil {
		t.Fatal(err)
	}
	for _, permission := range []string{"roles.create", "roles.update", "roles.delete"} {
		err = models.WithDelegatedRoleAuthority(ctx, "delegate", "staff:delegate", permission, func(context.Context, models.AccessScope) error { t.Fatal("revoked delegate called"); return nil })
		if !errors.Is(err, models.ErrForbidden) {
			t.Errorf("%s after revocation: %v", permission, err)
		}
	}
}
