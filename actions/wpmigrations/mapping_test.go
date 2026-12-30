package wpmigrations

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestAutoMatchAndPreviewWorkedPropertyMigration(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "wordpress", "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := ParseSource(data)
	if err != nil {
		t.Fatal(err)
	}
	media, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "wordpress", "media.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(media, &snap.MediaManifest); err != nil {
		t.Fatal(err)
	}
	inv := BuildInventory(snap)

	propertyType := models.PostType{
		ID:            "typeProp0000000000001",
		Key:           "properties",
		Label:         "Property",
		Plural:        "Properties",
		ActiveID:      "revProp00000000000001",
		Locales:       []string{"en", "fr"},
		DefaultLocale: "en",
		Fields: []models.Field{
			{ID: "f_title", Key: "title", Label: "Title", Kind: "text", Required: true},
			{ID: "f_slug", Key: "slug", Label: "Slug", Kind: "slug", Required: true},
			{ID: "f_price", Key: "price", Label: "Price", Kind: "decimal"},
			{ID: "f_avail", Key: "available", Label: "Available", Kind: "boolean"},
			{ID: "f_rooms", Key: "rooms", Label: "Rooms", Kind: "repeater", Fields: []models.Field{
				{ID: "sf_name", Key: "name", Label: "Room name", Kind: "text"},
			}},
			{ID: "f_viewings", Key: "viewings", Label: "Viewings", Kind: "repeater", Fields: []models.Field{
				{ID: "sf_key", Key: "key", Label: "Key", Kind: "text"},
			}},
			{ID: "f_related", Key: "related_properties", Label: "Related", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "properties", Cardinality: "many"}},
		},
	}

	mapping := AutoMatchMapping(inv, []models.PostType{propertyType})
	if len(mapping.Types) != 1 || mapping.Types[0].TargetTypeID != propertyType.ID {
		t.Fatalf("expected auto-matched property type, got %+v", mapping)
	}

	report := PreviewMapping(snap, mapping, map[string]models.PostType{propertyType.ID: propertyType}, nil, nil)
	if report.TotalRecords != 4 || report.CreatedCount != 4 || report.ErrorCount != 0 {
		t.Fatalf("unexpected dry-run report: %+v", report)
	}

	if len(report.Joins) != 1 {
		t.Fatalf("expected one viewing join, got %+v", report.Joins)
	}
	join := report.Joins[0]
	if join.RootsBefore != 4 || join.RootsAfter != 4 || join.Unmatched != 3 || join.MaxChildren != 2 || join.Orphans != 0 || join.Duplicates != 0 {
		t.Fatalf("unexpected join evidence: %+v", join)
	}
	orphanSnap := snap
	orphanSnap.CustomTables = maps.Clone(snap.CustomTables)
	orphan := maps.Clone(snap.CustomTables["news_7_viewings"][0])
	orphan["property_id"] = 91
	orphanSnap.CustomTables["news_7_viewings"] = append(slices.Clone(snap.CustomTables["news_7_viewings"]), orphan)
	orphanReport := PreviewMapping(orphanSnap, mapping, map[string]models.PostType{propertyType.ID: propertyType}, nil, nil)
	if orphanReport.TotalRecords != 4 || orphanReport.Joins[0].Orphans != 1 || orphanReport.Joins[0].Duplicates != 0 {
		t.Fatalf("orphan or duplicate missing: %+v", orphanReport)
	}

	// Verify exact transformation of worked property 421:
	// price="125000.50", available=false (not skipped!), 2 ACF rooms, 2 joined viewings, 2 related_properties.
	post421 := snap.Posts[0]
	transformed := transformPost(snap, post421, mapping.Types[0], propertyType, nil)
	if transformed.FatalError {
		t.Fatalf("unexpected fatal error: %+v", transformed.Diagnostics)
	}
	var avail bool
	if err := json.Unmarshal(transformed.Values["f_avail"], &avail); err != nil || avail != false {
		t.Fatalf("expected available=false preserved, got %s", string(transformed.Values["f_avail"]))
	}
	var price string
	if err := json.Unmarshal(transformed.Values["f_price"], &price); err != nil || price != "125000.5" && price != "125000.50" {
		t.Fatalf("expected exact decimal price, got %s", string(transformed.Values["f_price"]))
	}
	var rooms []mappedRepeaterRow
	if err := json.Unmarshal(transformed.Values["f_rooms"], &rooms); err != nil || len(rooms) != 2 {
		t.Fatalf("expected 2 ACF repeater rooms, got %s", string(transformed.Values["f_rooms"]))
	}
	var viewings []mappedRepeaterRow
	if err := json.Unmarshal(transformed.Values["f_viewings"], &viewings); err != nil || len(viewings) != 2 {
		t.Fatalf("expected 2 joined custom-table viewings, got %s", string(transformed.Values["f_viewings"]))
	}
	rows := snap.CustomTables["news_7_viewings"]
	rows[0], rows[1] = rows[1], rows[0]
	rows[1]["starts_at"] = "2027-03-07T15:00:00+06:00"
	ordered := transformPost(snap, post421, mapping.Types[0], propertyType, nil)
	if string(ordered.Values["f_viewings"]) != string(transformed.Values["f_viewings"]) {
		t.Fatal("viewings changed after source reorder and equivalent time offset")
	}
	rows[1]["starts_at"] = rows[0]["starts_at"]
	tied := transformPost(snap, post421, mapping.Types[0], propertyType, nil)
	if string(tied.Values["f_viewings"]) != string(transformed.Values["f_viewings"]) {
		t.Fatal("equal viewing times must use stable key order")
	}
	for _, problem := range []string{"invalid time", "duplicate key"} {
		if problem == "invalid time" {
			rows[1]["starts_at"] = "bad"
		} else {
			rows[1]["starts_at"] = rows[0]["starts_at"]
			rows[1]["key"] = rows[0]["key"]
		}
		bad := PreviewMapping(snap, mapping, map[string]models.PostType{propertyType.ID: propertyType}, nil, nil)
		if bad.TotalRecords != 4 || bad.CreatedCount != 3 || bad.ErrorCount != 1 || bad.Records[0].Action != "error" || len(bad.Records[0].Diagnostics) == 0 {
			t.Fatalf("%s must block only property 421: %+v", problem, bad)
		}
	}
	if len(transformed.RelationRefs["f_related"]) != 2 {
		t.Fatalf("expected 2 related property source IDs, got %+v", transformed.RelationRefs["f_related"])
	}
}

func TestReviewedSEOMapping(t *testing.T) {
	target := models.PostType{ID: "target", Key: "posts", ActiveID: "active", DefaultLocale: "en", Fields: []models.Field{
		{ID: "title", Key: "seo_title", Kind: "text"},
		{ID: "description", Key: "seo_description", Kind: "textarea"},
	}}
	cases := []struct {
		name      string
		meta      map[string]any
		wantPath  string
		wantValue string
		wantError bool
	}{
		{"yoast", map[string]any{"_yoast_wpseo_title": "Yoast"}, "meta._yoast_wpseo_title", "Yoast", false},
		{"rank math", map[string]any{"rank_math_title": "Rank"}, "meta.rank_math_title", "Rank", false},
		{"conflict", map[string]any{"_yoast_wpseo_title": "Yoast", "rank_math_title": "Rank"}, "", "", true},
		{"unknown template", map[string]any{"_yoast_wpseo_title": "%%unknown%%"}, "meta._yoast_wpseo_title", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			post := NormalizedPost{ID: "1", Type: "post", Status: "publish", Title: "Page", Meta: tc.meta}
			snap := NormalizedSnapshot{Posts: []NormalizedPost{post}}
			mapping := AutoMatchMapping(BuildInventory(snap), []models.PostType{target})
			var path string
			for _, field := range mapping.Types[0].Fields {
				if field.DestinationFieldID == "title" {
					path = field.SourcePath
				}
			}
			if path != tc.wantPath {
				t.Fatalf("path = %q, want %q", path, tc.wantPath)
			}
			result := transformPost(snap, post, mapping.Types[0], target, nil)
			if result.FatalError != tc.wantError {
				t.Fatalf("fatal = %v, diagnostics: %v", result.FatalError, result.Diagnostics)
			}
			if tc.wantValue != "" && string(result.Values["title"]) != `"`+tc.wantValue+`"` {
				t.Fatalf("value = %s", result.Values["title"])
			}
			if tc.name == "conflict" {
				if len(result.Diagnostics) == 0 || !strings.Contains(result.Diagnostics[0], "Yoast") || !strings.Contains(result.Diagnostics[0], "Rank") {
					t.Fatalf("missing candidates: %v", result.Diagnostics)
				}
				mapping.Types[0].Fields = append(mapping.Types[0].Fields, FieldMappingRule{SourcePath: "meta.rank_math_title", DestinationFieldID: "title", Transform: "copy"})
				reviewed := transformPost(snap, post, mapping.Types[0], target, nil)
				if reviewed.FatalError || string(reviewed.Values["title"]) != `"Rank"` {
					t.Fatalf("explicit mapping: %+v", reviewed)
				}
			}
		})
	}
}
