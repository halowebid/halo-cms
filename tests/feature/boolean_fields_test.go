package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestBooleanDefaultsAndClears(t *testing.T) {
	client := freshConcurrencyClient(t)
	yes, no := true, false
	pt := createAndActivateType(t, client, "Notice", "Notices", "notices", "collection", "", "", []models.Field{
		{Key: "visible", Label: "Visible", Kind: "boolean", Required: true, BooleanDefault: &yes},
		{Key: "pinned", Label: "Pinned", Kind: "boolean", BooleanDefault: &no},
		{Key: "featured", Label: "Featured", Kind: "boolean"},
	})
	base := "/dashboard/content/" + pt.ID
	visible, pinned, featured := pt.Fields[0].ID, pt.Fields[1].ID, pt.Fields[2].ID
	form := func(op, draft, changes, clear string) url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {op}, "expectedDraft": {draft}, "changesJson": {changes}, "clearJson": {clear}}
	}
	client.From(base+"/create").Post(base, form("invalid-boolean", "", fmt.Sprintf(`{"%s":"false"}`, visible), "[]")).AssertInvalid("form", "visible")
	var entry models.Entry
	read := func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool { entry = v; return v.ID != "" }).Etc()
	}
	client.Post(base, form("omit-booleans", "", "{}", "[]")).AssertValid().AssertInertiaMatches(read)
	path := base + "/" + entry.ID
	client.NewBrowser().Get(path+"/edit").AssertProp("entry.values."+visible, true).AssertProp("entry.values."+pinned, false)
	if _, exists := entry.Values[featured]; exists {
		t.Fatal("missing boolean became false")
	}
	client.Patch(path, form("explicit-false", entry.DraftID, fmt.Sprintf(`{"%s":false}`, visible), fmt.Sprintf(`["%s"]`, pinned))).AssertValid().AssertInertiaMatches(read)
	client.NewBrowser().Get(path+"/edit").AssertProp("entry.values."+visible, false).AssertInertiaMatches(read)
	if _, exists := entry.Values[pinned]; exists {
		t.Fatal("cleared boolean regained its default")
	}
	client.Post(path+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""}}).AssertRedirect(path + "/edit")
}
