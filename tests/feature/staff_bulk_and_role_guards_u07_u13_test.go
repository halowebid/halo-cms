package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/hash"
	"go.laravel.com/model"
)

func TestStaffBulkActionsProtectionAndRoleDeletionGuardsU07U08U13(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()

	// Create two staff members and a custom role.
	createStaff := func(name, email, pw string) models.User {
		hashed, err := hash.Make(ctx, pw)
		if err != nil {
			t.Fatal(err)
		}
		if err := models.CreatePasswordMember(ctx, models.User{Name: name, Email: email, Password: hashed}); err != nil {
			t.Fatal(err)
		}
		u, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}

	staffA := createStaff("Staff Alpha", "alpha@example.com", "alpha-strong-password-123")
	staffB := createStaff("Staff Beta", "beta@example.com", "beta-strong-password-123")

	editorRole, err := models.CreateRole(ctx, models.Role{
		Key: "bulk_editor", Name: "Bulk Editor", ManageContent: true, ContentScope: "all",
	})
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	if _, err := models.AssignRole(ctx, staffA.ID, editorRole.ID); err != nil {
		t.Fatalf("assign role: %v", err)
	}

	// Sign in Staff Alpha so we can verify live session revocation upon bulk deactivation!
	alphaBrowser := client.NewBrowser()
	alphaBrowser.Post("/auth/login", url.Values{
		"email": {"alpha@example.com"}, "password": {"alpha-strong-password-123"},
	}).AssertRedirect("/dashboard")
	alphaBrowser.Get("/dashboard").AssertOK()

	// Non-admin cannot execute bulk staff actions or delete roles!
	alphaBrowser.PostJSON("/dashboard/users/bulk", map[string]any{
		"action": "deactivate", "userIdsCsv": staffB.ID,
	}).AssertStatus(http.StatusForbidden)
	alphaBrowser.Delete("/dashboard/roles/" + editorRole.ID).AssertStatus(http.StatusForbidden)

	// 1. U08/U13: Deleting an assigned role without force=true is blocked with explicit assignedCount!
	blockedDel := auth.WithHeader("Accept", "application/json").Delete("/dashboard/roles/" + editorRole.ID)
	blockedDel.AssertStatus(http.StatusUnprocessableEntity).AssertSee(`"assignedCount":1`)

	// Explicit force=true unassigns and deletes the role cleanly!
	auth.WithHeader("Accept", "application/json").Delete("/dashboard/roles/" + editorRole.ID + "?force=true").
		AssertOK().AssertSee(`"unassignedCnt":1`)

	// Deleting an unassigned role succeeds directly.
	unassignedRole, _ := models.CreateRole(ctx, models.Role{
		Key: "unused_role", Name: "Unused Role", ManageContent: true, ContentScope: "own",
	})
	auth.WithHeader("Accept", "application/json").Delete("/dashboard/roles/" + unassignedRole.ID).
		AssertOK().AssertSee(`"unassignedCnt":0`)

	// 2. U07: Mixed bulk deactivate including primary admin (protected!), staffA (eligible), and missing user ID (failed).
	bulkDeact := auth.PostJSON("/dashboard/users/bulk", map[string]any{
		"action":     "deactivate",
		"userIdsCsv": admin.ID + "," + staffA.ID + ",missing-user-id",
	}).AssertOK()
	var deactResp struct {
		Succeeded int `json:"succeeded"`
		Skipped   int `json:"skipped"`
		Failed    int `json:"failed"`
		Outcomes  []struct {
			UserID string `json:"userId"`
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"outcomes"`
	}
	if err := json.Unmarshal([]byte(bulkDeact.Body), &deactResp); err != nil {
		t.Fatalf("decode bulk deactivate: %v body=%s", err, bulkDeact.Body)
	}
	if deactResp.Succeeded != 1 || deactResp.Skipped != 1 || deactResp.Failed != 1 {
		t.Fatalf("expected succeeded=1 skipped=1 failed=1, got %+v", deactResp)
	}
	if deactResp.Outcomes[0].Reason != "protected_administrator" || deactResp.Outcomes[1].Status != "succeeded" || deactResp.Outcomes[2].Reason != "not_found" {
		t.Fatalf("unexpected bulk outcomes: %+v", deactResp.Outcomes)
	}

	// Staff Alpha's active session is immediately invalidated on the next request!
	alphaBrowser.Get("/dashboard").AssertRedirect("/auth/login")
	// Primary admin remains active and able to access /dashboard/users!
	auth.Get("/dashboard/users").AssertOK()

	// 3. U07: Bulk delete protects primary admin while deleting eligible staffB cleanly.
	bulkDel := auth.PostJSON("/dashboard/users/bulk", map[string]any{
		"action":     "delete",
		"userIdsCsv": admin.ID + "," + staffB.ID,
	}).AssertOK()
	bulkDel.AssertSee(`"succeeded":1`).AssertSee(`"skipped":1`).AssertSee(`"protected_administrator"`)

	if _, err := model.Query[models.User]().WhereEq("id", staffB.ID).First(ctx); err == nil {
		t.Fatalf("expected staffB to be deleted by bulk delete")
	}
	if _, err := model.Query[models.User]().WhereEq("id", admin.ID).First(ctx); err != nil {
		t.Fatalf("primary admin must NEVER be deleted by bulk delete: %v", err)
	}
}
