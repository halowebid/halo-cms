package models

const (
	TranslationJobQueued        = "queued"
	TranslationJobRunning       = "running"
	TranslationJobCompleted     = "completed"
	TranslationJobPartialFailed = "partial_failed"
	TranslationJobFailed        = "failed"

	SchemaProposalPending   = "pending"
	SchemaProposalConfirmed = "confirmed"
	SchemaProposalCancelled = "cancelled"
	SchemaProposalFailed    = "failed"
)

type PersistedSchemaProposal struct {
	ID            string  `json:"id"`
	Prompt        string  `json:"prompt"`
	Label         string  `json:"label"`
	Plural        string  `json:"plural"`
	Key           string  `json:"key"`
	Kind          string  `json:"kind"`
	Fields        []Field `json:"fields"`
	Status        string  `json:"status"`
	CreatedTypeID string  `json:"createdTypeId,omitempty"`
	ErrorMessage  string  `json:"errorMessage,omitempty"`
	Actor         string  `json:"actor"`
	ConfirmedBy   string  `json:"confirmedBy,omitempty"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

type TranslationLocaleProgress struct {
	Locale  string `json:"locale"`
	Status  string `json:"status"`
	DraftID string `json:"draftId,omitempty"`
	Error   string `json:"error,omitempty"`
}

type TranslationJob struct {
	ID            string                      `json:"id"`
	TypeID        string                      `json:"typeId"`
	DocumentID    string                      `json:"documentId"`
	SourceLocale  string                      `json:"sourceLocale"`
	TargetLocales []string                    `json:"targetLocales"`
	Status        string                      `json:"status"`
	Progress      []TranslationLocaleProgress `json:"progress"`
	Actor         string                      `json:"actor"`
	CreatedAt     string                      `json:"createdAt"`
	UpdatedAt     string                      `json:"updatedAt"`
}
