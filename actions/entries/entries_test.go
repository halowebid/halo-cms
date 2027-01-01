package entries

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestDraftChangesRejectInvalidValues(t *testing.T) {
	fields := []models.Field{
		{ID: "title", Key: "title", Label: "Title", Kind: "text", Required: true},
		{ID: "featured", Key: "featured", Label: "Featured", Kind: "boolean"},
		{ID: "area", Key: "area", Label: "Area", Kind: "integer"},
	}
	pt := models.PostType{Key: "test", Fields: fields}
	scope := models.FullAccess("test")
	for _, input := range []Input{
		{ChangesJSON: `{"missing":"x"}`, ClearJSON: `[]`},
		{ChangesJSON: `{"title":"House","featured":"false"}`, ClearJSON: `[]`},
		{ChangesJSON: `{"title":"House","area":1.5}`, ClearJSON: `[]`},
		{ChangesJSON: `{"title":null}`, ClearJSON: `[]`},
		{ChangesJSON: `{"title":"x"}`, ClearJSON: `["title"]`},
		{ChangesJSON: `{"title":"x","title":"y"}`, ClearJSON: `[]`},
		{ChangesJSON: `{}`, ClearJSON: `[]`},
		{ChangesJSON: `{"title":"   "}`, ClearJSON: `[]`},
	} {
		if _, err := applyChanges(pt, scope, map[string]json.RawMessage{}, input, "", false, nil); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("expected invalid input for %+v, got %v", input, err)
		}
	}
	existing := map[string]json.RawMessage{"title": json.RawMessage(`"House"`)}
	if _, err := applyChanges(pt, scope, existing, Input{ChangesJSON: `{}`, ClearJSON: `["title"]`}, "", false, nil); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("expected clearing required field to fail, got %v", err)
	}
	requiredFlags := models.PostType{Key: "flags", Fields: []models.Field{
		{ID: "active", Key: "active", Label: "Active", Kind: "boolean", Required: true},
		{ID: "count", Key: "count", Label: "Count", Kind: "integer", Required: true},
	}}
	got, err := applyChanges(requiredFlags, scope, map[string]json.RawMessage{}, Input{ChangesJSON: `{"active":false,"count":0}`, ClearJSON: `[]`}, "", false, nil)
	if err != nil {
		t.Fatalf("false and zero must satisfy required fields, got %v", err)
	}
	if string(got["active"]) != "false" || string(got["count"]) != "0" {
		t.Fatalf("unexpected values: %+v", got)
	}
}

func TestRetryFingerprintBindsCommand(t *testing.T) {
	input := Input{SchemaRevision: "schema", OperationID: "operation", ChangesJSON: `{"title":"one"}`, ClearJSON: `[]`}
	original := commandFingerprint("actor", "type", "", "create", input)
	if original != commandFingerprint("actor", "type", "", "create", input) {
		t.Fatal("identical retry changed fingerprint")
	}
	input.ChangesJSON = `{"title":"two"}`
	if original == commandFingerprint("actor", "type", "", "create", input) || original == commandFingerprint("other", "type", "", "create", input) {
		t.Fatal("different command reused fingerprint")
	}
}
