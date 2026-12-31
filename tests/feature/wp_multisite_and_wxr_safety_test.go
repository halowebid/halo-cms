package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
)

func TestWordPressMultisiteOverlappingIDsAndWXRCoverageSafetyW01W02(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)

	// Target CMS post type with a repeater for ACF/table mapping tests.
	propPT := createAndActivateType(t, auth, "Property", "Properties", "properties", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
		{
			Key:   "rooms",
			Label: "Rooms",
			Kind:  "repeater",
			Fields: []models.Field{
				{Key: "room_name", Label: "Room Name", Kind: "text"},
			},
		},
	})
	titleID := propPT.Fields[0].ID
	slugID := propPT.Fields[1].ID
	roomsID := propPT.Fields[2].ID

	// Record initial staff count to prove shared WordPress authors never duplicate staff accounts (W01).
	usersBefore, err := model.Query[models.User]().Get(ctx)
	if err != nil {
		t.Fatalf("list users before: %v", err)
	}

	// 1. W01: Two WordPress installations (custom table prefixes + Multisite blog IDs) with overlapping post ID "42"!
	siteAJSON := []byte(`{
		"installation": "https://north.example.test",
		"sites": [{
			"blog_id": 2,
			"prefix": "wp_north_",
			"timezone": "UTC",
			"posts": [
				{"id": "42", "type": "property", "status": "publish", "slug": "north-villa", "title": "North Villa (ID 42)", "author": "admin@example.com"},
				{"id": "43", "type": "property", "status": "publish", "slug": "north-loft", "title": "North Loft (ID 43)", "author": "admin@example.com"}
			]
		}]
	}`)
	siteBJSON := []byte(`{
		"installation": "https://south.example.test",
		"sites": [{
			"blog_id": 3,
			"prefix": "custom_south_",
			"timezone": "UTC",
			"posts": [
				{"id": "42", "type": "property", "status": "publish", "slug": "south-villa", "title": "South Villa (ID 42)", "author": "admin@example.com"}
			]
		}]
	}`)

	siteA, err := wpmigrations.CreateSite(ctx, "North Multisite Blog 2", scope.Actor, siteAJSON)
	if err != nil {
		t.Fatalf("create site A: %v", err)
	}
	siteB, err := wpmigrations.CreateSite(ctx, "South Custom Prefix Blog 3", scope.Actor, siteBJSON)
	if err != nil {
		t.Fatalf("create site B: %v", err)
	}

	detailA, err := wpmigrations.GetSiteDetail(ctx, siteA.ID)
	if err != nil {
		t.Fatalf("detail A: %v", err)
	}
	detailB, err := wpmigrations.GetSiteDetail(ctx, siteB.ID)
	if err != nil {
		t.Fatalf("detail B: %v", err)
	}
	if detailA.Inventory.TotalPosts != 2 || detailA.Inventory.Prefix != "wp_north_" {
		t.Fatalf("unexpected site A inventory: total=%d prefix=%q", detailA.Inventory.TotalPosts, detailA.Inventory.Prefix)
	}
	if detailB.Inventory.TotalPosts != 1 || detailB.Inventory.Prefix != "custom_south_" {
		t.Fatalf("unexpected site B inventory: total=%d prefix=%q", detailB.Inventory.TotalPosts, detailB.Inventory.Prefix)
	}

	propMapping := wpmigrations.MigrationMapping{
		Types: []wpmigrations.TypeMappingRule{
			{
				SourcePostType:  "property",
				TargetTypeID:    propPT.ID,
				IncludeStatuses: []string{"publish"},
				Fields: []wpmigrations.FieldMappingRule{
					{SourcePath: "post.title", DestinationFieldID: titleID, Transform: "copy"},
					{SourcePath: "post.slug", DestinationFieldID: slugID, Transform: "slugify"},
				},
			},
		},
	}
	if err := wpmigrations.SaveMapping(ctx, siteA.ID, propMapping); err != nil {
		t.Fatalf("save mapping A: %v", err)
	}
	if err := wpmigrations.SaveMapping(ctx, siteB.ID, propMapping); err != nil {
		t.Fatalf("save mapping B: %v", err)
	}
	prevA, err := wpmigrations.RunDryPreview(ctx, siteA.ID, scope.Actor)
	if err != nil {
		t.Fatalf("preview site A: %v", err)
	}
	auth.Post("/dashboard/migrations/wordpress/"+siteA.ID+"/run", url.Values{
		"planId": {prevA.PlanID},
	}).AssertRedirect("/dashboard/migrations/wordpress/" + siteA.ID)

	prevB, err := wpmigrations.RunDryPreview(ctx, siteB.ID, scope.Actor)
	if err != nil {
		t.Fatalf("preview site B: %v", err)
	}
	auth.Post("/dashboard/migrations/wordpress/"+siteB.ID+"/run", url.Values{
		"planId": {prevB.PlanID},
	}).AssertRedirect("/dashboard/migrations/wordpress/" + siteB.ID)

	// Equal source post ID "42" across Site A and Site B must produce distinct CMS documents (3 total!).
	imported, _, err := entries.List(ctx, scope, propPT.ID, "", "", 1)
	if err != nil {
		t.Fatalf("list imported properties: %v", err)
	}
	if len(imported) != 3 {
		t.Fatalf("expected 3 distinct imported documents (overlapping post ID 42 kept separate), got %d", len(imported))
	}
	rawImported, _ := json.Marshal(imported)
	if !strings.Contains(string(rawImported), "North Villa (ID 42)") || !strings.Contains(string(rawImported), "South Villa (ID 42)") {
		t.Fatalf("overlapping post ID 42 overwrote sibling site record: %s", string(rawImported))
	}

	// Shared author email did not duplicate staff accounts.
	usersAfter, _ := model.Query[models.User]().Get(ctx)
	if len(usersAfter) != len(usersBefore) {
		t.Fatalf("migration duplicated staff accounts: before=%d after=%d", len(usersBefore), len(usersAfter))
	}

	// 2. W02: Inspect WXR export without uploads or ACF definitions -> shows missing coverage warnings,
	//    blocks mappings requiring absent custom tables or absent ACF definitions, and allows explicit exclusions!
	wxrWithoutUploadsOrACF := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:wp="http://wordpress.org/export/1.2/" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel>
  <title>WXR Minimal Site</title>
  <link>https://wxr.example.test</link>
  <item>
    <title>WXR Property One</title>
    <wp:post_id>901</wp:post_id>
    <wp:post_type>property</wp:post_type>
    <wp:status>publish</wp:status>
    <wp:post_name>wxr-property-one</wp:post_name>
    <wp:postmeta><wp:meta_key>rooms</wp:meta_key><wp:meta_value>2</wp:meta_value></wp:postmeta>
  </item>
  <item>
    <title>Ignored Draft Note</title>
    <wp:post_id>902</wp:post_id>
    <wp:post_type>legacy_note</wp:post_type>
    <wp:status>publish</wp:status>
    <wp:post_name>ignored-note</wp:post_name>
  </item>
</channel>
</rss>`)

	wxrSite, err := wpmigrations.CreateSite(ctx, "WXR Minimal Import", scope.Actor, wxrWithoutUploadsOrACF)
	if err != nil {
		t.Fatalf("create WXR site: %v", err)
	}
	wxrDetail, err := wpmigrations.GetSiteDetail(ctx, wxrSite.ID)
	if err != nil {
		t.Fatalf("get WXR detail: %v", err)
	}
	joinedWarnings := strings.Join(wxrDetail.Inventory.Warnings, " | ")
	if !strings.Contains(joinedWarnings, "media coverage is missing") || !strings.Contains(joinedWarnings, "no ACF field definitions") {
		t.Fatalf("expected WXR missing upload and ACF coverage warnings, got: %v", wxrDetail.Inventory.Warnings)
	}

	// Mapping requiring an absent custom table MUST be blocked!
	absentTableMapping := wpmigrations.MigrationMapping{
		Types: []wpmigrations.TypeMappingRule{{
			SourcePostType:  "property",
			TargetTypeID:    propPT.ID,
			IncludeStatuses: []string{"publish"},
			Fields: []wpmigrations.FieldMappingRule{
				{SourcePath: "post.title", DestinationFieldID: titleID, Transform: "copy"},
				{SourcePath: "table.wp_missing_rooms", DestinationFieldID: roomsID, Transform: "custom_table_join", TableName: "wp_missing_rooms", JoinColumn: "post_id"},
			},
		}},
	}
	if err := wpmigrations.SaveMapping(ctx, wxrSite.ID, absentTableMapping); err == nil {
		t.Fatalf("expected mapping requiring absent custom table to be blocked")
	}

	// Mapping requiring absent ACF definitions on WXR MUST be blocked!
	absentACFMapping := wpmigrations.MigrationMapping{
		Types: []wpmigrations.TypeMappingRule{{
			SourcePostType:  "property",
			TargetTypeID:    propPT.ID,
			IncludeStatuses: []string{"publish"},
			Fields: []wpmigrations.FieldMappingRule{
				{SourcePath: "post.title", DestinationFieldID: titleID, Transform: "copy"},
				{SourcePath: "meta.rooms", DestinationFieldID: roomsID, Transform: "acf_repeater"},
			},
		}},
	}
	if err := wpmigrations.SaveMapping(ctx, wxrSite.ID, absentACFMapping); err == nil {
		t.Fatalf("expected mapping requiring absent ACF definitions on WXR to be blocked")
	}

	// Explicit exclusion of legacy_note (TargetTypeID: "") and unmapped rooms succeeds cleanly!
	cleanWXRMapping := wpmigrations.MigrationMapping{
		Types: []wpmigrations.TypeMappingRule{
			{
				SourcePostType:  "property",
				TargetTypeID:    propPT.ID,
				IncludeStatuses: []string{"publish"},
				Fields: []wpmigrations.FieldMappingRule{
					{SourcePath: "post.title", DestinationFieldID: titleID, Transform: "copy"},
					{SourcePath: "post.slug", DestinationFieldID: slugID, Transform: "slugify"},
				},
			},
			{
				SourcePostType: "legacy_note",
				TargetTypeID:   "", // Explicitly excluded.
			},
		},
	}
	if err := wpmigrations.SaveMapping(ctx, wxrSite.ID, cleanWXRMapping); err != nil {
		t.Fatalf("expected WXR mapping with explicit exclusions to succeed: %v", err)
	}
}
