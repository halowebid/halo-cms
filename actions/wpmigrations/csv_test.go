package wpmigrations

import (
	"encoding/json"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestParseCSVSourceDistinctKeysQuotedNewlinesAndNullMarkerW16(t *testing.T) {
	csvData := "id,title,summary,notes\n" +
		"001,Alpha,\"Line 1\nLine 2\",\\N\n" +
		"01,Beta,\"Single line\",\"\"\n" +
		"1,Gamma,\"Has, comma and \"\"quotes\"\"\",Actual note\n"

	snap, err := ParseCSVSource([]byte(csvData), CSVImportOptions{
		Installation: "https://csv.example.test",
		PostType:     "item",
		NullMarker:   `\N`,
	})
	if err != nil {
		t.Fatalf("ParseCSVSource failed: %v", err)
	}
	if len(snap.Posts) != 3 {
		t.Fatalf("W16: expected 3 distinct posts for keys 001, 01, 1; got %d", len(snap.Posts))
	}

	// Keys "001", "01", and "1" remain distinct exact strings!
	if snap.Posts[0].ID != "001" || snap.Posts[1].ID != "01" || snap.Posts[2].ID != "1" {
		t.Fatalf("W16: string keys were coerced or reordered: %q, %q, %q", snap.Posts[0].ID, snap.Posts[1].ID, snap.Posts[2].ID)
	}
	// Quoted newline preserved intact!
	if snap.Posts[0].Meta["summary"] != "Line 1\nLine 2" {
		t.Fatalf("W16: quoted newline corrupted: %#v", snap.Posts[0].Meta["summary"])
	}
	// Explicit null marker (\N) is nil, whereas empty string "" is ""!
	val0, exists0 := snap.Posts[0].Meta["notes"]
	if !exists0 || val0 != nil {
		t.Fatalf("W16: expected explicit null marker to decode as nil, got exists=%v val=%#v", exists0, val0)
	}
	val1, exists1 := snap.Posts[1].Meta["notes"]
	if !exists1 || val1 != "" {
		t.Fatalf("W16: expected empty cell to decode as empty string \"\", got exists=%v val=%#v", exists1, val1)
	}
	if snap.Posts[2].Meta["summary"] != `Has, comma and "quotes"` {
		t.Fatalf("W16: quoted comma/quotes corrupted: %#v", snap.Posts[2].Meta["summary"])
	}
}

func TestSixWayValuePoliciesAndFalseLikeNoFallbackW21(t *testing.T) {
	target := models.PostType{
		ID:       "pt_items",
		Key:      "items",
		ActiveID: "rev_1",
		Fields: []models.Field{
			{ID: "f_null", Key: "null_field", Kind: "text"},
			{ID: "f_absent", Key: "absent_field", Kind: "text"},
			{ID: "f_empty", Key: "empty_field", Kind: "text"},
			{ID: "f_list", Key: "list_field", Kind: "json"},
			{ID: "f_zero", Key: "zero_field", Kind: "integer"},
			{ID: "f_false", Key: "false_field", Kind: "boolean"},
		},
	}

	rule := TypeMappingRule{
		SourcePostType: "item",
		TargetTypeID:   target.ID,
		Fields: []FieldMappingRule{
			{
				SourcePath: "meta.null_val", DestinationFieldID: "f_null", Transform: "copy",
				ValuePolicies: &FieldValuePolicies{OnNull: "clear", DefaultValue: "SHOULD_NOT_USE"},
			},
			{
				SourcePath: "meta.absent_val", DestinationFieldID: "f_absent", Transform: "copy",
				ValuePolicies: &FieldValuePolicies{OnAbsent: "default", DefaultValue: "fallback-absent"},
			},
			{
				SourcePath: "meta.empty_val", DestinationFieldID: "f_empty", Transform: "copy",
				ValuePolicies: &FieldValuePolicies{OnEmptyString: "preserve", DefaultValue: "SHOULD_NOT_USE"},
			},
			{
				SourcePath: "meta.list_val", DestinationFieldID: "f_list", Transform: "copy",
				ValuePolicies: &FieldValuePolicies{OnEmptyList: "clear"},
			},
			{
				SourcePath: "meta.zero_val", DestinationFieldID: "f_zero", Transform: "integer",
				ValuePolicies: &FieldValuePolicies{OnNull: "default", OnAbsent: "default", OnEmptyString: "default", DefaultValue: 99},
			},
			{
				SourcePath: "meta.false_val", DestinationFieldID: "f_false", Transform: "boolean",
				ValuePolicies: &FieldValuePolicies{OnNull: "default", OnAbsent: "default", OnEmptyString: "default", DefaultValue: true},
			},
		},
	}

	post := NormalizedPost{
		ID:     "1",
		Type:   "item",
		Status: "publish",
		Title:  "Policy Test",
		Meta: map[string]any{
			"null_val": nil,
			// absent_val deliberately omitted!
			"empty_val": "",
			"list_val":  []any{},
			"zero_val":  0,
			"false_val": false,
		},
	}

	out := transformPost(NormalizedSnapshot{}, post, rule, target, nil)
	if out.FatalError {
		t.Fatalf("W21: unexpected fatal error: %+v", out.Diagnostics)
	}

	// 1. OnNull="clear" added f_null to ClearFields without writing a fallback!
	if !containsString(out.ClearFields, "f_null") {
		t.Fatalf("W21: expected f_null in ClearFields, got %+v", out.ClearFields)
	}
	// 2. OnAbsent="default" wrote "fallback-absent"!
	if string(out.Values["f_absent"]) != `"fallback-absent"` {
		t.Fatalf("W21: expected f_absent default value, got %s", string(out.Values["f_absent"]))
	}
	// 3. OnEmptyString="preserve" neither wrote nor cleared f_empty!
	if _, exists := out.Values["f_empty"]; exists || containsString(out.ClearFields, "f_empty") {
		t.Fatalf("W21: expected f_empty preserved untouched, values=%v clear=%v", out.Values["f_empty"], out.ClearFields)
	}
	// 4. OnEmptyList="clear" added f_list to ClearFields!
	if !containsString(out.ClearFields, "f_list") {
		t.Fatalf("W21: expected f_list in ClearFields, got %+v", out.ClearFields)
	}
	// 5. Numeric 0 MUST write 0 (NEVER trigger DefaultValue 99)!
	var zeroOut int64
	if err := json.Unmarshal(out.Values["f_zero"], &zeroOut); err != nil || zeroOut != 0 {
		t.Fatalf("W21: numeric 0 triggered unintended fallback or failed: raw=%s err=%v", string(out.Values["f_zero"]), err)
	}
	// 6. Boolean false MUST write false (NEVER trigger DefaultValue true)!
	var falseOut bool
	if err := json.Unmarshal(out.Values["f_false"], &falseOut); err != nil || falseOut != false {
		t.Fatalf("W21: boolean false triggered unintended fallback or failed: raw=%s err=%v", string(out.Values["f_false"]), err)
	}
}

func containsString(items []string, target string) bool {
	for _, it := range items {
		if it == target {
			return true
		}
	}
	return false
}
