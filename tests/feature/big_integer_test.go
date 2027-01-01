package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestBigIntegerRoundTrip(t *testing.T) {
	client := freshConcurrencyClient(t)
	const limit = "92233720368547758081234567890"
	scale := 1
	field := models.Field{Key: "balance", Label: "Balance", Kind: "bigint", Required: true}
	for _, bounds := range []models.Constraints{{MinDecimal: "1.0"}, {MaxDecimal: "1e3"}, {MinDecimal: "4", MaxDecimal: "3"}, {Scale: &scale}, {MaxDecimal: strings.Repeat("9", 64)}} {
		field.Constraints = &bounds
		fields, err := json.Marshal([]models.Field{field})
		if err != nil {
			t.Fatal(err)
		}
		client.From(postTypesPath+"/create").Post(postTypesPath, url.Values{"label": {"Ledger"}, "plural": {"Ledgers"}, "key": {"ledgers"}, "kind": {"collection"}, "fieldsJson": {string(fields)}}).AssertInvalid("form")
	}
	client.AssertDatabaseEmpty("post_types")
	field.Constraints = &models.Constraints{MinDecimal: "-" + limit, MaxDecimal: limit}
	pt := createAndActivateType(t, client, "Ledger", "Ledgers", "ledgers", "collection", "", "", []models.Field{field})
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"balance"}}); err != nil {
		t.Fatal(err)
	}
	base := "/dashboard/content/" + pt.ID
	id := pt.Fields[0].ID
	form := func(raw string, i int) url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {fmt.Sprintf("ledger-write-%d", i)}, "changesJson": {fmt.Sprintf(`{"%s":%s}`, id, raw)}, "clearJson": {"[]"}}
	}
	client.From(base+"/create").Post(base, form("null", 99)).AssertInvalidMessage("form", "Invalid field value.")
	for i, raw := range []string{`""`, `123`, `"1.0"`, `"-1.5"`, `"1e3"`, `" 1"`, `"+"`, `"92233720368547758081234567891"`, `"-92233720368547758081234567891"`} {
		client.From(base+"/create").Post(base, form(raw, i)).AssertInvalid("form", "balance")
	}
	client.AssertDatabaseEmpty("documents")
	for i, value := range []string{"-" + limit, "0", "+" + limit} {
		var entry models.Entry
		client.Post(base, form(fmt.Sprintf("%q", value), 100+i)).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entry", func(v models.Entry) bool { entry = v; return v.ID != "" }).Etc()
		})
		path := base + "/" + entry.ID
		client.NewBrowser().Get(path+"/edit").AssertOK().AssertProp("entry.values."+id, value)
		client.Post(path+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""}}).AssertRedirect(path + "/edit")
		client.NewBrowser().Get("/api/v2/ledgers/"+entry.ID).AssertOK().AssertJSONPath("data.balance", value)
	}
}
