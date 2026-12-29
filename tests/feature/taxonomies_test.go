package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestTaxonomiesHierarchyAssignmentAndMerge(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Taxonomy Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Create hierarchical Categories taxonomy scoped to post.
	auth.Post("/dashboard/taxonomies", url.Values{
		"key":          {"category"},
		"singular":     {"Category"},
		"plural":       {"Categories"},
		"hierarchical": {"true"},
		"routeBase":    {"category"},
		"postTypesCsv": {"post"},
	}).AssertRedirect("/dashboard/taxonomies")

	// Create flat Tags taxonomy available to all post types.
	auth.Post("/dashboard/taxonomies", url.Values{
		"key":          {"post_tag"},
		"singular":     {"Tag"},
		"plural":       {"Tags"},
		"hierarchical": {"false"},
		"routeBase":    {"tag"},
	}).AssertRedirect("/dashboard/taxonomies")

	// Verify Inertia index page renders taxonomies.
	auth.Get("/dashboard/taxonomies").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("taxonomies.0.key", func(v string) bool { return v == "category" }).Etc()
	})

	list, err := taxonomies.List(client.Context())
	if err != nil {
		t.Fatalf("list taxonomies: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 taxonomies, got %d", len(list))
	}
	var catID, tagID string
	for _, tax := range list {
		if tax.Key == "category" {
			catID = tax.ID
		}
		if tax.Key == "post_tag" {
			tagID = tax.ID
		}
	}

	// Add parent and child terms under hierarchical category.
	auth.Post("/dashboard/taxonomies/"+catID+"/terms", url.Values{
		"name": {"Engineering"},
		"slug": {"engineering"},
	}).AssertRedirect("/dashboard/taxonomies")

	list, _ = taxonomies.List(client.Context())
	var engID string
	for _, tax := range list {
		if tax.ID == catID && len(tax.Terms) == 1 {
			engID = tax.Terms[0].ID
		}
	}
	if engID == "" {
		t.Fatalf("expected Engineering term to exist")
	}

	auth.Post("/dashboard/taxonomies/"+catID+"/terms", url.Values{
		"name":     {"Backend"},
		"slug":     {"backend"},
		"parentId": {engID},
	}).AssertRedirect("/dashboard/taxonomies")

	// Duplicate slug in same taxonomy must be rejected.
	auth.Post("/dashboard/taxonomies/"+catID+"/terms", url.Values{
		"name": {"Backend Duplicate"},
		"slug": {"backend"},
	}).AssertInvalid("slug")

	// Flat taxonomy must reject parentId.
	auth.Post("/dashboard/taxonomies/"+tagID+"/terms", url.Values{
		"name": {"Go"},
	}).AssertRedirect("/dashboard/taxonomies")

	list, _ = taxonomies.List(client.Context())
	var goTagID, backendID string
	for _, tax := range list {
		for _, term := range tax.Terms {
			if term.Slug == "go" {
				goTagID = term.ID
			}
			if term.Slug == "backend" {
				backendID = term.ID
			}
		}
	}
	auth.Post("/dashboard/taxonomies/"+tagID+"/terms", url.Values{
		"name":     {"Nested Tag"},
		"parentId": {goTagID},
	}).AssertInvalid("parentId")

	// Create a post type and entry, then assign Backend + Go terms.
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	auth.Post(postTypesPath, url.Values{
		"label": {"Post"}, "plural": {"Posts"}, "key": {"post"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	changesJSON, _ := json.Marshal(map[string]any{pt.Fields[0].ID: "Taxonomy Article"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"tax-create-1"},
		"changesJson":    {string(changesJSON)},
		"clearJson":      {"[]"},
	}).AssertValid()

	var docID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(value string) bool { docID = value; return value != "" }).Etc()
	})

	rawIDs, _ := json.Marshal([]string{backendID, goTagID})
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/terms", url.Values{
		"termIdsJson": {string(rawIDs)},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")

	assigned, err := taxonomies.DocumentTermIDs(client.Context(), docID)
	if err != nil {
		t.Fatalf("read document terms: %v", err)
	}
	if len(assigned) != 2 {
		t.Fatalf("expected 2 assigned terms, got %v", assigned)
	}

	// Merge Backend into Engineering; entry should have Engineering + Go without duplicate edges.
	auth.Post("/dashboard/taxonomies/"+catID+"/terms/"+backendID+"/merge", url.Values{
		"targetTermId": {engID},
	}).AssertRedirect("/dashboard/taxonomies")

	assignedAfter, err := taxonomies.DocumentTermIDs(client.Context(), docID)
	if err != nil {
		t.Fatalf("read document terms after merge: %v", err)
	}
	if len(assignedAfter) != 2 {
		t.Fatalf("expected 2 assigned terms after merge, got %v", assignedAfter)
	}
	hasEng := false
	for _, id := range assignedAfter {
		if id == backendID {
			t.Fatalf("merged source term %s should no longer be assigned", backendID)
		}
		if id == engID {
			hasEng = true
		}
	}
	if !hasEng {
		t.Fatalf("expected merged target term %s to be assigned, got %v", engID, assignedAfter)
	}
}
