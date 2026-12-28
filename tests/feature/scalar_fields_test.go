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
