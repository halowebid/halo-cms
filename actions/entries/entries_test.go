package entries

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestDraftChangesRejectInvalidValues(t *testing.T) {
	fields := []models.Field{{ID: "title", Kind: "text", Required: true}, {ID: "featured", Kind: "boolean"}, {ID: "area", Kind: "integer"}}
	for _, input := range []Input{
		{ChangesJSON: `{"missing":"x"}`, ClearJSON: `[]`},
		{ChangesJSON: `{"featured":"false"}`, ClearJSON: `[]`},
		{ChangesJSON: `{"area":1.5}`, ClearJSON: `[]`},
		{ChangesJSON: `{"title":null}`, ClearJSON: `[]`},
		{ChangesJSON: `{"title":"x"}`, ClearJSON: `["title"]`},
		{ChangesJSON: `{"title":"x","title":"y"}`, ClearJSON: `[]`},
	} {
		if _, err := applyChanges(fields, map[string]json.RawMessage{}, input); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("expected invalid input for %+v, got %v", input, err)
		}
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
