package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestScalarFieldsValidationAndUniqueness(t *testing.T) {
	client := tests.New(t)
	intPtr := func(v int) *int { return &v }
	int64Ptr := func(v int64) *int64 { return &v }
	fields := []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Constraints: &models.Constraints{MinLength: intPtr(2), MaxLength: intPtr(80)}},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Constraints: &models.Constraints{SourceKey: "title"}},
		{Key: "sku", Label: "SKU", Kind: "text", Unique: true, Constraints: &models.Constraints{Pattern: `^[0-9]{5}$`}},
		{Key: "email", Label: "Contact email", Kind: "email", Unique: true},
		{Key: "website", Label: "Website", Kind: "url"},
		{Key: "rating", Label: "Rating", Kind: "integer", Constraints: &models.Constraints{Min: int64Ptr(1), Max: int64Ptr(5)}},
		{Key: "weight", Label: "Weight", Kind: "decimal", Constraints: &models.Constraints{MinDecimal: "0", Scale: intPtr(3)}},
		{Key: "price", Label: "Price", Kind: "money", Required: true, Constraints: &models.Constraints{MinDecimal: "0", Scale: intPtr(2), Currencies: []string{"USD", "EUR"}}},
	}
	encodedFields, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{
		"label":      {"Listing"},
		"plural":     {"Listings"},
		"key":        {"listings"},
		"kind":       {"collection"},
		"fieldsJson": {string(encodedFields)},
	}).AssertValid().AssertInertia("post-types/edit")

	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + pt.ID
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID},
		"activeId":    {""},
	}).AssertValid().AssertRedirect(workspace)

	idByKey := map[string]string{}
	for _, f := range pt.Fields {
		idByKey[f.Key] = f.ID
	}

	// Reject invalid values at each specific field.
	badPayload, _ := json.Marshal(map[string]any{
		idByKey["title"]:   "A",
		idByKey["slug"]:    "dashboard",
		idByKey["sku"]:     "ABC",
		idByKey["email"]:   "not-an-email",
		idByKey["website"]: "javascript:alert(1)",
		idByKey["rating"]:  6,
		idByKey["weight"]:  "1.2345",
		idByKey["price"]:   map[string]string{"amount": "-5.00", "currency": "USD"},
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"badScalarValues000001"},
		"changesJson":    {string(badPayload)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "title", "slug", "sku", "email", "website", "rating", "weight", "price")
	client.AssertDatabaseCount("documents", 0)

	// Reject disallowed currency and excessive money scale.
	badCurrency, _ := json.Marshal(map[string]any{
		idByKey["title"]: "Camera",
		idByKey["slug"]:  "camera-pro",
		idByKey["price"]: map[string]string{"amount": "19.999", "currency": "GBP"},
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"badMoneyCurrency00001"},
		"changesJson":    {string(badCurrency)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "price")

	// Save valid entry preserving leading zeros in SKU and exact decimal/money values.
	goodPayload, _ := json.Marshal(map[string]any{
		idByKey["title"]:   "Camera Pro",
		idByKey["slug"]:    "camera-pro",
		idByKey["sku"]:     "00123",
		idByKey["email"]:   "Sales@Example.com",
		idByKey["website"]: "https://example.com/camera",
		idByKey["rating"]:  5,
		idByKey["weight"]:  "1.250",
		idByKey["price"]:   map[string]string{"amount": "1299.95", "currency": "USD"},
	})
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"goodScalarCreate00001"},
		"changesJson":    {string(goodPayload)},
		"clearJson":      {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+idByKey["sku"], "00123").
		AssertProp("entry.values."+idByKey["weight"], "1.250").
		AssertProp("entry.values."+idByKey["price"]+".amount", "1299.95").
		AssertProp("entry.values."+idByKey["price"]+".currency", "USD")

	var first models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { first = value; return value.ID != "" }).Etc()
	})

	// Reject duplicate slug and case-insensitive duplicate email on second entry.
	dupSlug, _ := json.Marshal(map[string]any{
		idByKey["title"]: "Other Camera",
		idByKey["slug"]:  "camera-pro",
		idByKey["price"]: map[string]string{"amount": "99.00", "currency": "EUR"},
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"dupSlugCreate00000001"},
		"changesJson":    {string(dupSlug)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "slug")

	dupEmail, _ := json.Marshal(map[string]any{
		idByKey["title"]: "Other Camera",
		idByKey["slug"]:  "other-camera",
		idByKey["email"]: "sales@example.com",
		idByKey["price"]: map[string]string{"amount": "99.00", "currency": "EUR"},
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"dupEmailCreate0000001"},
		"changesJson":    {string(dupEmail)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "email")

	// Duplicating omits unique/slug fields so it succeeds without collision.
	client.Post(workspace+"/"+first.ID+"/duplicates", url.Values{
		"schemaRevision": {pt.CandidateID},
		"expectedDraft":  {first.DraftID},
		"operationId":    {"dupListing00000000001"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertPropMissing("entry.values."+idByKey["slug"]).
		AssertPropMissing("entry.values."+idByKey["sku"]).
		AssertPropMissing("entry.values."+idByKey["email"]).
		AssertProp("entry.values."+idByKey["title"], "Camera Pro")

	// Trashing releases the slug; another entry claiming it blocks restoring the trashed entry.
	client.Post(workspace+"/"+first.ID+"/trash", url.Values{
		"schemaRevision": {pt.CandidateID},
		"expectedDraft":  {first.DraftID},
		"operationId":    {"trashListing000000001"},
	}).AssertValid().AssertRedirect(workspace)

	reclaimPayload, _ := json.Marshal(map[string]any{
		idByKey["title"]: "New Camera",
		idByKey["slug"]:  "camera-pro",
		idByKey["price"]: map[string]string{"amount": "49.00", "currency": "USD"},
	})
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"reclaimSlugCreate0001"},
		"changesJson":    {string(reclaimPayload)},
		"clearJson":      {"[]"},
	}).AssertValid()

	client.From(workspace+"/"+first.ID+"/edit").Post(workspace+"/"+first.ID+"/restore", url.Values{
		"schemaRevision": {pt.CandidateID},
		"expectedDraft":  {first.DraftID},
		"operationId":    {"restoreConflict000001"},
	}).AssertInvalid("form", "slug")
}

func TestDateChoiceAndJSONFields(t *testing.T) {
	client := tests.New(t)
	intPtr := func(v int) *int { return &v }
	fields := []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "event_date", Label: "Event date", Kind: "date", Constraints: &models.Constraints{MinDate: "2026-01-01", MaxDate: "2026-12-31"}},
		{Key: "doors_open", Label: "Doors open", Kind: "time"},
		{Key: "starts_at", Label: "Starts at", Kind: "datetime", Required: true},
		{Key: "ends_at", Label: "Ends at", Kind: "datetime", Constraints: &models.Constraints{NotBeforeField: "starts_at"}},
		{Key: "format", Label: "Format", Kind: "select", Required: true, Constraints: &models.Constraints{Options: []models.FieldOption{{Key: "online", Label: "Online"}, {Key: "in_person", Label: "In person"}}}},
		{Key: "level", Label: "Level", Kind: "radio", Constraints: &models.Constraints{Options: []models.FieldOption{{Key: "beginner", Label: "Beginner"}, {Key: "advanced", Label: "Advanced"}}}},
		{Key: "topics", Label: "Topics", Kind: "multiselect", Constraints: &models.Constraints{MinItems: intPtr(1), MaxItems: intPtr(2), Options: []models.FieldOption{{Key: "go", Label: "Go"}, {Key: "react", Label: "React"}, {Key: "cms", Label: "CMS"}}}},
		{Key: "perks", Label: "Perks", Kind: "checkbox_group", Constraints: &models.Constraints{Options: []models.FieldOption{{Key: "lunch", Label: "Lunch"}, {Key: "slides", Label: "Slides"}}}},
		{Key: "metadata", Label: "Metadata", Kind: "json", Constraints: &models.Constraints{JSONRoot: "object", MaxDepth: intPtr(3)}},
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{
		"label":      {"Workshop"},
		"plural":     {"Workshops"},
		"key":        {"workshops"},
		"kind":       {"collection"},
		"fieldsJson": {string(encoded)},
	}).AssertValid()

	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + pt.ID
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()

	idByKey := map[string]string{}
	for _, f := range pt.Fields {
		idByKey[f.Key] = f.ID
	}

	// Reject out-of-range date, bad time, DST gap datetime, unknown choice, too many selections, and non-object JSON.
	badPayload, _ := json.Marshal(map[string]any{
		idByKey["title"]:      "Spring Summit",
		idByKey["event_date"]: "2025-12-31",
		idByKey["doors_open"]: "25:99",
		idByKey["starts_at"]:  map[string]string{"value": "2026-03-08T02:30", "timezone": "America/New_York"},
		idByKey["format"]:     "hybrid",
		idByKey["topics"]:     []string{"go", "react", "cms"},
		idByKey["metadata"]:   "not-an-object",
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"badStructuredFields01"},
		"changesJson":    {string(badPayload)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "event_date", "doors_open", "starts_at", "format", "topics", "metadata")

	invalidCalendar, err := json.Marshal(map[string]interface{}{
		idByKey["title"]:      "Spring Summit",
		idByKey["event_date"]: "2026-02-29",
		idByKey["doors_open"]: "24:00",
		idByKey["starts_at"]:  map[string]string{"value": "2026-06-10T10:00+07:00", "timezone": "UTC"},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"invalidCalendarAndOffset"},
		"changesJson":    {string(invalidCalendar)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "event_date", "doors_open", "starts_at")
	client.AssertDatabaseEmpty("documents")

	// Reject end datetime before start datetime across timezones (10:00 UTC is after 10:00 Asia/Jakarta = 03:00 UTC).
	badOrder, _ := json.Marshal(map[string]any{
		idByKey["title"]:     "Timezone Check",
		idByKey["starts_at"]: map[string]string{"value": "2026-06-10T10:00", "timezone": "UTC"},
		idByKey["ends_at"]:   map[string]string{"value": "2026-06-10T10:00", "timezone": "Asia/Jakarta"},
		idByKey["format"]:    "online",
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"badEndBeforeStart0001"},
		"changesJson":    {string(badOrder)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "ends_at")

	// Reject deeply nested JSON exceeding maxDepth=3.
	deepJSON, _ := json.Marshal(map[string]any{
		idByKey["title"]:     "Deep JSON",
		idByKey["starts_at"]: map[string]string{"value": "2026-06-10T10:00", "timezone": "UTC"},
		idByKey["format"]:    "online",
		idByKey["metadata"]:  map[string]any{"a": map[string]any{"b": map[string]any{"c": 1}}},
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"badDeepJson0000000001"},
		"changesJson":    {string(deepJSON)},
		"clearJson":      {"[]"},
	}).AssertInvalid("form", "metadata")

	// Valid entry preserves exact calendar date, datetime+timezone, ordered selections, and JSON object.
	goodPayload, _ := json.Marshal(map[string]any{
		idByKey["title"]:      "Halo Workshop",
		idByKey["event_date"]: "2026-06-10",
		idByKey["doors_open"]: "09:30",
		idByKey["starts_at"]:  map[string]string{"value": "2026-06-10T10:00", "timezone": "Asia/Jakarta"},
		idByKey["ends_at"]:    map[string]string{"value": "2026-06-10T06:00", "timezone": "UTC"},
		idByKey["format"]:     "in_person",
		idByKey["level"]:      "beginner",
		idByKey["topics"]:     []string{"cms", "go"},
		idByKey["perks"]:      []string{"slides", "lunch"},
		idByKey["metadata"]:   map[string]any{"room": "A1", "capacity": 40},
	})
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"goodStructuredCreate1"},
		"changesJson":    {string(goodPayload)},
		"clearJson":      {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+idByKey["event_date"], "2026-06-10").
		AssertProp("entry.values."+idByKey["doors_open"], "09:30").
		AssertProp("entry.values."+idByKey["starts_at"]+".value", "2026-06-10T10:00").
		AssertProp("entry.values."+idByKey["starts_at"]+".timezone", "Asia/Jakarta").
		AssertProp("entry.values."+idByKey["topics"]+".0", "cms").
		AssertProp("entry.values."+idByKey["topics"]+".1", "go").
		AssertProp("entry.values."+idByKey["metadata"]+".room", "A1")
}
