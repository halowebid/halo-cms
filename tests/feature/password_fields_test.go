package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/webtest"
)

func TestWriteOnlyPasswordField(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	min, max := 10, 32
	pt := createAndActivateType(t, auth, "Locker", "Lockers", "lockers", "collection", "", "", []models.Field{{Key: "title", Label: "Title", Kind: "text"}, {Key: "passcode", Label: "Passcode", Kind: "password", Required: true, Constraints: &models.Constraints{MinLength: &min, MaxLength: &max}}})
	base := "/dashboard/content/" + pt.ID
	const secret = "private-fixture-2027"
	field := pt.Fields[1].ID
	var entry models.Entry
	read := func(p *webtest.JSON) {
		p.Where("entry", func(e models.Entry) bool { entry = e; return e.ID != "" }).Etc()
	}
	form := func(op string, values map[string]string) url.Values {
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		return url.Values{"operationId": {op}, "schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "changesJson": {string(raw)}, "clearJson": {"[]"}}
	}
	auth.From(base+"/create").Post(base, form("missing-password", map[string]string{})).AssertInvalid("form", "passcode")
	create := form("new-password", map[string]string{field: secret, pt.Fields[0].ID: "Public locker"})
	auth.Post(base, create).AssertValid().AssertDontSee(secret).AssertInertiaMatches(read)
	path := base + "/" + entry.ID
	type stored struct {
		Hash string `db:"password_hash"`
	}
	getHash := func() string {
		row, err := db.Table("document_passwords").WhereEq("document_id", entry.ID).WhereEq("field_id", field).First[stored](client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return row.Hash
	}
	original := getHash()
	if !hash.Check(secret, original) {
		t.Fatal("password was not hashed")
	}
	auth.Post(base, create).AssertValid()
	client.AssertDatabaseCount("documents", 1)
	auth.Get(path + "/edit").AssertDontSee(secret).AssertDontSee(original).AssertPropMissing("entry.values." + field)
	auth.From(path+"/edit").Patch(path, form("short-password", map[string]string{field: "short"})).AssertInvalid("form", "passcode")
	auth.Patch(path, form("empty-password", map[string]string{field: "", pt.Fields[0].ID: "Renamed"})).AssertValid().AssertInertiaMatches(read)
	auth.Patch(path, form("omit-password", map[string]string{pt.Fields[0].ID: "Public title"})).AssertValid().AssertInertiaMatches(read)
	if getHash() != original {
		t.Fatal("blank or omitted password replaced the original")
	}
	auth.Post(path+"/publish", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""}}).AssertValid().AssertRedirect(path + "/edit")
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"title", "passcode"}}); err != nil {
		t.Fatal(err)
	}
	client.NewBrowser().Get("/api/v2/lockers/" + entry.ID).AssertOK().AssertSee("Public title").AssertDontSee(secret).AssertDontSee(original)
	type snapshot struct {
		Payload string `db:"payload"`
	}
	for _, table := range []string{"content_revisions", "revision_projections"} {
		rows, err := db.Table(table).Get[snapshot](client.Context())
		if err != nil || len(rows) == 0 {
			t.Fatalf("%s: %v", table, err)
		}
		for _, row := range rows {
			var values map[string]json.RawMessage
			if err := json.Unmarshal([]byte(row.Payload), &values); err != nil {
				t.Fatal(err)
			}
			if _, ok := values[field]; ok {
				t.Fatalf("password in %s", table)
			}
		}
	}
}
