package models

const (
	TranslationJobQueued        = "queued"
	TranslationJobRunning       = "running"
	TranslationJobCompleted     = "completed"
	TranslationJobPartialFailed = "partial_failed"
	TranslationJobFailed        = "failed"
)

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
