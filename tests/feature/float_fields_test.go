package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestFloatAndDecimalRoundTrip(t *testing.T) {
	client := freshConcurrencyClient(t)
	scale := 2
	reading := models.Field{Key: "reading", Label: "Reading", Kind: "float", Required: true}
	for _, invalid := range []models.Constraints{{Scale: &scale}, {MinDecimal: "NaN"}, {MaxDecimal: "1e400"}, {MinDecimal: "1.2", MaxDecimal: "1.1"}} {
		reading.Constraints = &invalid
		raw, err := json.Marshal([]models.Field{reading})
		if err != nil {
			t.Fatal(err)
		}
		client.From(postTypesPath+"/create").Post(postTypesPath, url.Values{"label": {"Sample"}, "plural": {"Samples"}, "key": {"samples"}, "kind": {"collection"}, "fieldsJson": {string(raw)}}).AssertInvalid("form")
	}
	client.AssertDatabaseEmpty("post_types")
	reading.Constraints = &models.Constraints{MinDecimal: "-1.25", MaxDecimal: "2.75"}
	exact := models.Field{Key: "exact", Label: "Exact", Kind: "decimal", Required: true, Constraints: &models.Constraints{MinDecimal: "0", MaxDecimal: "9007199254740993.12", Scale: &scale}}
	pt := createAndActivateType(t, client, "Sample", "Samples", "samples", "collection", "", "", []models.Field{reading, exact})
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"reading", "exact"}}); err != nil {
		t.Fatal(err)
	}
	base := "/dashboard/content/" + pt.ID
	numberID, exactID := pt.Fields[0].ID, pt.Fields[1].ID
	form := func(number, decimal string, i int) url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {fmt.Sprintf("sample-value-%d", i)}, "changesJson": {fmt.Sprintf(`{"%s":%s,"%s":%q}`, numberID, number, exactID, decimal)}, "clearJson": {"[]"}}
	}
	for i, pair := range [][2]string{{`"abc"`, "abc"}, {`"1.2"`, "1.234"}, {"-1.26", "-0.01"}, {"2.76", "9007199254740993.13"}, {"1e400", "bad"}} {
		client.From(base+"/create").Post(base, form(pair[0], pair[1], i)).AssertInvalid("form", "reading", "exact")
	}
	client.AssertDatabaseEmpty("documents")
	const decimal = "9007199254740993.12"
	for i, value := range []float64{-1.25, 0, 0.125, 2.75} {
		var entry models.Entry
		client.Post(base, form(fmt.Sprint(value), decimal, 100+i)).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entry", func(v models.Entry) bool { entry = v; return v.ID != "" }).Etc()
		})
		path := base + "/" + entry.ID
		client.NewBrowser().Get(path+"/edit").AssertOK().AssertProp("entry.values."+numberID, value).AssertProp("entry.values."+exactID, decimal)
		client.Post(path+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""}}).AssertRedirect(path + "/edit")
		client.NewBrowser().Get("/api/v2/samples/"+entry.ID).AssertOK().AssertJSONPath("data.reading", value).AssertJSONPath("data.exact", decimal)
	}
}
