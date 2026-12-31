package wpmigrations

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestW22ExactDecimalLeadingZeroZeroDateAndDSTOverlap(t *testing.T) {
	target := models.PostType{
		ID:       "pt_invoice",
		Key:      "invoices",
		ActiveID: "rev_1",
		Fields: []models.Field{
			{ID: "f_code", Key: "code", Label: "Code", Kind: "text"},
			{ID: "f_amount", Key: "amount", Label: "Amount", Kind: "decimal"},
			{ID: "f_posted", Key: "posted_at", Label: "Posted At", Kind: "datetime"},
			{ID: "f_due", Key: "due_date", Label: "Due Date", Kind: "date"},
		},
	}
	rule := TypeMappingRule{
		SourcePostType:  "invoice",
		TargetTypeID:    target.ID,
		IncludeStatuses: []string{"publish"},
		Fields: []FieldMappingRule{
			{SourcePath: "meta.code", DestinationFieldID: "f_code", Transform: "copy"},
			{SourcePath: "meta.amount", DestinationFieldID: "f_amount", Transform: "decimal"},
			{SourcePath: "meta.posted_at", DestinationFieldID: "f_posted", Transform: "datetime"},
			{SourcePath: "meta.due_date", DestinationFieldID: "f_due", Transform: "date"},
		},
	}

	snap := NormalizedSnapshot{
		Timezone: "America/New_York",
		Posts: []NormalizedPost{
			{
				ID:     "1",
				Type:   "invoice",
				Status: "publish",
				Title:  "Valid High Precision",
				Meta: map[string]any{
					"code":      "00142",
					"amount":    "12345678901234567890.123456789",
					"posted_at": "2025-11-02T01:30:00-04:00",
					"due_date":  "2025-12-01",
				},
			},
			{
				ID:     "2",
				Type:   "invoice",
				Status: "publish",
				Title:  "Zero Date",
				Meta: map[string]any{
					"code":      "00143",
					"amount":    "42.50",
					"posted_at": "0000-00-00 00:00:00",
					"due_date":  "0000-00-00",
				},
			},
			{
				ID:     "3",
				Type:   "invoice",
				Status: "publish",
				Title:  "DST Overlap",
				Meta: map[string]any{
					"code":      "00144",
					"amount":    "99.00",
					"posted_at": "2025-11-02 01:30:00",
					"due_date":  "2025-11-02",
				},
			},
			{
				ID:     "4",
				Type:   "invoice",
				Status: "publish",
				Title:  "DST Spring Gap",
				Meta: map[string]any{
					"code":      "00145",
					"amount":    "15.00",
					"posted_at": "2025-03-09 02:30:00",
					"due_date":  "2025-03-09",
				},
			},
		},
	}

	// Valid post preserves exact leading-zero code, high-precision decimal, and resolved offset timestamp.
	valid := transformPost(snap, snap.Posts[0], rule, target, nil)
	if valid.FatalError {
		t.Fatalf("expected valid post without fatal errors, got diagnostics: %v", valid.Diagnostics)
	}
	if string(valid.Values["f_code"]) != `"00142"` {
		t.Fatalf("expected leading-zero code \"00142\", got %s", valid.Values["f_code"])
	}
	if string(valid.Values["f_amount"]) != `"12345678901234567890.123456789"` {
		t.Fatalf("expected exact large decimal, got %s", valid.Values["f_amount"])
	}
	if string(valid.Values["f_posted"]) != `"2025-11-02T01:30:00-04:00"` {
		t.Fatalf("expected resolved RFC3339 datetime, got %s", valid.Values["f_posted"])
	}
	if string(valid.Values["f_due"]) != `"2025-12-01"` {
		t.Fatalf("expected valid YYYY-MM-DD date, got %s", valid.Values["f_due"])
	}

	// Zero date post must be flagged fatal.
	zeroRes := transformPost(snap, snap.Posts[1], rule, target, nil)
	if !zeroRes.FatalError {
		t.Fatalf("expected zero date post to fail validation")
	}
	if !strings.Contains(strings.Join(zeroRes.Diagnostics, " | "), "zero or empty date") {
		t.Fatalf("expected zero date diagnostic, got %v", zeroRes.Diagnostics)
	}

	// DST fall-back overlap post must be reported as ambiguous until resolved with explicit offset.
	overlapRes := transformPost(snap, snap.Posts[2], rule, target, nil)
	if !overlapRes.FatalError {
		t.Fatalf("expected DST overlap to fail validation")
	}
	if !strings.Contains(strings.Join(overlapRes.Diagnostics, " | "), "ambiguous daylight-saving time overlap") {
		t.Fatalf("expected DST overlap diagnostic, got %v", overlapRes.Diagnostics)
	}

	// DST spring-forward nonexistent gap must also be reported.
	gapRes := transformPost(snap, snap.Posts[3], rule, target, nil)
	if !gapRes.FatalError {
		t.Fatalf("expected DST spring-forward gap to fail validation")
	}
	if !strings.Contains(strings.Join(gapRes.Diagnostics, " | "), "nonexistent daylight-saving time gap") {
		t.Fatalf("expected DST gap diagnostic, got %v", gapRes.Diagnostics)
	}
}

func TestW24TwelveRepeaterRowsNumericOrderMissingRowAndNestedGallery(t *testing.T) {
	meta := map[string]any{
		"room_bed_items": 12,
	}
	for i := 0; i < 12; i++ {
		if i == 5 {
			// Deliberately omit row 5 to test missing-index reporting without shifting rows 6..11.
			continue
		}
		meta[fmt.Sprintf("room_bed_items_%d_bed_size", i)] = fmt.Sprintf("size-%02d", i)
		meta[fmt.Sprintf("room_bed_items_%d_room_photo_gallery", i)] = []any{1000 + i, 2000 + i}
	}

	target := models.PostType{
		ID:       "pt_prop",
		Key:      "properties",
		ActiveID: "rev_1",
		Fields: []models.Field{
			{
				ID:   "f_beds",
				Key:  "room_bed_items",
				Kind: "repeater",
				Fields: []models.Field{
					{ID: "f_size", Key: "bed_size", Kind: "text"},
					{ID: "f_gallery", Key: "room_photo_gallery", Kind: "media"},
				},
			},
		},
	}
	rule := TypeMappingRule{
		SourcePostType: "property",
		TargetTypeID:   target.ID,
		Fields: []FieldMappingRule{
			{SourcePath: "meta.room_bed_items", DestinationFieldID: "f_beds", Transform: "acf_repeater"},
		},
	}
	snap := NormalizedSnapshot{
		Posts: []NormalizedPost{{ID: "77", Type: "property", Status: "publish", Meta: meta}},
	}

	res := transformPost(snap, snap.Posts[0], rule, target, nil)
	if !res.FatalError {
		t.Fatalf("expected missing row 5 to trigger diagnostic error")
	}
	if !strings.Contains(strings.Join(res.Diagnostics, " | "), "room_bed_items_5: missing ACF repeater row.") {
		t.Fatalf("expected missing row 5 diagnostic, got %v", res.Diagnostics)
	}

	var rows []mappedRepeaterRow
	if err := json.Unmarshal(res.Values["f_beds"], &rows); err != nil {
		t.Fatalf("unmarshal repeater rows: %v", err)
	}
	if len(rows) != 12 {
		t.Fatalf("expected 12 rows preserving positions without shifting, got %d", len(rows))
	}
	// Verify numeric ordering (rows 9, 10, 11 follow 8, never lexicographic 1, 10, 11, 2).
	for _, idx := range []int{0, 1, 4, 6, 9, 10, 11} {
		expectedSize := fmt.Sprintf(`"size-%02d"`, idx)
		if string(rows[idx].Values["f_size"]) != expectedSize {
			t.Fatalf("row %d: expected %s, got %s", idx, expectedSize, rows[idx].Values["f_size"])
		}
		var gallery []string
		if err := json.Unmarshal(rows[idx].Values["f_gallery"], &gallery); err != nil {
			t.Fatalf("row %d nested gallery should be JSON string array, got %s (%v)", idx, rows[idx].Values["f_gallery"], err)
		}
		if len(gallery) != 2 || gallery[0] != fmt.Sprintf("%d", 1000+idx) || gallery[1] != fmt.Sprintf("%d", 2000+idx) {
			t.Fatalf("row %d gallery order mismatch: %v", idx, gallery)
		}
	}
	// Row 5 stays empty at index 5 without shifting index 6 into 5.
	if len(rows[5].Values) != 0 {
		t.Fatalf("expected missing row 5 to remain empty without shifting row 6, got %+v", rows[5].Values)
	}
}

func TestW26ACFCloneIndependentPrefixesAndRecursiveCycleRejection(t *testing.T) {
	groups := map[string]ACFCloneGroup{
		"group_address": {
			Key:   "group_address",
			Title: "Address",
			Fields: []ACFCloneField{
				{Key: "field_street", Name: "street", Type: "text"},
				{Key: "field_zip", Name: "postal_code", Type: "text"},
			},
		},
	}
	root := []ACFCloneField{
		{Key: "field_billing", Name: "billing", Type: "clone", PrefixName: true, CloneTargets: []string{"group_address"}},
		{Key: "field_shipping", Name: "shipping", Type: "clone", PrefixName: true, CloneTargets: []string{"group_address"}},
	}

	expanded, err := ExpandACFClones(groups, root)
	if err != nil {
		t.Fatalf("expected independent prefixed clones to succeed, got %v", err)
	}
	if len(expanded) != 4 {
		t.Fatalf("expected 4 independent fields, got %d: %+v", len(expanded), expanded)
	}
	names := []string{expanded[0].Name, expanded[1].Name, expanded[2].Name, expanded[3].Name}
	want := []string{"billing_street", "billing_postal_code", "shipping_street", "shipping_postal_code"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("expanded[%d]: expected %q, got %q", i, want[i], names[i])
		}
	}

	// Now introduce an indirect recursive clone cycle (group_a -> group_b -> group_a).
	cyclicGroups := map[string]ACFCloneGroup{
		"group_a": {
			Key: "group_a",
			Fields: []ACFCloneField{
				{Key: "field_to_b", Name: "sub_b", Type: "clone", PrefixName: true, CloneTargets: []string{"group_b"}},
			},
		},
		"group_b": {
			Key: "group_b",
			Fields: []ACFCloneField{
				{Key: "field_to_a", Name: "back_to_a", Type: "clone", PrefixName: true, CloneTargets: []string{"group_a"}},
			},
		},
	}
	_, err = ExpandACFClones(cyclicGroups, []ACFCloneField{
		{Key: "field_entry", Name: "entry", Type: "clone", PrefixName: true, CloneTargets: []string{"group_a"}},
	})
	if err == nil {
		t.Fatalf("expected recursive clone definition to be rejected")
	}
	if !strings.Contains(err.Error(), "Recursive ACF clone definition") || !strings.Contains(err.Error(), "entry -> group_a -> entry_sub_b -> group_b -> entry_sub_b_back_to_a -> group_a") {
		t.Fatalf("expected exact field path in cycle error, got: %v", err)
	}
}

func TestW04AndW20ProfileRenamedJoinZeroMatchAndPrefixRebinding(t *testing.T) {
	pilotSnap := NormalizedSnapshot{
		Prefix:  "wp_a_",
		Plugins: []string{"acf"},
		Posts: []NormalizedPost{
			{ID: "1", Type: "property", Status: "publish", Title: "Villa A", Meta: map[string]any{"code": "A1"}},
		},
		CustomTables: map[string][]map[string]any{
			"wp_a_rooms": {{"property_id": "1", "key": "r1", "name": "Master"}},
		},
	}
	targets := map[string]models.PostType{
		"pt_prop": {
			ID:       "pt_prop",
			Key:      "properties",
			ActiveID: "rev_1",
			Fields: []models.Field{
				{ID: "f_code", Key: "code", Label: "Code", Kind: "text"},
				{ID: "f_rooms", Key: "rooms", Label: "Rooms", Kind: "repeater", Fields: []models.Field{
					{ID: "f_rname", Key: "name", Label: "Name", Kind: "text"},
				}},
			},
		},
	}
	pilotMapping := MigrationMapping{
		Types: []TypeMappingRule{{
			SourcePostType:  "property",
			TargetTypeID:    "pt_prop",
			IncludeStatuses: []string{"publish"},
			Fields: []FieldMappingRule{
				{SourcePath: "meta.code", DestinationFieldID: "f_code", Transform: "copy"},
				{SourcePath: "table.wp_a_rooms", DestinationFieldID: "f_rooms", Transform: "custom_table_join", TableName: "wp_a_rooms", JoinColumn: "property_id"},
			},
		}},
	}
	profile, err := newProfile("pilot-1", pilotSnap, pilotMapping)
	if err != nil {
		t.Fatal(err)
	}
	profile.approvedReview = "review-approved-1"

	// Site B has a renamed join column (prop_fk) and a different status code ("live") plus different prefix ("wp_b_").
	siteBSnap := NormalizedSnapshot{
		Prefix:  "wp_b_",
		Plugins: []string{"acf"},
		Posts: []NormalizedPost{
			{ID: "9", Type: "property", Status: "live", Title: "Villa B", Meta: map[string]any{"code": "B9"}},
		},
		CustomTables: map[string][]map[string]any{
			"wp_b_rooms": {{"prop_fk": "9", "key": "r1", "name": "Suite"}},
		},
	}

	// Applying the original pilot mapping directly fails because join table/column are missing.
	badPlan := migrationPlan{site: siteRow{ID: "site-b"}, snapshot: siteBSnap, mapping: pilotMapping, targets: targets}
	if err := badPlan.refreshPreview(); err != nil {
		t.Fatalf("refreshPreview failed unexpectedly: %v", err)
	}
	if _, err := profile.fork(badPlan); err == nil || !strings.Contains(err.Error(), "missing from the source inventory") {
		t.Fatalf("expected missing join table to fail profile fork validation, got: %v", err)
	}

	// Rebinding the table name without renaming the join column must identify the missing column.
	badColMapping := pilotMapping
	badColMapping.Types = []TypeMappingRule{{
		SourcePostType:  "property",
		TargetTypeID:    "pt_prop",
		IncludeStatuses: []string{"live"},
		Fields: []FieldMappingRule{
			{SourcePath: "meta.code", DestinationFieldID: "f_code", Transform: "copy"},
			{SourcePath: "table.wp_b_rooms", DestinationFieldID: "f_rooms", Transform: "custom_table_join", TableName: "wp_b_rooms", JoinColumn: "property_id"},
		},
	}}
	badColPlan := migrationPlan{site: siteRow{ID: "site-b"}, snapshot: siteBSnap, mapping: badColMapping, targets: targets}
	if err := badColPlan.refreshPreview(); err != nil {
		t.Fatalf("refreshPreview failed unexpectedly: %v", err)
	}
	if _, err := profile.fork(badColPlan); err == nil || !strings.Contains(err.Error(), `Join column "property_id" is missing`) {
		t.Fatalf("expected renamed join column to fail profile fork validation, got: %v", err)
	}

	// Rebinding prefix + join column but keeping IncludeStatuses=["publish"] excludes all rows -> blocks fork!
	zeroMatchMapping := MigrationMapping{
		Types: []TypeMappingRule{{
			SourcePostType:  "property",
			TargetTypeID:    "pt_prop",
			IncludeStatuses: []string{"publish"},
			Fields: []FieldMappingRule{
				{SourcePath: "meta.code", DestinationFieldID: "f_code", Transform: "copy"},
				{SourcePath: "table.wp_b_rooms", DestinationFieldID: "f_rooms", Transform: "custom_table_join", TableName: "wp_b_rooms", JoinColumn: "prop_fk"},
			},
		}},
	}
	zeroPlan := migrationPlan{site: siteRow{ID: "site-b"}, snapshot: siteBSnap, mapping: zeroMatchMapping, targets: targets}
	if err := zeroPlan.refreshPreview(); err != nil {
		t.Fatalf("preview itself should compute exclusion report, got %v", err)
	}
	if _, err := profile.fork(zeroPlan); err == nil {
		t.Fatalf("expected zero-match status filter to block profile fork")
	}

	// Saving a site override with status "live" succeeds without mutating the original pilot profile.
	overrideMapping := zeroMatchMapping
	overrideMapping.Types[0].IncludeStatuses = []string{"live"}
	okPlan := migrationPlan{site: siteRow{ID: "site-b"}, snapshot: siteBSnap, mapping: overrideMapping, targets: targets}
	if err := okPlan.refreshPreview(); err != nil {
		t.Fatalf("expected rebound prefix override preview to succeed, got %v", err)
	}
	fork, err := profile.fork(okPlan)
	if err != nil {
		t.Fatalf("expected site override fork to succeed, got %v", err)
	}
	if fork.Compatibility != "override" || fork.Report.CreatedCount != 1 {
		t.Fatalf("unexpected fork result: %+v", fork)
	}
	if profile.Mapping.Types[0].Fields[1].JoinColumn != "property_id" {
		t.Fatalf("original pilot profile mapping was mutated")
	}
}

func TestW40ScaleTotalsWarningSeparationAndFormulaSafeCSVExport(t *testing.T) {
	target := models.PostType{
		ID:       "pt_post",
		Key:      "posts",
		ActiveID: "rev_1",
		Fields: []models.Field{
			{ID: "f_title", Key: "title", Label: "Title", Kind: "text"},
			{ID: "f_price", Key: "price", Label: "Price", Kind: "integer"},
		},
	}
	rule := TypeMappingRule{
		SourcePostType:  "post",
		TargetTypeID:    target.ID,
		IncludeStatuses: []string{"publish"},
		Fields: []FieldMappingRule{
			{SourcePath: "post.title", DestinationFieldID: "f_title", Transform: "copy"},
			{SourcePath: "meta.price", DestinationFieldID: "f_price", Transform: "integer"},
		},
	}

	const total = 1050
	posts := make([]NormalizedPost, 0, total)
	formulaTitles := []string{"=CMD|' /C calc'!A0", "+SUM(1,2)", "-1+1", "@HYPERLINK(\"https://evil.example\")", "\t=1+1"}
	for i := 0; i < total; i++ {
		title := fmt.Sprintf("Post %d", i)
		if i < len(formulaTitles) {
			title = formulaTitles[i]
		}
		meta := map[string]any{"price": 100 + i}
		// 5 unresolved records with invalid integers.
		if i >= total-5 {
			meta["price"] = "not-an-int"
		}
		// 3 non-fatal page-builder warnings (separate from errors).
		if i >= 10 && i < 13 {
			meta["_elementor_data"] = `[{"elType":"section"}]`
		}
		posts = append(posts, NormalizedPost{
			ID:     fmt.Sprintf("%d", i+1),
			Type:   "post",
			Status: "publish",
			Title:  title,
			Meta:   meta,
		})
	}

	report := PreviewMapping(NormalizedSnapshot{Posts: posts}, MigrationMapping{Types: []TypeMappingRule{rule}}, map[string]models.PostType{target.ID: target}, nil, nil)
	if report.TotalRecords != total {
		t.Fatalf("expected %d total records, got %d", total, report.TotalRecords)
	}
	if report.ErrorCount != 5 {
		t.Fatalf("expected 5 unresolved error records, got %d", report.ErrorCount)
	}
	if report.WarningCount != 3 {
		t.Fatalf("expected 3 separate warning records, got %d", report.WarningCount)
	}
	if report.CreatedCount+report.UpdatedCount+report.SkippedCount+report.ErrorCount != report.TotalRecords {
		t.Fatalf("totals do not balance: created=%d updated=%d skipped=%d error=%d total=%d",
			report.CreatedCount, report.UpdatedCount, report.SkippedCount, report.ErrorCount, report.TotalRecords)
	}

	rawCSV, err := ExportReportCSV(report)
	if err != nil {
		t.Fatalf("ExportReportCSV failed: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(rawCSV))).ReadAll()
	if err != nil {
		t.Fatalf("parse exported CSV: %v", err)
	}
	if len(rows) != total+1 {
		t.Fatalf("expected %d CSV rows (header + %d records), got %d", total+1, total, len(rows))
	}
	for i := 0; i < len(formulaTitles); i++ {
		titleCell := rows[i+1][3]
		if !strings.HasPrefix(titleCell, "'") {
			t.Fatalf("row %d formula title %q was not neutralized in CSV export: got %q", i+1, formulaTitles[i], titleCell)
		}
	}
}
