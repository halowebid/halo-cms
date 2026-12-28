package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestSchemaExportAndDuplicateTemplate(t *testing.T) {
	client := tests.New(t)
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "rooms", Label: "Rooms", Kind: "repeater", Fields: []models.Field{
			{Key: "name", Label: "Room name", Kind: "text", Required: true},
		}},
	})
	client.Post(postTypesPath, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()

	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})

	// Export is deterministic and omits local revision/record IDs.
	firstExport := client.Get(postTypesPath + "/" + pt.ID + "/export").AssertOK()
	secondExport := client.Get(postTypesPath + "/" + pt.ID + "/export").AssertOK()
	if firstExport.Body != secondExport.Body {
		t.Fatal("expected deterministic export output across repeated calls")
	}
	var pkg posttypes.SchemaPackage
	if err := json.Unmarshal([]byte(firstExport.Body), &pkg); err != nil {
		t.Fatalf("failed to decode exported schema: %v", err)
	}
	if pkg.SchemaVersion != 1 || pkg.PostType.Key != "properties" || pkg.PostType.ID != "" || pkg.PostType.CandidateID != "" || pkg.PostType.ActiveID != "" {
		t.Fatalf("unexpected exported package: %+v", pkg)
	}

	// Duplicate returns fresh starting point with cleared IDs and no saved copy yet.
	var dup models.PostType
	client.Get(postTypesPath + "/create?duplicate=" + pt.ID).AssertOK().AssertInertia("post-types/create").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("importedDefinition", func(value models.PostType) bool { dup = value; return value.Key == "properties_copy" }).Etc()
	})
	if dup.ID != "" || dup.Fields[0].ID != "" || dup.Fields[1].Fields[0].ID != "" {
		t.Fatalf("duplicate template must clear persisted IDs: %+v", dup)
	}
	client.AssertDatabaseCount("post_types", 1)
}

func TestACFJSONImportPreviewAndSave(t *testing.T) {
	client := tests.New(t)
	acfPayload := `[
		{
			"key": "group_property",
			"title": "Property Listing",
			"fields": [
				{"key": "field_tab_main", "label": "Details", "name": "", "type": "tab"},
				{"key": "field_title", "label": "Title", "name": "title", "type": "text", "required": 1},
				{"key": "field_price", "label": "Area", "name": "area", "type": "number", "min": 10, "max": 5000, "step": 1},
				{"key": "field_status", "label": "Listing status", "name": "listing_status", "type": "select", "choices": {"available": "Available", "sold": "Sold"}},
				{"key": "field_rooms", "label": "Rooms", "name": "rooms", "type": "repeater", "min": 1, "sub_fields": [
					{"key": "field_room_name", "label": "Room name", "name": "room_name", "type": "text", "required": 1},
					{"key": "field_has_window", "label": "Has window", "name": "has_window", "type": "true_false"},
					{"key": "field_orientation", "label": "Orientation", "name": "orientation", "type": "text", "required": 1, "conditional_logic": [[{"field": "field_has_window", "operator": "==", "value": "1"}]]}
				]},
				{"key": "field_gallery", "label": "Gallery", "name": "gallery", "type": "gallery"}
			]
		}
	]`

	var imported models.PostType
	var report []posttypes.ACFImportItem
	client.Post(postTypesPath+"/imports/acf", url.Values{"acfJson": {acfPayload}}).
		AssertOK().
		AssertInertia("post-types/create").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("importedDefinition", func(value models.PostType) bool { imported = value; return value.Key == "property_listing" }).
				Where("importReport", func(value []posttypes.ACFImportItem) bool { report = value; return len(value) > 0 }).Etc()
		})

	// Preview must not write to the database.
	client.AssertDatabaseCount("post_types", 0)

	// Verify classification statuses include presentation, native, and unsupported.
	seenStatus := map[string]bool{}
	for _, item := range report {
		seenStatus[item.Status] = true
	}
	if !seenStatus["presentation"] || !seenStatus["native"] || !seenStatus["unsupported"] {
		t.Fatalf("expected presentation, native, and unsupported items in report: %+v", report)
	}

	// Verify tab, repeater, and row-scoped conditional logic were reconstructed.
	if len(imported.Fields) != 4 || imported.Fields[0].Tab != "Details" || imported.Fields[3].Kind != "repeater" {
		t.Fatalf("unexpected imported fields: %+v", imported.Fields)
	}
	orientation := imported.Fields[3].Fields[2]
	if len(orientation.Conditions) != 1 || orientation.Conditions[0].FieldKey != "has_window" || orientation.Conditions[0].Value != "true" {
		t.Fatalf("expected conditional logic on orientation, got %+v", orientation.Conditions)
	}

	// Saving the imported definition creates a valid post type.
	fieldsJSON, err := json.Marshal(imported.Fields)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{
		"label": {imported.Label}, "plural": {imported.Plural}, "key": {imported.Key}, "kind": {imported.Kind}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid().AssertInertia("post-types/edit")
	client.AssertDatabaseCount("post_types", 1)
}
