package feature_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"go.laravel.com/db"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
)

func TestRoleAssignmentDeletionConcurrencyU13(t *testing.T) {
	url := os.Getenv("HALO_TEST_DATABASE_URL")
	if !strings.HasPrefix(url, "postgres") && !strings.HasPrefix(url, "mysql") {
		t.Skip("set HALO_TEST_DATABASE_URL to an isolated PostgreSQL or MySQL database for concurrent transactions")
	}
	client := tests.New(t)
	ctx := db.Outside(client.Context())
	for i := 0; i < 20; i++ {
		role, err := models.CreateRole(ctx, models.Role{Key: fmt.Sprintf("race_guard_%d", i), Name: fmt.Sprintf("Race Guard %d", i)})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		assignment := make(chan error, 1)
		deletion := make(chan error, 1)
		go func() {
			<-start
			_, err := models.AssignRole(ctx, "staff", role.ID)
			assignment <- err
		}()
		go func() {
			<-start
			_, err := models.DeleteRole(ctx, role.ID, false)
			deletion <- err
		}()
		close(start)
		assignErr, deleteErr := <-assignment, <-deletion
		var validation *models.ValidationError
		if !((assignErr == nil && errors.As(deleteErr, &validation)) || (errors.Is(assignErr, models.ErrNotFound) && deleteErr == nil)) {
			t.Errorf("assignment=%v deletion=%v", assignErr, deleteErr)
		}
		if _, err := models.DeleteRole(ctx, role.ID, true); err != nil && !errors.Is(err, models.ErrNotFound) {
			t.Fatalf("cleanup: %v", err)
		}
	}
}

func TestRoleAssignmentDeletionGuardsU13(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	role, err := models.CreateRole(ctx, models.Role{Key: "race_guard", Name: "Race Guard"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, "staff-one", role.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, "staff-two", role.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, "staff-one", role.ID); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("duplicate assignment: got %v", err)
	}
	count, err := models.DeleteRole(ctx, role.ID, false)
	var validation *models.ValidationError
	if count != 2 || !errors.As(err, &validation) {
		t.Fatalf("guarded delete: count=%d error=%v", count, err)
	}
	assignments, err := models.ListRoleAssignments(ctx)
	if err != nil || len(assignments) != 2 {
		t.Fatalf("assignments after guarded delete: %v error=%v", assignments, err)
	}
	count, err = models.DeleteRole(ctx, role.ID, true)
	if count != 2 || err != nil {
		t.Fatalf("forced delete: count=%d error=%v", count, err)
	}
	assignments, err = models.ListRoleAssignments(ctx)
	if err != nil || len(assignments) != 0 {
		t.Fatalf("assignments after forced delete: %v error=%v", assignments, err)
	}
	if _, err := models.AssignRole(ctx, "staff-three", role.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("assignment after deletion: got %v", err)
	}
	if _, err := models.DeleteRole(ctx, role.ID, true); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("repeated delete: got %v", err)
	}
}
