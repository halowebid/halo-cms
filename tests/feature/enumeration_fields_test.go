package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestEnumerationSelectionAndRemoval(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	options := []models.FieldOption{{Key: "online", Label: "Online"}, {Key: "in_person", Label: "In person"}}
	pt := createAndActivateType(t, auth, "Session", "Sessions", "sessions", "collection", "", "", []models.Field{{Key: "format", Label: "Format", Kind: "select", Required: true, Constraints: &models.Constraints{Options: options}}})
	base := "/dashboard/content/" + pt.ID
	id := pt.Fields[0].ID
	form := func(op, raw string) url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {op}, "clearJson": {"[]"}, "changesJson": {fmt.Sprintf(`{"%s":%s}`, id, raw)}}
	}
	auth.From(base+"/create").Post(base, form("unknown-format", `"hybrid"`)).AssertInvalid("form", "format")
	auth.From(base+"/create").Post(base, form("null-format", `null`)).AssertInvalid("form")
	client.AssertDatabaseCount("documents", 0)
	var draft models.Entry
	read := func(props *webtest.JSON) {
		props.Where("entry", func(v models.Entry) bool { draft = v; return v.ID != "" && v.DraftID != "" }).Etc()
	}
	auth.From(base+"/create").Post(base, form("empty-format", `""`)).AssertInvalid("form", "format")
	auth.Post(base, form("initial-format", `"online"`)).AssertValid().AssertInertiaMatches(read)
	// Simulate a legacy draft. Current writes reject an empty required selection.
	if n, err := db.Table("content_revisions").WhereEq("id", draft.DraftID).Update(client.Context(), db.Values{"payload": fmt.Sprintf(`{"%s":""}`, id)}); err != nil || n != 1 {
		t.Fatalf("prepare legacy draft: rows=%d err=%v", n, err)
	}
	designer := postTypesPath + "/" + pt.ID
	definition := func() url.Values {
		fields, err := json.Marshal(pt.Fields)
		if err != nil {
			t.Fatal(err)
		}
		return url.Values{"label": {"Session"}, "plural": {"Sessions"}, "key": {"sessions"}, "kind": {"collection"}, "candidateId": {pt.CandidateID}, "activeId": {pt.CandidateID}, "fieldsJson": {string(fields)}}
	}
	path := base + "/" + draft.ID
	publish := func() url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {draft.DraftID}, "expectedPublished": {""}}
	}
	auth.From(path+"/edit").Post(path+"/publish", publish()).AssertInvalid("form", "format")
	for _, opt := range options {
		update := form("choose-"+opt.Key, fmt.Sprintf("%q", opt.Key))
		update.Set("expectedDraft", draft.DraftID)
		auth.Patch(path, update).AssertValid().AssertInertiaMatches(read)
		auth.Get(path+"/edit").AssertProp("entry.values."+id, opt.Key)
	}
	auth.Post(path+"/publish", publish()).AssertValid().AssertRedirect(path + "/edit")
	pt.Fields[0].Constraints.Options = options[:1]
	auth.From(designer+"/edit").Patch(designer, definition()).AssertInvalidMessage("form", "Existing choice option keys cannot be removed after activation.")
	auth.Get(path+"/edit").AssertProp("entry.values."+id, "in_person").AssertProp("entry.publishedId", draft.DraftID)
}
