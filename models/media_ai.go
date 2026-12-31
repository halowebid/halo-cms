package models

const (
	MediaAIModeAuto     = "auto"
	MediaAIModeBackfill = "backfill"
	MediaAIModeExplicit = "explicit"

	MediaAIQueued      = "queued"
	MediaAIRunning     = "running"
	MediaAICompleted   = "completed"
	MediaAIInterrupted = "interrupted"
	MediaAISkipped     = "skipped"
	MediaAIFailed      = "failed"
)

type MediaAIJob struct {
	ID           string `json:"id"`
	AssetID      string `json:"assetId"`
	Mode         string `json:"mode"`
	Status       string `json:"status"`
	GeneratedAlt string `json:"generatedAlt,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
	Actor        string `json:"actor"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}
