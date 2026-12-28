package models

import "encoding/json"

type Entry struct {
	ID               string                     `json:"id"`
	Title            string                     `json:"title"`
	Status           string                     `json:"status"`
	Locale           string                     `json:"locale,omitempty"`
	AvailableLocales []string                   `json:"availableLocales,omitempty"`
	DraftID          string                     `json:"draftId"`
	Values           map[string]json.RawMessage `json:"values"`
}
