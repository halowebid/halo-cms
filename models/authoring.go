package models

import "encoding/json"

type SyncedBlock struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Locale            string          `json:"locale"`
	DraftPayload      json.RawMessage `json:"draftPayload"`
	PublishedPayload  json.RawMessage `json:"publishedPayload,omitempty"`
	DraftRevision     string          `json:"draftRevision"`
	PublishedRevision string          `json:"publishedRevision,omitempty"`
	Creator           string          `json:"creator"`
	UpdatedAt         string          `json:"updatedAt"`
}

type EditorialSuggestion struct {
	ID           string `json:"id"`
	DocumentID   string `json:"documentId"`
	Locale       string `json:"locale"`
	FieldID      string `json:"fieldId"`
	AnchorID     string `json:"anchorId,omitempty"`
	BaseRevision string `json:"baseRevision,omitempty"`
	Kind         string `json:"kind"`
	OriginalText string `json:"originalText"`
	ProposedText string `json:"proposedText"`
	Status       string `json:"status"`
	Author       string `json:"author"`
	ResolvedBy   string `json:"resolvedBy,omitempty"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type CollabSession struct {
	ID           string `json:"id"`
	DocumentID   string `json:"documentId"`
	Locale       string `json:"locale"`
	FieldID      string `json:"fieldId"`
	Actor        string `json:"actor"`
	Subject      string `json:"subject"`
	Role         string `json:"role"`
	BaseRevision string `json:"baseRevision,omitempty"`
	CursorPath   string `json:"cursorPath,omitempty"`
	ExpiresAt    string `json:"expiresAt"`
	Revoked      bool   `json:"revoked"`
}

type ParagraphConflict struct {
	ParagraphKey string `json:"paragraphKey"`
	BaseText     string `json:"baseText"`
	CurrentText  string `json:"currentText"`
	IncomingText string `json:"incomingText"`
}

type ParagraphMergeResult struct {
	Converged bool                `json:"converged"`
	Merged    map[string]string   `json:"merged"`
	Conflicts []ParagraphConflict `json:"conflicts,omitempty"`
}
