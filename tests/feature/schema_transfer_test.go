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

	// Importing the exported schema JSON previews cleanly with cleared IDs and no DB write.
	var imported models.PostType
	client.Post(postTypesPath+"/imports/schema", url.Values{"schemaJson": {firstExport.Body}}).
		AssertOK().
		AssertInertia("post-types/create").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("importedDefinition", func(value models.PostType) bool { imported = value; return value.Key == "properties" }).Etc()
		})
	if imported.ID != "" || imported.Fields[0].ID != "" {
		t.Fatalf("imported schema must clear persisted IDs: %+v", imported)
	}
	client.AssertDatabaseCount("post_types", 1)

	// Unsupported schemaVersion is rejected.
	client.From(postTypesPath+"/create").Post(postTypesPath+"/imports/schema", url.Values{
		"schemaJson": {`{"schemaVersion":99,"postType":{"label":"X","plural":"Xs","key":"xs","kind":"collection","fields":[]}}`},
	}).AssertInvalid("schemaJson")

	// Activate, create an entry, add an optional field, and verify migration preview.
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	entryPayload, _ := json.Marshal(map[string]any{pt.Fields[0].ID: "Villa"})
	client.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"villaMigration0000001"}, "changesJson": {string(entryPayload)}, "clearJson": {"[]"},
	}).AssertValid()

	updatedFields, _ := json.Marshal(append(pt.Fields, models.Field{Key: "summary", Label: "Summary", Kind: "textarea"}))
	client.Patch(postTypesPath+"/"+pt.ID, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"},
		"candidateId": {pt.CandidateID}, "activeId": {pt.CandidateID}, "fieldsJson": {string(updatedFields)},
	}).AssertValid()

	client.Get(postTypesPath+"/"+pt.ID+"/edit").AssertOK().
		AssertProp("migrationPreview.hasPendingChanges", true).
		AssertProp("migrationPreview.compatible", true).
		AssertProp("migrationPreview.affectedEntries", 1).
		AssertProp("migrationPreview.changes.0.fieldKey", "summary").
		AssertProp("migrationPreview.changes.0.change", "added")
}

func TestACFImportRejectsAmbiguousSources(t *testing.T) {
	client := tests.New(t)
	for _, payload := range []string{
		`[{"key":"group_one","fields":[]},{"key":"group_two","fields":[]}]`,
		`{"title":"Missing key","fields":[]}`,
		`{"key":"group_one","fields":[{"name":"title","type":"text"}]}`,
		`{"key":"group_one","fields":[{"key":"field_a","type":"text"},{"key":"field_a","type":"text"}]}`,
		`{"key":"group_one","fields":[{"key":"field_a","type":"repeater","sub_fields":[{"key":"field_a","type":"text"}]}]}`,
		`{"key":"group_one","fields":[{"key":"field_a","type":"flexible_content","layouts":{"layout_1":{"sub_fields":[{"key":"field_a","type":"text"}]}}}]}`,
	} {
		client.PostJSON(postTypesPath+"/imports/acf", map[string]string{"acfJson": payload}).AssertStatus(422).AssertInvalid("acfJson")
	}
	client.AssertDatabaseCount("post_types", 0)
	client.AssertDatabaseCount("type_revisions", 0)
}

func TestACFRepeatPreviewMatchesSourceKeys(t *testing.T) {
	client := tests.New(t)
	const path = postTypesPath + "/imports/acf"
	const first = `{"key":"group_listing","title":"Listing","fields":[
		{"key":"field_title","name":"title","type":"text"},
		{"key":"field_old","name":"old","type":"text"}]}`
	var imported models.PostType
	client.Post(path, url.Values{"acfJson": {first}}).AssertOK().AssertPropMissing("matchedTypeId").
		AssertProp("importReport.0.comparison", "added").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("importedDefinition", func(value models.PostType) bool {
			imported = value
			return len(value.Fields) == 2
		}).Etc()
	})
	fields, err := json.Marshal(imported.Fields)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	client.Post(postTypesPath, url.Values{
		"label": {imported.Label}, "plural": {imported.Plural}, "key": {"custom_listing"}, "kind": {imported.Kind},
		"fieldsJson": {string(fields)}, "acfGroupKey": {imported.ACFGroupKey},
	}).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("postType.id", func(value string) bool { id = value; return id != "" }).Etc()
	})
	client.Post(path, url.Values{"acfJson": {first}}).AssertOK().AssertProp("matchedTypeId", id).
		AssertProp("importReport.0.comparison", "unchanged").AssertProp("importReport.1.comparison", "unchanged")
	const unrelated = `{"key":"group_other","title":"Custom Listing","fields":[
		{"key":"field_title","name":"title","type":"text"}]}`
	client.Post(path, url.Values{"acfJson": {unrelated}}).AssertOK().AssertPropMissing("matchedTypeId").
		AssertProp("importReport.0.comparison", "ambiguous")
	const changed = `{"key":"group_listing","title":"Homes","fields":[
		{"key":"field_title","name":"headline","type":"text"},
		{"key":"field_price","name":"price","type":"number"}]}`
	client.Post(path, url.Values{"acfJson": {changed}}).AssertOK().AssertProp("matchedTypeId", id).
		AssertProp("importReport.0.comparison", "changed").AssertProp("importReport.1.comparison", "added").
		AssertProp("importReport.2.sourceKey", "field_old").AssertProp("importReport.2.comparison", "missing")
	client.Get(postTypesPath+"/"+id+"/edit").AssertProp("postType.activeId", "").AssertProp("postType.fields.0.key", "title")
	client.AssertDatabaseCount("post_types", 1)
	client.AssertDatabaseCount("type_revisions", 1)
	client.AssertDatabaseCount("documents", 0)
}

func TestACFConditionsKeepSourceSemantics(t *testing.T) {
	client := tests.New(t)
	const path = postTypesPath + "/imports/acf"
	const start = `{"key":"group_one","title":"Listing","fields":[
		{"key":"field_code","name":"code","type":"text","conditional_logic":0},
		{"key":"field_flag","name":"flag","type":"true_false"},
		{"key":"field_title","name":"title","type":"text","conditional_logic":`
	const end = `}]}`
	const code = `{"field":"field_code","operator":"==","value":"1"}`
	const flag = `{"field":"field_flag","operator":"!=","value":"0"}`
	client.Post(path, url.Values{"acfJson": {start + `[[` + code + `,` + flag + `]]` + end}}).AssertOK().
		AssertProp("importedDefinition.fields.2.conditions.0.value", "1").
		AssertProp("importedDefinition.fields.2.conditions.1.value", "false")
	for _, condition := range []string{
		`[[` + code + `],[` + flag + `]]`,
		`[[` + code + `,{"field":"field_flag","operator":"contains","value":"0"}]]`,
		`[[{"field":"field_unknown","operator":"==","value":"1"}]]`,
		`[[{"field":"field_flag","operator":"==","value":"yes"}]]`,
		`[[null]]`, `true`,
	} {
		client.PostJSON(path, map[string]string{"acfJson": start + condition + end}).AssertStatus(422).AssertInvalid("acfJson")
	}
	client.AssertDatabaseCount("type_revisions", 0)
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
	if imported.ACFGroupKey != "group_property" || orientation.ACFFieldKey != "field_orientation" {
		t.Fatal("missing ACF source identity")
	}
	form := url.Values{
		"label": {imported.Label}, "plural": {imported.Plural}, "key": {imported.Key}, "kind": {imported.Kind},
		"fieldsJson": {string(fieldsJSON)}, "acfGroupKey": {imported.ACFGroupKey},
	}
	form.Del("acfGroupKey")
	client.From(postTypesPath+"/create").Post(postTypesPath, form).AssertInvalid("form")
	client.AssertDatabaseCount("post_types", 0)
	form.Set("acfGroupKey", imported.ACFGroupKey)
	client.Post(postTypesPath, form).AssertValid().AssertInertia("post-types/edit").
		AssertProp("postType.acfGroupKey", "group_property").
		AssertProp("postType.fields.3.fields.2.acfFieldKey", "field_orientation")
	form.Set("key", "renamed_listing")
	client.From(postTypesPath+"/create").Post(postTypesPath, form).AssertInvalid("form")
	client.AssertDatabaseCount("post_types", 1)
	client.AssertDatabaseCount("type_revisions", 1)
	client.AssertDatabaseCount("documents", 0)
}
