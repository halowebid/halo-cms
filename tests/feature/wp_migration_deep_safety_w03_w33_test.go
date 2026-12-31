package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/models"
)

func TestWordPressMigrationDeepSafetyW03W13W17W25W31W33(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)

	// 1. W13: Reject XXE DOCTYPE and escaping archive/file paths cleanly without touching other sites.
	xxe := []byte(`<?xml version="1.0"?><!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><rss><channel><item><title>&xxe;</title></item></channel></rss>`)
	if _, err := wpmigrations.ParseSource(xxe); err == nil {
		t.Fatalf("W13: expected XXE WXR to be rejected")
	}
	escapingJSON := []byte(`{
		"installation": "https://evil.example.test",
		"media_manifest": {"attachments": [{"id": 1, "path": "../../etc/passwd", "present": true}]},
		"sites": [{"blog_id": 1, "prefix": "wp_", "timezone": "UTC", "posts": []}]
	}`)
	if _, err := wpmigrations.ParseSource(escapingJSON); err == nil {
		t.Fatalf("W13: expected escaping archive path ../../etc/passwd to be rejected")
	}
	absPathJSON := []byte(`{
		"installation": "https://evil.example.test",
		"sites": [{"blog_id": 1, "prefix": "wp_", "timezone": "UTC", "posts": [
			{"id": "1", "type": "attachment", "status": "inherit", "title": "Leak", "attachment_url": "/etc/shadow"}
		]}]
	}`)
	if _, err := wpmigrations.ParseSource(absPathJSON); err == nil {
		t.Fatalf("W13: expected absolute attachment path /etc/shadow to be rejected")
	}

	// Create target Property type with rooms repeater, notes text, and body richtext.
	propPT := createAndActivateType(t, auth, "Property", "Properties", "properties", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
		{Key: "notes", Label: "Notes", Kind: "text"},
		{Key: "body", Label: "Body", Kind: "richtext"},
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
	notesID := propPT.Fields[2].ID
	bodyID := propPT.Fields[3].ID
	roomsID := propPT.Fields[4].ID

	// 2. W03 & W17: Custom table join with:
	// - Property 100: 3 ordered rooms (keys room-1, room-2, room-3) -> must produce 1 document & 3 rooms (never Cartesian!)
	// - Property 200: duplicate child key "dup-room" + missing child key -> blocked on 200 without blocking 100 or 300!
	// - Property 300: reuses same child key "room-1" under a different property -> succeeds cleanly!
	// - Orphan row belonging to non-existent post 999 -> reported in JoinEvidence.Orphans = 1!
	// Also W25: valid multibyte UTF-8 PHP serialized string ("Halo 世界!" = 12 bytes) on 100,
	// malformed serialized length on 400, and PHP object payload on 500 (neither echoes raw payload!).
	// Also W33: _elementor_data builder metadata on 300 flagged for editorial review.
	joinSnap := []byte(`{
		"installation": "https://estates.example.test",
		"sites": [{
			"blog_id": 1,
			"prefix": "wp_",
			"timezone": "UTC",
			"custom_tables": {
				"wp_property_rooms": [
					{"post_id": "100", "key": "room-1", "room_name": "Master Suite"},
					{"post_id": "100", "key": "room-2", "room_name": "Garden Room"},
					{"post_id": "100", "key": "room-3", "room_name": "Loft"},
					{"post_id": "200", "key": "dup-room", "room_name": "First"},
					{"post_id": "200", "key": "dup-room", "room_name": "Duplicate"},
					{"post_id": "200", "room_name": "Missing Key"},
					{"post_id": "300", "key": "room-1", "room_name": "Reused Key OK"},
					{"post_id": "999", "key": "orphan-1", "room_name": "Orphan Room"}
				]
			},
			"posts": [
				{
					"id": "100", "type": "property", "status": "publish", "slug": "villa-one", "title": "Villa One",
					"meta": {"notes_ser": "s:12:\"Halo 世界!\";"},
					"terms": {"amenity": ["pool", "spa"]}
				},
				{
					"id": "200", "type": "property", "status": "publish", "slug": "villa-ambiguous", "title": "Villa Ambiguous"
				},
				{
					"id": "300", "type": "property", "status": "publish", "slug": "villa-three", "title": "Villa Three",
					"content": "<p>Classic lead paragraph.</p><!-- wp:paragraph --><p>Block paragraph.</p><!-- /wp:paragraph -->",
					"meta": {"_elementor_data": "[{\"elType\":\"section\"}]"}
				},
				{
					"id": "400", "type": "property", "status": "publish", "slug": "villa-malformed", "title": "Villa Malformed",
					"meta": {"notes_ser": "s:99:\"SECRET_TRUNCATED_PAYLOAD\";"}
				},
				{
					"id": "500", "type": "property", "status": "publish", "slug": "villa-object", "title": "Villa Object",
					"meta": {"notes_ser": "O:8:\"EvilCorp\":1:{s:3:\"cmd\";s:9:\"SECRET_OS\";}"}
				}
			]
		}]
	}`)

	site, err := wpmigrations.CreateSite(ctx, "Estates Deep Safety", scope.Actor, joinSnap)
	if err != nil {
		t.Fatalf("create site: %v", err)
	}
	mapping := wpmigrations.MigrationMapping{
		Types: []wpmigrations.TypeMappingRule{{
			SourcePostType:  "property",
			TargetTypeID:    propPT.ID,
			IncludeStatuses: []string{"publish"},
			Fields: []wpmigrations.FieldMappingRule{
				{SourcePath: "post.title", DestinationFieldID: titleID, Transform: "copy"},
				{SourcePath: "post.slug", DestinationFieldID: slugID, Transform: "slugify"},
				{SourcePath: "meta.notes_ser", DestinationFieldID: notesID, Transform: "copy"},
				{SourcePath: "post.content", DestinationFieldID: bodyID, Transform: "gutenberg_to_lexical"},
				{SourcePath: "table.wp_property_rooms", DestinationFieldID: roomsID, Transform: "custom_table_join", TableName: "wp_property_rooms", JoinColumn: "post_id"},
			},
		}},
	}
	if err := wpmigrations.SaveMapping(ctx, site.ID, mapping); err != nil {
		t.Fatalf("save mapping: %v", err)
	}
	report, err := wpmigrations.RunDryPreview(ctx, site.ID, scope.Actor)
	if err != nil {
		t.Fatalf("dry preview: %v", err)
	}

	// Verify W03/W17 JoinEvidence.
	if len(report.Joins) != 1 {
		t.Fatalf("expected 1 join evidence entry, got %d", len(report.Joins))
	}
	je := report.Joins[0]
	if je.RootsBefore != 5 || je.RootsAfter != 5 || je.Orphans != 1 || je.Duplicates != 1 || je.MaxChildren != 3 {
		t.Fatalf("unexpected W03/W17 join evidence: %+v", je)
	}

	recByID := map[string]wpmigrations.PreviewRecord{}
	for _, rec := range report.Records {
		recByID[rec.SourceID] = rec
	}
	// 100 and 300 are valid creates; 200 (ambiguous join), 400 (malformed ser), 500 (PHP object) are errors!
	if recByID["100"].Action != "create" || recByID["300"].Action != "create" {
		t.Fatalf("expected 100 and 300 to succeed without being blocked by 200/400/500: 100=%+v 300=%+v", recByID["100"], recByID["300"])
	}
	if recByID["200"].Action != "error" || recByID["400"].Action != "error" || recByID["500"].Action != "error" {
		t.Fatalf("expected 200/400/500 to be blocked: 200=%+v 400=%+v 500=%+v", recByID["200"], recByID["400"], recByID["500"])
	}
	// W25: Verify diagnostics for 400 and 500 report source path WITHOUT leaking raw secret payloads!
	diag400 := strings.Join(recByID["400"].Diagnostics, " | ")
	diag500 := strings.Join(recByID["500"].Diagnostics, " | ")
	if !strings.Contains(diag400, "meta.notes_ser") || strings.Contains(diag400, "SECRET_TRUNCATED_PAYLOAD") {
		t.Fatalf("W25 violation on 400 diagnostics: %s", diag400)
	}
	if !strings.Contains(diag500, "meta.notes_ser") || strings.Contains(diag500, "SECRET_OS") || strings.Contains(diag500, "EvilCorp") {
		t.Fatalf("W25 violation on 500 diagnostics: %s", diag500)
	}
	// W33: Verify page-builder metadata diagnostic on 300.
	diag300 := strings.Join(recByID["300"].Diagnostics, " | ")
	if !strings.Contains(diag300, "_elementor_data") {
		t.Fatalf("W33: expected _elementor_data review diagnostic on 300, got: %s", diag300)
	}

	// Execute valid subset (100 & 300) and verify exact stored values (UTF-8 multibyte string & 3 rooms without Cartesian duplication!).
	auth.Post("/dashboard/migrations/wordpress/"+site.ID+"/run", url.Values{"planId": {report.PlanID}})
	list, _, err := entries.List(ctx, scope, propPT.ID, "", "", 1)
	if err != nil {
		t.Fatalf("list imported properties: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 imported properties (100 and 300), got %d", len(list))
	}
	for _, item := range list {
		detail, err := entries.Get(ctx, scope, propPT.ID, item.ID, "")
		if err != nil {
			t.Fatalf("get property: %v", err)
		}
		var title string
		_ = json.Unmarshal(detail.Values[titleID], &title)
		if title == "Villa One" {
			var notes string
			_ = json.Unmarshal(detail.Values[notesID], &notes)
			if notes != "Halo 世界!" {
				t.Fatalf("W25: expected decoded multibyte UTF-8 string 'Halo 世界!', got %q", notes)
			}
			var rooms []map[string]any
			_ = json.Unmarshal(detail.Values[roomsID], &rooms)
			if len(rooms) != 3 {
				t.Fatalf("W17: expected exactly 3 rooms (never Cartesian), got %d", len(rooms))
			}
		}
	}

	// 3. W31: Import pending, future, private, and trashed posts — verify zero implicit publication and anonymous inaccessibility!
	visSnap := []byte(`{
		"installation": "https://vis.example.test",
		"sites": [{
			"blog_id": 1,
			"prefix": "wp_",
			"timezone": "UTC",
			"posts": [
				{"id": "1", "type": "property", "status": "pending", "slug": "pending-house", "title": "Pending House"},
				{"id": "2", "type": "property", "status": "future", "slug": "future-house", "title": "Future House"},
				{"id": "3", "type": "property", "status": "private", "slug": "private-house", "title": "Private House"},
				{"id": "4", "type": "property", "status": "trash", "slug": "trashed-house", "title": "Trashed House"}
			]
		}]
	}`)
	visSite, err := wpmigrations.CreateSite(ctx, "Visibility States", scope.Actor, visSnap)
	if err != nil {
		t.Fatalf("create vis site: %v", err)
	}
	visMapping := wpmigrations.MigrationMapping{
		Types: []wpmigrations.TypeMappingRule{{
			SourcePostType:  "property",
			TargetTypeID:    propPT.ID,
			IncludeStatuses: []string{"pending", "future", "private", "trash"},
			Fields: []wpmigrations.FieldMappingRule{
				{SourcePath: "post.title", DestinationFieldID: titleID, Transform: "copy"},
				{SourcePath: "post.slug", DestinationFieldID: slugID, Transform: "slugify"},
			},
		}},
	}
	if err := wpmigrations.SaveMapping(ctx, visSite.ID, visMapping); err != nil {
		t.Fatalf("save vis mapping: %v", err)
	}
	visReport, err := wpmigrations.RunDryPreview(ctx, visSite.ID, scope.Actor)
	if err != nil {
		t.Fatalf("vis dry preview: %v", err)
	}
	auth.Post("/dashboard/migrations/wordpress/"+visSite.ID+"/run", url.Values{"planId": {visReport.PlanID}})

	// Check anonymous delivery REST API: none of the imported drafts (including pending/future/private/trash) may be publicly visible!
	anon := client.NewBrowser()
	restRes := anon.Get("/api/v2/content/properties")
	for _, forbiddenTitle := range []string{"Pending House", "Future House", "Private House", "Trashed House"} {
		if strings.Contains(restRes.Body, forbiddenTitle) {
			t.Fatalf("W31: unpublished/restricted post %q leaked to anonymous delivery API: %s", forbiddenTitle, restRes.Body)
		}
	}
	// Check sitemap: none of the unpublished slugs may appear!
	sitemapRes := anon.Get("/sitemap.xml")
	for _, forbiddenSlug := range []string{"pending-house", "future-house", "private-house", "trashed-house"} {
		if strings.Contains(sitemapRes.Body, forbiddenSlug) {
			t.Fatalf("W31: unpublished/restricted slug %q leaked into sitemap.xml", forbiddenSlug)
		}
	}
}
