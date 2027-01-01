package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

func TestInterruptedProjectionRebuild(t *testing.T) {
	client := freshConcurrencyClient(t)
	ctx := client.Context()
	pt := createAndActivateType(t, client, "Article", "Articles", "articles", "collection", "", "", []models.Field{{Key: "title", Label: "Title", Kind: "text"}})
	if _, err := delivery.SavePolicy(ctx, delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"title"}}); err != nil {
		t.Fatal(err)
	}
	caller := delivery.Caller{Token: &models.APIToken{ID: "projection", Audience: models.TokenAudienceContent, Scopes: []string{"content:read", "content:draft", "content:write", "content:publish"}}}
	write := func(id, title, status string) string {
		t.Helper()
		raw, err := json.Marshal(title)
		if err != nil {
			t.Fatal(err)
		}
		input := delivery.WriteInput{Status: status, Data: map[string]json.RawMessage{"title": raw}}
		var result delivery.SingleResult
		if id == "" {
			result, err = delivery.Create(ctx, caller, pt.Key, input)
		} else {
			result, err = delivery.Update(ctx, caller, pt.Key, id, input)
		}
		if err != nil {
			t.Fatal(err)
		}
		saved, ok := result.Data["documentId"].(string)
		if !ok || saved == "" {
			t.Fatal("missing document ID")
		}
		return saved
	}
	id := write("", "Original", "published")
	second := write("", "Second", "published")
	active, err := posttypes.Get(ctx, pt.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	active.Fields = append(active.Fields, models.Field{Key: "summary", Label: "Summary", Kind: "text"})
	if _, err := posttypes.Save(ctx, "designer", pt.ID, active, ""); err != nil {
		t.Fatal(err)
	}
	candidate, err := posttypes.Get(ctx, pt.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	batch := posttypes.ProjectionBatch{TypeID: pt.ID, SchemaID: candidate.CandidateID, Limit: 1}
	if n, err := posttypes.BuildProjectionBatch(ctx, batch); err != nil || n != 1 {
		t.Fatalf("first batch: %d, %v", n, err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := posttypes.BuildProjectionBatch(stopped, batch); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
	client.AssertDatabaseHas("post_types", db.Values{"id": pt.ID, "active_id": active.ActiveID})
	client.AssertDatabaseCount("revision_projections", 3)
	write(id, "Private draft", "draft")
	write("", "During rebuild", "published")
	client.Get("/api/v2/articles").AssertOK().AssertSee("Original").AssertSee("During rebuild").AssertDontSee("Private draft").AssertDontSee(`"summary"`)
	if n, err := posttypes.BuildProjectionBatch(ctx, batch); err != nil || n != 1 {
		t.Fatalf("resume: %d, %v", n, err)
	}
	write("", "Last change", "published")
	if err := posttypes.Activate(ctx, "designer", pt.ID, candidate.CandidateID, active.ActiveID, nil); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("post_types", db.Values{"id": pt.ID, "active_id": candidate.CandidateID})
	client.AssertDatabaseCount("revision_projections", 5)
	client.AssertDatabaseMissing("revision_projections", db.Values{"schema_id": active.ActiveID})
	client.Get("/api/v2/articles").AssertOK().AssertSee("Original").AssertSee("During rebuild").AssertSee("Last change").AssertDontSee("Private draft")
	if _, err := posttypes.BuildProjectionBatch(ctx, posttypes.ProjectionBatch{TypeID: pt.ID, SchemaID: active.ActiveID, Limit: 1}); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("obsolete schema: %v", err)
	}
	if err := posttypes.RebuildProjections(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("revision_projections", 5)
	client.Get("/api/v2/articles").AssertOK().AssertSee("Original").AssertDontSee("Private draft")

	if _, err := delivery.GetOne(ctx, caller, pt.Key, second, delivery.QueryOptions{}); err != nil {
		t.Fatal(err)
	}
	// A damaged publication pointer must not expose another document's draft.
	draft, err := db.Table("document_variants").WhereEq("document_id", id).Select("draft_id").First[struct {
		ID string `db:"draft_id"`
	}](ctx)
	if err != nil || draft.ID == "" {
		t.Fatalf("read private draft: %v", err)
	}
	if n, err := db.Table("document_variants").WhereEq("document_id", second).Update(ctx, db.Values{"published_id": draft.ID}); err != nil || n != 1 {
		t.Fatalf("set invalid pointer: %v", err)
	}
	if _, err := delivery.GetOne(ctx, caller, pt.Key, second, delivery.QueryOptions{}); err == nil {
		t.Fatal("projected read accepted a revision from another variant")
	}
}
