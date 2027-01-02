package feature_test

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

func TestMenusB17B19ImportExceptionsManagedSlugFollowAndWithdrawnTranslation(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess(admin.ID)

	// B17: Import a WordPress classic menu with BOTH a missing parent and an unknown theme location.
	snapJSON := `{"installation":"wp-menu","sites":[{"blog_id":1,"prefix":"wp_","timezone":"UTC","posts":[{"id":1,"type":"post","status":"publish","slug":"hello","title":"Hello"}]}]}`
	wpSite, err := wpmigrations.CreateSite(ctx, "WP Menu Site", admin.ID, []byte(snapJSON))
	if err != nil {
		t.Fatalf("create wp site: %v", err)
	}
	classicWithMissingParent := `[{"ID":"10","ParentID":"999","Type":"custom","Title":"Orphan Child","URL":"/orphan"}]`
	err = wpmigrations.ImportNavigation(ctx, wpSite.ID, wpmigrations.NavigationImport{
		Key:      "legacy_sidebar",
		Name:     "Legacy Sidebar",
		Location: "sidebar_legacy",
		Classic:  classicWithMissingParent,
	})
	if err == nil || !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("B17: expected invalid error for missing parent + unknown location, got %v", err)
	}
	if !strings.Contains(err.Error(), "unknown theme location") || !strings.Contains(err.Error(), "missing parent") {
		t.Fatalf("B17: expected BOTH missing parent and unknown theme location reported, got: %v", err)
	}
	// Verify no menu was silently created or assigned.
	client.AssertDatabaseCount("site_menus", 0)

	// B19: Publish a localized article (en + fr), link it in a published French menu, rename slug, then withdraw French translation.
	articlePT := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	})
	fID := map[string]string{}
	for _, f := range articlePT.Fields {
		fID[f.Key] = f.ID
	}

	enVals, _ := json.Marshal(map[string]any{fID["title"]: "Summer Guide", fID["slug"]: "summer-guide"})
	docID, err := entries.Write(ctx, scope, articlePT.ID, "", "create", entries.Input{
		SchemaRevision: articlePT.CandidateID, OperationID: "b19-en-create", Locale: "en", ChangesJSON: string(enVals), ClearJSON: "[]",
	})
	if err != nil {
		t.Fatalf("create en article: %v", err)
	}
	enEntry, err := entries.Get(ctx, scope, articlePT.ID, docID, "en")
	if err != nil {
		t.Fatalf("get en: %v", err)
	}
	if err := entries.Publish(ctx, scope, articlePT.ID, docID, entries.PublicationInput{
		Input: entries.Input{SchemaRevision: articlePT.CandidateID, ExpectedDraft: enEntry.DraftID, Locale: "en"},
	}); err != nil {
		t.Fatalf("publish en: %v", err)
	}

	frVals, _ := json.Marshal(map[string]any{fID["title"]: "Guide Ete", fID["slug"]: "guide-ete"})
	if _, err := entries.Write(ctx, scope, articlePT.ID, docID, "update", entries.Input{
		SchemaRevision: articlePT.CandidateID, OperationID: "b19-fr-create", Locale: "fr", ChangesJSON: string(frVals), ClearJSON: "[]",
	}); err != nil {
		t.Fatalf("write fr: %v", err)
	}
	frEntry, err := entries.Get(ctx, scope, articlePT.ID, docID, "fr")
	if err != nil {
		t.Fatalf("get fr: %v", err)
	}
	if err := entries.Publish(ctx, scope, articlePT.ID, docID, entries.PublicationInput{
		Input: entries.Input{SchemaRevision: articlePT.CandidateID, ExpectedDraft: frEntry.DraftID, Locale: "fr"},
	}); err != nil {
		t.Fatalf("publish fr: %v", err)
	}

	savedMenu, err := siteactions.SaveMenu(ctx, siteactions.SaveMenuInput{
		Key:      "main_fr",
		Name:     "Main FR",
		Location: "header",
		Items: []models.MenuItem{
			{Label: "Accueil", URL: "/"},
			{Label: "Guide Ete", URL: "/content/articles/guide-ete"},
		},
	})
	if err != nil {
		t.Fatalf("save menu: %v", err)
	}
	menus, err := siteactions.ListMenus(ctx)
	if err != nil || len(menus) != 1 {
		t.Fatalf("list menus: %v", err)
	}
	if err := siteactions.PublishMenu(ctx, savedMenu.ID, menus[0].Revision, "fr"); err != nil {
		t.Fatalf("publish fr menu: %v", err)
	}

	// Rename French slug to guide-ete-2027 and re-publish -> managed menu follows the new slug automatically.
	frEntry, _ = entries.Get(ctx, scope, articlePT.ID, docID, "fr")
	frRenameVals, _ := json.Marshal(map[string]any{fID["title"]: "Guide Ete 2027", fID["slug"]: "guide-ete-2027"})
	if _, err := entries.Write(ctx, scope, articlePT.ID, docID, "update", entries.Input{
		SchemaRevision: articlePT.CandidateID, ExpectedDraft: frEntry.DraftID, OperationID: "b19-fr-rename", Locale: "fr", ChangesJSON: string(frRenameVals), ClearJSON: "[]",
	}); err != nil {
		t.Fatalf("rename fr: %v", err)
	}
	frEntry, _ = entries.Get(ctx, scope, articlePT.ID, docID, "fr")
	if err := entries.Publish(ctx, scope, articlePT.ID, docID, entries.PublicationInput{
		Input:             entries.Input{SchemaRevision: articlePT.CandidateID, ExpectedDraft: frEntry.DraftID, Locale: "fr"},
		ExpectedPublished: frEntry.PublishedID,
	}); err != nil {
		t.Fatalf("republish fr: %v", err)
	}
	pubMenu, err := siteactions.PublishedMenu(ctx, "header", "fr")
	if err != nil || pubMenu == nil {
		t.Fatalf("published fr menu after rename: %v", err)
	}
	if len(pubMenu.Items) != 2 || pubMenu.Items[1].URL != "/content/articles/guide-ete-2027?locale=fr" {
		t.Fatalf("B19: expected managed menu link to follow renamed slug, got %+v", pubMenu.Items)
	}

	// Withdraw French translation -> managed link drops cleanly (no hidden title or English fallback).
	frEntry, _ = entries.Get(ctx, scope, articlePT.ID, docID, "fr")
	if err := entries.Unpublish(ctx, scope, articlePT.ID, docID, "keep_draft", entries.PublicationInput{
		Input:             entries.Input{SchemaRevision: articlePT.CandidateID, ExpectedDraft: frEntry.DraftID, Locale: "fr"},
		ExpectedPublished: frEntry.PublishedID,
	}); err != nil {
		t.Fatalf("unpublish fr: %v", err)
	}
	pubMenuAfterWithdraw, err := siteactions.PublishedMenu(ctx, "header", "fr")
	if err != nil || pubMenuAfterWithdraw == nil {
		t.Fatalf("published fr menu after withdraw: %v", err)
	}
	if len(pubMenuAfterWithdraw.Items) != 1 || pubMenuAfterWithdraw.Items[0].URL != "/" {
		t.Fatalf("B19: expected withdrawn French translation link dropped from menu, got %+v", pubMenuAfterWithdraw.Items)
	}
}

func TestTaxonomiesB21B22B23B24BranchesMovesMergeAndDescendantPublicArchive(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	fullScope := models.FullAccess(admin.ID)

	vocab, err := taxonomies.CreateVocabulary(ctx, fullScope, taxonomies.VocabularyInput{
		Key: "topics", Singular: "Topic", Plural: "Topics", MaxDepth: 4,
	})
	if err != nil {
		t.Fatalf("create vocabulary: %v", err)
	}

	// B21: Same display name & slug in two separate branches succeed; duplicate in same branch fails.
	north, err := taxonomies.CreateTerm(ctx, fullScope, vocab.ID, taxonomies.TermInput{Name: "North", Slug: "north"})
	if err != nil {
		t.Fatalf("create north: %v", err)
	}
	south, err := taxonomies.CreateTerm(ctx, fullScope, vocab.ID, taxonomies.TermInput{Name: "South", Slug: "south"})
	if err != nil {
		t.Fatalf("create south: %v", err)
	}
	northCoast, err := taxonomies.CreateTerm(ctx, fullScope, vocab.ID, taxonomies.TermInput{Name: "Coast", Slug: "coast", ParentID: north.ID})
	if err != nil {
		t.Fatalf("create north/coast: %v", err)
	}
	southCoast, err := taxonomies.CreateTerm(ctx, fullScope, vocab.ID, taxonomies.TermInput{Name: "Coast", Slug: "coast", ParentID: south.ID})
	if err != nil {
		t.Fatalf("create south/coast: %v", err)
	}
	if northCoast.ID == southCoast.ID {
		t.Fatalf("B21: expected distinct identities for Coast in North vs South")
	}
	if _, err := taxonomies.CreateTerm(ctx, fullScope, vocab.ID, taxonomies.TermInput{Name: "Coast Dup", Slug: "COAST", ParentID: north.ID}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("B21: expected duplicate normalized path in same branch to fail with ErrConflict, got %v", err)
	}

	// B22: Move parent under its descendant -> reject cycle; preview valid move shows every changed descendant path.
	harbor, err := taxonomies.CreateTerm(ctx, fullScope, vocab.ID, taxonomies.TermInput{Name: "Harbor", Slug: "harbor", ParentID: northCoast.ID})
	if err != nil {
		t.Fatalf("create harbor: %v", err)
	}
	if _, err := taxonomies.PreviewTermMove(ctx, fullScope, vocab.ID, north.ID, harbor.ID); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("B22: expected cycle move preview rejected, got %v", err)
	}
	if err := taxonomies.MoveTerm(ctx, fullScope, vocab.ID, north.ID, harbor.ID); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("B22: expected cycle move rejected, got %v", err)
	}

	east, err := taxonomies.CreateTerm(ctx, fullScope, vocab.ID, taxonomies.TermInput{Name: "East", Slug: "east"})
	if err != nil {
		t.Fatalf("create east: %v", err)
	}
	preview, err := taxonomies.PreviewTermMove(ctx, fullScope, vocab.ID, northCoast.ID, east.ID)
	if err != nil {
		t.Fatalf("B22 preview valid move: %v", err)
	}
	if len(preview.Terms) != 2 || preview.Terms[0].NewBreadcrumb != "East / Coast" || preview.Terms[1].NewBreadcrumb != "East / Coast / Harbor" {
		t.Fatalf("B22: expected descendant breadcrumbs previewed, got %+v", preview.Terms)
	}
	if err := taxonomies.MoveTerm(ctx, fullScope, vocab.ID, northCoast.ID, east.ID); err != nil {
		t.Fatalf("B22 valid move failed: %v", err)
	}

	// Prepare two content types for B23 (authorization stop on merge) and B24 (descendant-inclusive public archive).
	articlePT := createAndActivateType(t, auth, "Story", "Stories", "stories", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	artF := map[string]string{}
	for _, f := range articlePT.Fields {
		artF[f.Key] = f.ID
	}
	secretPT := createAndActivateType(t, auth, "Briefing", "Briefings", "briefings", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	secF := map[string]string{}
	for _, f := range secretPT.Fields {
		secF[f.Key] = f.ID
	}

	// Publish one story assigned to BOTH east (parent) and northCoast (now child under east), plus one unpublished draft story.
	s1Vals, _ := json.Marshal(map[string]any{artF["title"]: "Coastal Report", artF["slug"]: "coastal-report"})
	story1ID, err := entries.Write(ctx, fullScope, articlePT.ID, "", "create", entries.Input{
		SchemaRevision: articlePT.CandidateID, OperationID: "b24-s1", ChangesJSON: string(s1Vals), ClearJSON: "[]",
	})
	if err != nil {
		t.Fatalf("create story1: %v", err)
	}
	story1, _ := entries.Get(ctx, fullScope, articlePT.ID, story1ID, "")
	if err := entries.Publish(ctx, fullScope, articlePT.ID, story1ID, entries.PublicationInput{
		Input: entries.Input{SchemaRevision: articlePT.CandidateID, ExpectedDraft: story1.DraftID},
	}); err != nil {
		t.Fatalf("publish story1: %v", err)
	}
	story1, _ = entries.Get(ctx, fullScope, articlePT.ID, story1ID, "")
	if err := taxonomies.AssignTerms(ctx, fullScope, articlePT.ID, story1ID, taxonomies.AssignmentInput{
		RevisionID:    story1.PublishedID,
		TermIDs:       []string{east.ID, northCoast.ID},
		PrimaryTermID: northCoast.ID,
	}); err != nil {
		t.Fatalf("assign parent+child terms to story1: %v", err)
	}

	// Create a private draft story (never published).
	draftVals, _ := json.Marshal(map[string]any{artF["title"]: "Private Draft Story", artF["slug"]: "private-draft"})
	if _, err := entries.Write(ctx, fullScope, articlePT.ID, "", "create", entries.Input{
		SchemaRevision: articlePT.CandidateID, OperationID: "b24-draft", ChangesJSON: string(draftVals), ClearJSON: "[]",
	}); err != nil {
		t.Fatalf("create draft story: %v", err)
	}

	// B24: Public archive on parent (east) counts story1 ONCE (descendant-inclusive) and excludes private draft.
	archive, err := taxonomies.PublicArchive(ctx, "topics", east.ID, "", 1)
	if err != nil {
		t.Fatalf("B24 PublicArchive: %v", err)
	}
	if archive.Count != 1 || len(archive.Items) != 1 || archive.Items[0].DocumentID != story1ID {
		t.Fatalf("B24: expected descendant-inclusive public count 1 (story1 only), got count=%d items=%+v", archive.Count, archive.Items)
	}
	// Also verify HTTP archive endpoint renders cleanly without the private draft.
	client.Get("/archive/topics/" + east.ID).AssertOK().AssertSee("Coastal Report").AssertDontSee("Private Draft Story")

	// B23: Assign northCoast to a published briefing as well; unauthorized scoped user cannot merge northCoast into southCoast.
	secVals, _ := json.Marshal(map[string]any{secF["title"]: "Restricted Briefing"})
	briefID, err := entries.Write(ctx, fullScope, secretPT.ID, "", "create", entries.Input{
		SchemaRevision: secretPT.CandidateID, OperationID: "b23-sec", ChangesJSON: string(secVals), ClearJSON: "[]",
	})
	if err != nil {
		t.Fatalf("create briefing: %v", err)
	}
	brief, _ := entries.Get(ctx, fullScope, secretPT.ID, briefID, "")
	if err := entries.Publish(ctx, fullScope, secretPT.ID, briefID, entries.PublicationInput{
		Input: entries.Input{SchemaRevision: secretPT.CandidateID, ExpectedDraft: brief.DraftID},
	}); err != nil {
		t.Fatalf("publish briefing: %v", err)
	}
	brief, _ = entries.Get(ctx, fullScope, secretPT.ID, briefID, "")
	if err := taxonomies.AssignTerms(ctx, fullScope, secretPT.ID, briefID, taxonomies.AssignmentInput{
		RevisionID:    brief.PublishedID,
		TermIDs:       []string{northCoast.ID},
		PrimaryTermID: northCoast.ID,
	}); err != nil {
		t.Fatalf("assign term to briefing: %v", err)
	}

	// Restricted scope can only access "stories", NOT "briefings" -> MergeTerm MUST stop with ErrForbidden!
	restrictedScope := models.AccessScope{
		Actor:             "limited-editor",
		CanPublishContent: true,
		AllowedTypes:      map[string]bool{"stories": true},
	}
	if _, err := taxonomies.MergeTerm(ctx, restrictedScope, vocab.ID, northCoast.ID, east.ID); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("B23: expected unauthorized affected briefing to stop merge with ErrForbidden, got %v", err)
	}
	// Verify northCoast still exists after blocked merge.
	client.AssertDatabaseHas("taxonomy_terms", db.Values{"id": northCoast.ID})

	// Full admin merges northCoast (which is primary on story1, where east is ALSO assigned) into east via HTTP endpoint!
	auth.WithoutRedirects().Post("/dashboard/taxonomies/"+vocab.ID+"/terms/"+northCoast.ID+"/merge", url.Values{
		"targetId": {east.ID},
	}).AssertStatus(303)

	// Verify northCoast is gone, harbor was re-parented under east, story1 has exactly ONE edge (east) marked primary, and briefing now points to east!
	client.AssertDatabaseMissing("taxonomy_terms", db.Values{"id": northCoast.ID})
	client.AssertDatabaseHas("taxonomy_terms", db.Values{"id": harbor.ID, "parent_id": east.ID})
	type assignRow struct {
		TermID    string `db:"term_id"`
		IsPrimary bool   `db:"is_primary"`
	}
	storyEdges, err := db.Table("term_assignments").WhereEq("revision_id", story1.PublishedID).Get[assignRow](ctx)
	if err != nil {
		t.Fatalf("query story1 edges: %v", err)
	}
	if len(storyEdges) != 1 || storyEdges[0].TermID != east.ID || !storyEdges[0].IsPrimary {
		t.Fatalf("B23: expected single edge on story1 pointing to east with is_primary=true, got %+v", storyEdges)
	}
	briefEdges, err := db.Table("term_assignments").WhereEq("revision_id", brief.PublishedID).Get[assignRow](ctx)
	if err != nil {
		t.Fatalf("query briefing edges: %v", err)
	}
	if len(briefEdges) != 1 || briefEdges[0].TermID != east.ID || !briefEdges[0].IsPrimary {
		t.Fatalf("B23: expected briefing edge migrated to east with is_primary=true, got %+v", briefEdges)
	}
}
