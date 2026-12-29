package feature_test

import (
	"encoding/json"
	"net/url"
	"reflect"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestGroupsRepeatersFlexibleLayoutsAndConditions(t *testing.T) {
	client := tests.New(t)
	intPtr := func(v int) *int { return &v }
	fields := []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Tab: "Details"},
		{Key: "has_parking", Label: "Has parking", Kind: "boolean", Tab: "Details"},
		{
			Key: "parking_note", Label: "Parking note", Kind: "text", Required: true, Tab: "Details",
			Conditions: []models.FieldCondition{{FieldKey: "has_parking", Operator: "equals", Value: "true"}},
		},
		{
			Key: "address", Label: "Address", Kind: "group", Required: true, Tab: "Location",
			Fields: []models.Field{
				{Key: "city", Label: "City", Kind: "text", Required: true},
				{Key: "postal_code", Label: "Postal code", Kind: "text", Constraints: &models.Constraints{Pattern: `^[0-9]{5}$`}},
			},
		},
		{
			Key: "rooms", Label: "Rooms", Kind: "repeater", Tab: "Rooms",
			Constraints: &models.Constraints{MinItems: intPtr(1), MaxItems: intPtr(5)},
			Fields: []models.Field{
				{Key: "name", Label: "Room name", Kind: "text", Required: true},
				{Key: "has_window", Label: "Has window", Kind: "boolean"},
				{
					Key: "orientation", Label: "Orientation", Kind: "select", Required: true,
					Constraints: &models.Constraints{Options: []models.FieldOption{{Key: "north", Label: "North"}, {Key: "south", Label: "South"}}},
					Conditions:  []models.FieldCondition{{FieldKey: "has_window", Operator: "equals", Value: "true"}},
				},
			},
		},
		{
			Key: "sections", Label: "Page sections", Kind: "flexible", Tab: "Layout",
			Layouts: []models.FieldLayout{
				{
					Key: "hero", Label: "Hero",
					Fields: []models.Field{{Key: "headline", Label: "Headline", Kind: "text", Required: true}},
				},
				{
					Key: "callout", Label: "Callout",
					Fields: []models.Field{{Key: "body", Label: "Body", Kind: "textarea", Required: true}},
				},
			},
		},
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{
		"label": {"Property"}, "plural": {"Properties"}, "key": {"properties"}, "kind": {"collection"}, "fieldsJson": {string(encoded)},
	}).AssertValid()

	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + pt.ID
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()

	fieldByKey := map[string]models.Field{}
	for _, f := range pt.Fields {
		fieldByKey[f.Key] = f
	}
	childID := func(parent models.Field, key string) string {
		for _, c := range parent.Fields {
			if c.Key == key {
				return c.ID
			}
		}
		t.Fatalf("child %s not found in %s", key, parent.Key)
		return ""
	}
	layoutChildID := func(parent models.Field, layoutKey, key string) string {
		for _, l := range parent.Layouts {
			if l.Key == layoutKey {
				for _, c := range l.Fields {
					if c.Key == key {
						return c.ID
					}
				}
			}
		}
		t.Fatalf("layout child %s.%s not found", layoutKey, key)
		return ""
	}

	address := fieldByKey["address"]
	rooms := fieldByKey["rooms"]
	sections := fieldByKey["sections"]

	// B03: Row-scoped conditional validation points to exact row ID and leaves other rows unaffected.
	badPayload, _ := json.Marshal(map[string]any{
		fieldByKey["title"].ID:       "Lake House",
		fieldByKey["has_parking"].ID: true,
		address.ID: map[string]any{
			childID(address, "city"):        "Austin",
			childID(address, "postal_code"): "BAD",
		},
		rooms.ID: []map[string]any{
			{
				"id": "room_study",
				"values": map[string]any{
					childID(rooms, "name"):       "Study",
					childID(rooms, "has_window"): true,
				},
			},
			{
				"id": "room_closet",
				"values": map[string]any{
					childID(rooms, "name"):       "Closet",
					childID(rooms, "has_window"): false,
				},
			},
		},
		sections.ID: []map[string]any{
			{"id": "blk_1", "layout": "hero", "values": map[string]any{}},
		},
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"badNestedProperty0001"},
		"changesJson":    {string(badPayload)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "parking_note", "address.postal_code", "rooms.room_study.orientation", "sections.blk_1.headline")

	// Valid entry with has_parking=true and valid nested values.
	goodPayload, _ := json.Marshal(map[string]any{
		fieldByKey["title"].ID:        "Lake House",
		fieldByKey["has_parking"].ID:  true,
		fieldByKey["parking_note"].ID: "Two garage spaces",
		address.ID: map[string]any{
			childID(address, "city"):        "Austin",
			childID(address, "postal_code"): "78701",
		},
		rooms.ID: []map[string]any{
			{
				"id": "room_study",
				"values": map[string]any{
					childID(rooms, "name"):        "Study",
					childID(rooms, "has_window"):  true,
					childID(rooms, "orientation"): "north",
				},
			},
			{
				"id": "room_closet",
				"values": map[string]any{
					childID(rooms, "name"):       "Closet",
					childID(rooms, "has_window"): false,
				},
			},
		},
		sections.ID: []map[string]any{
			{"id": "blk_hero", "layout": "hero", "values": map[string]any{layoutChildID(sections, "hero", "headline"): "Welcome"}},
			{"id": "blk_note", "layout": "callout", "values": map[string]any{layoutChildID(sections, "callout", "body"): "Open house Sunday."}},
		},
	})
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"goodNestedProperty001"},
		"changesJson":    {string(goodPayload)},
		"clearJson":      {"[]"},
	}).AssertValid().AssertInertia("entries/edit")

	var created models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { created = value; return value.ID != "" }).Etc()
	})

	client.Get(workspace + "/" + created.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { created = value; return value.ID != "" }).Etc()
	})

	type roomRow struct {
		ID     string                     `json:"id"`
		Values map[string]json.RawMessage `json:"values"`
	}
	readRooms := func(entry models.Entry) []roomRow {
		t.Helper()
		var rows []roomRow
		if err := json.Unmarshal(entry.Values[rooms.ID], &rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	originalRows := readRooms(created)

	// Reorder rows and require orientation only for the row with a window.
	invalidRows, err := json.Marshal(map[string]any{
		rooms.ID: []map[string]any{
			{"id": "room_closet", "values": map[string]any{childID(rooms, "name"): "Closet", childID(rooms, "has_window"): false}},
			{"id": "room_study", "values": map[string]any{childID(rooms, "name"): "Study", childID(rooms, "has_window"): true}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.From(workspace+"/"+created.ID+"/edit").Patch(workspace+"/"+created.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {created.DraftID},
		"operationId": {"invalidReorder0000001"}, "changesJson": {string(invalidRows)}, "clearJson": {"[]"},
	}).AssertInvalid("rooms.room_study.orientation").AssertValid("rooms.room_closet.orientation")

	duplicateRows, err := json.Marshal(map[string]any{
		rooms.ID: []map[string]any{
			{"id": "room_study", "values": map[string]any{childID(rooms, "name"): "Study", childID(rooms, "has_window"): false}},
			{"id": "room_study", "values": map[string]any{childID(rooms, "name"): "Closet", childID(rooms, "has_window"): false}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.From(workspace+"/"+created.ID+"/edit").Patch(workspace+"/"+created.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {created.DraftID},
		"operationId": {"duplicateRows00000001"}, "changesJson": {string(duplicateRows)}, "clearJson": {"[]"},
	}).AssertInvalid("rooms").AssertInvalidMessage("rooms", "unique ID")
	client.Get(workspace + "/" + created.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool {
			return value.DraftID == created.DraftID && reflect.DeepEqual(readRooms(value), originalRows)
		}).Etc()
	})

	// Reordering and hiding orientation keeps the value with its row.
	reorderedRows, err := json.Marshal(map[string]any{
		rooms.ID: []map[string]any{
			{"id": "room_closet", "values": map[string]any{childID(rooms, "name"): "Closet", childID(rooms, "has_window"): false}},
			{"id": "room_study", "values": map[string]any{childID(rooms, "name"): "Study", childID(rooms, "has_window"): false, childID(rooms, "orientation"): "north"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.Patch(workspace+"/"+created.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {created.DraftID},
		"operationId": {"reorderRooms000000001"}, "changesJson": {string(reorderedRows)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit")
	var reordered models.Entry
	client.Get(workspace + "/" + created.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { reordered = value; return value.ID != "" }).Etc()
	})
	savedRows := readRooms(reordered)
	if len(savedRows) != 2 || savedRows[0].ID != "room_closet" || savedRows[1].ID != "room_study" ||
		string(savedRows[1].Values[childID(rooms, "orientation")]) != `"north"` {
		t.Fatalf("reordered rows or hidden value not saved: %s", reordered.Values[rooms.ID])
	}

	revealedRows, err := json.Marshal(map[string]any{
		rooms.ID: []map[string]any{
			{"id": "room_closet", "values": map[string]any{childID(rooms, "name"): "Closet", childID(rooms, "has_window"): false}},
			{"id": "room_study", "values": map[string]any{childID(rooms, "name"): "Study", childID(rooms, "has_window"): true, childID(rooms, "orientation"): "north"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.Patch(workspace+"/"+created.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {reordered.DraftID},
		"operationId": {"revealRoom00000000001"}, "changesJson": {string(revealedRows)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit")
	client.Get(workspace + "/" + created.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { reordered = value; return value.ID != "" }).Etc()
	})
	if err := json.Unmarshal(reordered.Values[rooms.ID], &savedRows); err != nil {
		t.Fatal(err)
	}
	if len(savedRows) != 2 || savedRows[1].ID != "room_study" || string(savedRows[1].Values[childID(rooms, "orientation")]) != `"north"` {
		t.Fatalf("revealed row value not saved: %s", reordered.Values[rooms.ID])
	}

	// Hiding parking_note by toggling has_parking=false preserves the hidden parking_note value.
	toggleParking, _ := json.Marshal(map[string]any{
		fieldByKey["has_parking"].ID: false,
	})
	client.Patch(workspace+"/"+created.ID, url.Values{
		"schemaRevision": {pt.CandidateID},
		"expectedDraft":  {reordered.DraftID},
		"operationId":    {"hideParking0000000001"},
		"changesJson":    {string(toggleParking)},
		"clearJson":      {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+fieldByKey["parking_note"].ID, "Two garage spaces")

	// Reload draft ID and duplicate: nested row and block IDs must be freshly generated.
	var updated models.Entry
	client.Get(workspace + "/" + created.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { updated = value; return value.ID != "" }).Etc()
	})
	var duplicated models.Entry
	client.Post(workspace+"/"+updated.ID+"/duplicates", url.Values{
		"schemaRevision": {pt.CandidateID},
		"expectedDraft":  {updated.DraftID},
		"operationId":    {"dupNestedProperty0001"},
	}).AssertValid().AssertInertia("entries/edit").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { duplicated = value; return value.ID != "" }).Etc()
	})
	var dupRooms []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(duplicated.Values[rooms.ID], &dupRooms); err != nil || len(dupRooms) != 2 {
		t.Fatalf("unexpected duplicated rooms: %v %s", err, string(duplicated.Values[rooms.ID]))
	}
	if dupRooms[0].ID == "" || dupRooms[1].ID == "" || dupRooms[0].ID == "room_study" || dupRooms[0].ID == "room_closet" || dupRooms[1].ID == "room_study" || dupRooms[1].ID == "room_closet" || dupRooms[0].ID == dupRooms[1].ID {
		t.Fatalf("expected fresh row IDs on duplicate, got %+v", dupRooms)
	}
}

func TestConditionCycleRejected(t *testing.T) {
	client := tests.New(t)
	fields := []models.Field{
		{Key: "a", Label: "A", Kind: "text", Conditions: []models.FieldCondition{{FieldKey: "b", Operator: "present"}}},
		{Key: "b", Label: "B", Kind: "text", Conditions: []models.FieldCondition{{FieldKey: "a", Operator: "present"}}},
	}
	encoded, _ := json.Marshal(fields)
	client.From(postTypesPath+"/create").Post(postTypesPath, url.Values{
		"label": {"Cycle"}, "plural": {"Cycles"}, "key": {"cycles"}, "kind": {"collection"}, "fieldsJson": {string(encoded)},
	}).AssertInvalid("form")
	client.AssertDatabaseCount("post_types", 0)
}
