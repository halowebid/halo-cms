package feature_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/bootstrap"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

// RefreshDatabase wraps requests in one transaction. This race needs independent commits.
func freshConcurrencyClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	databaseURL := os.Getenv("HALO_ACTIVATION_TEST_URL")
	if databaseURL == "" {
		databaseURL = "sqlite:" + filepath.Join(t.TempDir(), "activation.sqlite")
	} else {
		u, err := url.Parse(databaseURL)
		if err != nil || (u.Scheme != "postgres" && u.Scheme != "mysql") || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/halo_activation_test" || u.RawQuery != "" {
			t.Fatal("Use a new loopback PostgreSQL or MySQL database named halo_activation_test on an explicit port.")
		}
	}
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "APP_URL": setupOrigin, "DATABASE_URL": databaseURL,
		"SETUP_TOKEN": setupToken, "AUTH_MODE": "off", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory",
		"INERTIA_SSR": "false", "OTEL_SDK_DISABLED": "true",
	}))
	ctx := client.Context()
	schema := db.From(ctx).Schema()
	tables, err := schema.Tables(ctx)
	if err != nil || len(tables) != 0 {
		t.Fatalf("Need an empty test database: %v (%d tables)", err, len(tables))
	}
	client.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertRedirect("/setup")
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"off"}, "site_name": {"Activation"},
		"site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	return client
}

func TestConcurrentTypeActivation(t *testing.T) {
	client := freshConcurrencyClient(t)
	ctx := client.Context()
	schema := db.From(ctx).Schema()
	for table, columns := range map[string][]string{
		"field_unique_claims":     {"type_id", "field_id", "locale", "normalized_value"},
		"editorial_release_items": {"release_id", "type_id", "document_id", "locale"},
	} {
		unique, err := schema.HasUnique(ctx, table, columns...)
		if err != nil || !unique {
			t.Fatalf("missing unique index on %s %v: %v", table, columns, err)
		}
	}
	before, err := schema.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"},
		"fieldsJson": {`[{"key":"title","kind":"text","label":"Title"}]`},
	}).AssertValid()
	types, err := posttypes.List(ctx)
	if err != nil || len(types) != 1 || types[0].ActiveID != "" || types[0].CandidateID == "" {
		t.Fatalf("expected one draft: %+v, %v", types, err)
	}
	pt := types[0]
	first, second := raceWrites(ctx, func(ctx context.Context, i int) error {
		return posttypes.Activate(ctx, []string{"first", "second"}[i], pt.ID, pt.CandidateID, "", nil)
	})
	if first != nil || !errors.Is(second, models.ErrInvalid) {
		t.Fatalf("expected one commit and one stale definition: %v, %v", first, second)
	}
	client.AssertDatabaseCount("post_types", 1).AssertDatabaseCount("type_revisions", 1)
	client.AssertDatabaseHas("post_types", db.Values{
		"id": pt.ID, "status": "active", "generation": 2,
		"active_id": pt.CandidateID, "candidate_id": pt.CandidateID,
	})
	after, err := schema.Tables(ctx)
	if err != nil || !slices.Equal(before, after) {
		t.Fatalf("physical schema changed during type creation or activation: %v, %v, %v", before, after, err)
	}
}

func raceWrites(ctx context.Context, write func(context.Context, int) error) (error, error) {
	raceCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := range 2 {
		go func() {
			ready.Done()
			<-start
			results <- write(raceCtx, i)
		}()
	}
	ready.Wait()
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	return first, second
}
