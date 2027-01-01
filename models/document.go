package models

import "encoding/json"

type Entry struct {
	Version          string                     `json:"version,omitempty"`
	ID               string                     `json:"id"`
	Title            string                     `json:"title"`
	Status           string                     `json:"status"`
	Locale           string                     `json:"locale,omitempty"`
	AvailableLocales []string                   `json:"availableLocales,omitempty"`
	TrashedLocales   []string                   `json:"trashedLocales,omitempty"`
	DraftID          string                     `json:"draftId"`
	TrashedDraftID   string                     `json:"trashedDraftId,omitempty"`
	PublishedID      string                     `json:"publishedId,omitempty"`
	PublishedAt      string                     `json:"publishedAt,omitempty"`
	FirstPublishedAt string                     `json:"firstPublishedAt,omitempty"`
	PublicationState string                     `json:"publicationState,omitempty"`
	Values           map[string]json.RawMessage `json:"values"`
}

type EntryRevision struct {
	ID        string                     `json:"id"`
	ParentID  string                     `json:"parentId"`
	Origin    string                     `json:"origin"`
	Actor     string                     `json:"actor"`
	CreatedAt string                     `json:"createdAt"`
	Current   bool                       `json:"current"`
	Values    map[string]json.RawMessage `json:"values"`
}
