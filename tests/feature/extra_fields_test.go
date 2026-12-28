package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestColorMapAndMeasurementFields(t *testing.T) {
	client := tests.New(t)
	intPtr := func(v int) *int { return &v }
	fields := []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "brand_color", Label: "Brand color", Kind: "color", Required: true, Constraints: &models.Constraints{Palette: []string{"#1D4ED8", "#0F172A"}}},
		{Key: "location", Label: "Location", Kind: "map", Required: true},
		{Key: "floor_area", Label: "Floor area", Kind: "measurement", Required: true, Constraints: &models.Constraints{MinDecimal: "0", Scale: intPtr(2), Units: []string{"m2", "sqft"}}},
	}
	encoded, _ := json.Marshal(fields)
	client.Post(postTypesPath, url.Values{
		"label": {"Venue"}, "plural": {"Venues"}, "key": {"venues"}, "kind": {"collection"}, "fieldsJson": {string(encoded)},
	}).AssertValid()

	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + pt.ID
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	// Reject arbitrary CSS color, out-of-range coordinates, and disallowed measurement unit.
	badPayload, _ := json.Marshal(map[string]any{
		ids["title"]:       "Studio",
		ids["brand_color"]: "rgb(0,0,0)",
		ids["location"]:    map[string]any{"latitude": 95.0, "longitude": 10.0, "zoom": 30},
		ids["floor_area"]:  map[string]any{"value": "120.50", "unit": "km"},
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"badExtraFields0000001"}, "changesJson": {string(badPayload)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "brand_color", "location", "floor_area")

	// Reject off-palette hex color.
	offPalette, _ := json.Marshal(map[string]any{
		ids["title"]:       "Studio",
		ids["brand_color"]: "#ffffff",
		ids["location"]:    map[string]any{"latitude": -6.2088, "longitude": 106.8456, "zoom": 14},
		ids["floor_area"]:  map[string]any{"value": "120.50", "unit": "m2"},
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"offPaletteColor000001"}, "changesJson": {string(offPalette)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "brand_color")

	// Valid entry normalizes hex color to lowercase and preserves exact decimal + coordinates.
	goodPayload, _ := json.Marshal(map[string]any{
		ids["title"]:       "Studio Hall",
		ids["brand_color"]: "#1D4ED8",
		ids["location"]:    map[string]any{"latitude": -6.2088, "longitude": 106.8456, "zoom": 14},
		ids["floor_area"]:  map[string]any{"value": "120.50", "unit": "m2"},
	})
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"goodExtraFields000001"}, "changesJson": {string(goodPayload)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+ids["brand_color"], "#1d4ed8").
		AssertProp("entry.values."+ids["location"]+".zoom", 14).
		AssertProp("entry.values."+ids["floor_area"]+".value", "120.50").
		AssertProp("entry.values."+ids["floor_area"]+".unit", "m2")
}

func TestComputedFieldsReadOnlyAndRecalculation(t *testing.T) {
	client := tests.New(t)
	// Cyclic computed formulas must be rejected at schema save time.
	cyclic, _ := json.Marshal([]models.Field{
		{Key: "a", Label: "A", Kind: "computed", Constraints: &models.Constraints{Formula: "lower(b)"}},
		{Key: "b", Label: "B", Kind: "computed", Constraints: &models.Constraints{Formula: "upper(a)"}},
	})
	client.From(postTypesPath+"/create").Post(postTypesPath, url.Values{
		"label": {"Cycle"}, "plural": {"Cycles"}, "key": {"cycles"}, "kind": {"collection"}, "fieldsJson": {string(cyclic)},
	}).AssertInvalid("form")

	fields := []models.Field{
		{Key: "first_name", Label: "First name", Kind: "text", Required: true},
		{Key: "last_name", Label: "Last name", Kind: "text", Required: true},
		{Key: "full_name", Label: "Full name", Kind: "computed", Constraints: &models.Constraints{Formula: "concat(first_name, last_name)"}},
		{Key: "unit_price", Label: "Unit price", Kind: "decimal", Required: true},
		{Key: "quantity", Label: "Quantity", Kind: "integer", Required: true},
		{Key: "line_total", Label: "Line total", Kind: "computed", Constraints: &models.Constraints{Formula: "mul(unit_price, quantity)"}},
	}
	encoded, _ := json.Marshal(fields)
	client.Post(postTypesPath, url.Values{
		"label": {"Quote"}, "plural": {"Quotes"}, "key": {"quotes"}, "kind": {"collection"}, "fieldsJson": {string(encoded)},
	}).AssertValid()

	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + pt.ID
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	// Direct writes to computed fields are rejected.
	forged, _ := json.Marshal(map[string]any{
		ids["first_name"]: "Ada",
		ids["last_name"]:  "Lovelace",
		ids["full_name"]:  "Forged Name",
		ids["unit_price"]: "12.50",
		ids["quantity"]:   3,
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"forgedComputed0000001"}, "changesJson": {string(forged)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "full_name")

	// Server automatically computes exact concat and decimal product.
	valid, _ := json.Marshal(map[string]any{
		ids["first_name"]: "Ada",
		ids["last_name"]:  "Lovelace",
		ids["unit_price"]: "12.50",
		ids["quantity"]:   3,
	})
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"validComputed00000001"}, "changesJson": {string(valid)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+ids["full_name"], "Ada Lovelace").
		AssertProp("entry.values."+ids["line_total"], "37.50")
}
