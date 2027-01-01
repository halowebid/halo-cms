package entries

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"

	"github.com/halowebid/halo-cms/models"
)

// Resolve operations against the locked draft before normal relation validation.
func relationChanges(field models.Field, previous, raw []byte) ([]byte, error) {
	invalid := &models.ValidationError{Message: "Fix the highlighted fields and try again.", Fields: models.FieldErrors{field.Key: {"Use set alone or connect and disconnect distinct entries with valid positions."}}}
	var ops map[string][]jsontext.Value
	if field.Constraints == nil || json.Unmarshal(raw, &ops) != nil || len(ops) == 0 {
		return nil, invalid
	}
	for key, list := range ops {
		if list == nil || len(list) > 100 || (key != "connect" && key != "disconnect" && key != "set") {
			return nil, invalid
		}
	}
	ids, err := relationIDs(field, previous)
	if err != nil {
		return nil, err
	}
	add := ops["connect"]
	if replacement, ok := ops["set"]; ok {
		if len(ops) != 1 {
			return nil, invalid
		}
		ids = nil
		add = replacement
	}
	seen := map[string]bool{}
	for _, item := range ops["disconnect"] {
		var id string
		if json.Unmarshal(item, &id) != nil || id == "" || seen[id] {
			return nil, invalid
		}
		at := slices.Index(ids, id)
		if at < 0 {
			return nil, invalid
		}
		ids = slices.Delete(ids, at, at+1)
		seen[id] = true
	}
	for _, item := range add {
		var link struct {
			ID       string         `json:"documentId"`
			Position jsontext.Value `json:"position"`
		}
		if item.Kind() == '"' {
			if json.Unmarshal(item, &link.ID) != nil {
				return nil, invalid
			}
		} else if json.Unmarshal(item, &link, json.RejectUnknownMembers(true)) != nil {
			return nil, invalid
		}
		if link.ID == "" || seen[link.ID] || slices.Contains(ids, link.ID) {
			return nil, invalid
		}
		seen[link.ID] = true
		at := len(ids)
		if link.Position != nil {
			at = relationPosition(ids, link.Position)
			if at < 0 || ops["set"] != nil {
				return nil, invalid
			}
		}
		ids = slices.Insert(ids, at, link.ID)
	}
	if field.Constraints.Cardinality == "many" {
		return json.Marshal(ids)
	}
	if len(ids) > 1 {
		return nil, invalid
	}
	if len(ids) == 0 {
		return []byte(`""`), nil
	}
	return json.Marshal(ids[0])
}

func relationPosition(ids []string, raw jsontext.Value) int {
	var position map[string]jsontext.Value
	if json.Unmarshal(raw, &position) != nil || len(position) != 1 {
		return -1
	}
	for key, value := range position {
		switch key {
		case "before", "after":
			var anchor string
			if json.Unmarshal(value, &anchor) != nil {
				return -1
			}
			at := slices.Index(ids, anchor)
			if at >= 0 && key == "after" {
				at++
			}
			return at
		case "start", "end":
			if string(value) != "true" {
				return -1
			}
			if key == "start" {
				return 0
			}
			return len(ids)
		}
	}
	return -1
}
