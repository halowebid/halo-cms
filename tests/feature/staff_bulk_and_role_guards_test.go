package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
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

	outside := models.User{Name: "No CMS access", Email: "outside@example.com", Password: staffB.Password}
	if err := model.Create(ctx, &outside); err != nil {
		t.Fatal(err)
	}
	bulkDel := auth.PostJSON("/dashboard/users/bulk", map[string]any{
		"action":     "delete",
		"userIdsCsv": admin.ID + "," + staffB.ID + "," + outside.ID + "," + staffB.ID,
	}).AssertOK()
	bulkDel.AssertSee(`"failed":1`).AssertSee(`"not_found"`)
	if _, err := model.Find[models.User](ctx, outside.ID); err != nil {
		t.Fatalf("bulk delete removed a user without CMS membership: %v", err)
	}
	bulkDel.AssertSee(`"succeeded":1`).AssertSee(`"skipped":1`).AssertSee(`"protected_administrator"`)

	if _, err := model.Query[models.User]().WhereEq("id", staffB.ID).First(ctx); err == nil {
		t.Fatalf("expected staffB to be deleted by bulk delete")
	}
	if _, err := model.Query[models.User]().WhereEq("id", admin.ID).First(ctx); err != nil {
		t.Fatalf("primary admin must NEVER be deleted by bulk delete: %v", err)
	}
}

func TestRoleUpdateAndPermissionCeilingU09(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	ctx := client.Context()

	// 1. Create role via HTTP and update via PATCH /dashboard/roles/{role}.
	createdRes := auth.WithHeader("Accept", "application/json").PostJSON("/dashboard/roles", map[string]any{
		"name":             "Regional Editor",
		"description":      " Drafts for one region. ",
		"key":              "regional_editor",
		"manageContent":    true,
		"publishContent":   false,
		"contentScope":     "own",
		"allowedTypesJson": `["articles"]`,
		"deniedFieldsJson": `["articles.internal_notes"]`,
	}).AssertStatus(http.StatusCreated)
	var createPayload struct {
		Role models.Role `json:"role"`
	}
	if err := json.Unmarshal([]byte(createdRes.Body), &createPayload); err != nil {
		t.Fatalf("decode create role: %v body=%s", err, createdRes.Body)
	}

	if createPayload.Role.Description != "Drafts for one region." {
		t.Fatal("missing role description")
	}
	auth.WithHeader("Accept", "application/json").PostJSON("/dashboard/roles", map[string]string{"name": "Writer", "key": "writer", "contentScope": "own", "description": strings.Repeat("a", 501)}).AssertInvalid("description")
	// Update role via PATCH: add publishContent, locale restriction, and verify persistence.
	patchRes := auth.WithHeader("Accept", "application/json").PatchJSON("/dashboard/roles/"+createPayload.Role.ID, map[string]any{
		"name":               "Regional Lead",
		"description":        "Publishes regional articles.",
		"key":                "regional_editor",
		"manageContent":      true,
		"publishContent":     true,
		"contentScope":       "all",
		"allowedTypesJson":   `["articles"]`,
		"deniedFieldsJson":   `["articles.internal_notes"]`,
		"localeRestricted":   true,
		"allowedLocalesJson": `["en","id"]`,
		"conditionKey":       "creator",
	}).AssertOK()
	var patchPayload struct {
		Role models.Role `json:"role"`
	}
	if err := json.Unmarshal([]byte(patchRes.Body), &patchPayload); err != nil {
		t.Fatalf("decode patch role: %v body=%s", err, patchRes.Body)
	}
	if patchPayload.Role.Name != "Regional Lead" || !patchPayload.Role.PublishContent || !patchPayload.Role.LocaleRestricted || len(patchPayload.Role.AllowedLocales) != 2 {
		t.Fatalf("unexpected patched role: %+v", patchPayload.Role)
	}

	// Verify reload preserves exact updated matrix.
	rolesList, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatalf("list roles: %v", err)
	}
	found := false
	for _, r := range rolesList {
		if r.ID == createPayload.Role.ID {
			found = true
			if r.Description != "Publishes regional articles." || r.Name != "Regional Lead" || !r.PublishContent || !r.LocaleRestricted || r.ConditionKey != "creator" {
				t.Fatalf("reloaded role mismatch: %+v", r)
			}
		}
	}
	if !found {
		t.Fatalf("updated role not found on reload")
	}

	// 2. U09 Permission Ceiling: a restricted actor cannot grant capabilities, types, fields, or locales beyond their ceiling.
	actorScope := models.AccessScope{
		Actor:             "staff:limited-manager",
		FullAdmin:         false,
		CanDesignTypes:    false,
		CanActivateTypes:  false,
		CanManageContent:  true,
		CanPublishContent: false,
		OwnContentOnly:    true,
		AllowedTypes:      map[string]bool{"articles": true},
		DeniedFields:      map[string]bool{"articles.secret": true},
		ContentRoles: []models.Role{
			{
				ManageContent:    true,
				ContentScope:     "own",
				AllowedTypes:     []string{"articles"},
				DeniedFields:     []string{"articles.secret"},
				LocaleRestricted: true,
				AllowedLocales:   []string{"en"},
			},
		},
	}

	// Exceeding capability ceiling (PublishContent) -> Forbidden.
	if _, err := models.CreateRoleWithScope(ctx, models.Role{
		Name: "Escalate Publish", Key: "esc_pub", ManageContent: true, PublishContent: true,
		ContentScope: "own", AllowedTypes: []string{"articles"}, DeniedFields: []string{"articles.secret"},
		LocaleRestricted: true, AllowedLocales: []string{"en"},
	}, actorScope); err != models.ErrForbidden {
		t.Fatalf("expected ErrForbidden for PublishContent escalation, got %v", err)
	}

	// Exceeding scope ceiling ("all" vs "own") -> Forbidden.
	if _, err := models.CreateRoleWithScope(ctx, models.Role{
		Name: "Escalate Scope", Key: "esc_scope", ManageContent: true,
		ContentScope: "all", AllowedTypes: []string{"articles"}, DeniedFields: []string{"articles.secret"},
		LocaleRestricted: true, AllowedLocales: []string{"en"},
	}, actorScope); err != models.ErrForbidden {
		t.Fatalf("expected ErrForbidden for ContentScope escalation, got %v", err)
	}

	// Exceeding type ceiling ("pages" not in actor's allowed types) -> Forbidden.
	if _, err := models.CreateRoleWithScope(ctx, models.Role{
		Name: "Escalate Type", Key: "esc_type", ManageContent: true,
		ContentScope: "own", AllowedTypes: []string{"pages"}, DeniedFields: []string{"articles.secret"},
		LocaleRestricted: true, AllowedLocales: []string{"en"},
	}, actorScope); err != models.ErrForbidden {
		t.Fatalf("expected ErrForbidden for AllowedTypes escalation, got %v", err)
	}

	// Dropping actor's denied field -> Forbidden.
	if _, err := models.CreateRoleWithScope(ctx, models.Role{
		Name: "Escalate Field", Key: "esc_field", ManageContent: true,
		ContentScope: "own", AllowedTypes: []string{"articles"}, DeniedFields: []string{},
		LocaleRestricted: true, AllowedLocales: []string{"en"},
	}, actorScope); err != models.ErrForbidden {
		t.Fatalf("expected ErrForbidden for DeniedFields escalation, got %v", err)
	}

	// Exceeding locale ceiling ("fr" not in actor's ["en"]) -> Forbidden.
	if _, err := models.CreateRoleWithScope(ctx, models.Role{
		Name: "Escalate Locale", Key: "esc_loc", ManageContent: true,
		ContentScope: "own", AllowedTypes: []string{"articles"}, DeniedFields: []string{"articles.secret"},
		LocaleRestricted: true, AllowedLocales: []string{"fr"},
	}, actorScope); err != models.ErrForbidden {
		t.Fatalf("expected ErrForbidden for AllowedLocales escalation, got %v", err)
	}

	// Valid subset within actor's ceiling -> Succeeds!
	if _, err := models.CreateRoleWithScope(ctx, models.Role{
		Name: "Valid Subset", Key: "valid_subset", ManageContent: true,
		ContentScope: "own", AllowedTypes: []string{"articles"}, DeniedFields: []string{"articles.secret"},
		LocaleRestricted: true, AllowedLocales: []string{"en"},
	}, actorScope); err != nil {
		t.Fatalf("expected valid subset role creation to succeed, got %v", err)
	}
}

func TestStaffBulkRedirectReportsPartialFailureU07(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	if err := models.CreatePasswordMember(ctx, models.User{Name: "Writer", Email: "writer@example.com", Password: "unused"}); err != nil {
		t.Fatal(err)
	}
	user, err := model.Query[models.User]().WhereEq("email", "writer@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	auth.WithHeader("X-Inertia", "true").PostJSON("/dashboard/users/bulk", map[string]string{"action": "deactivate", "userIdsCsv": user.ID + "," + admin.ID + ",missing"}).AssertRedirect("/dashboard/users")
	auth.Get("/dashboard/users").AssertOK().AssertFlash("staffBulkResult", "Staff accounts: 1 updated, 1 skipped, 1 failed.")
}
