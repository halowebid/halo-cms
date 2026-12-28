package models

import "encoding/json"

type Entry struct {
	ID      string                     `json:"id"`
	Title   string                     `json:"title"`
	Status  string                     `json:"status"`
	DraftID string                     `json:"draftId"`
	Values  map[string]json.RawMessage `json:"values"`
}
