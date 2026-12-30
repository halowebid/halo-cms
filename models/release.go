package models

const (
	ReleaseModeAllRequired  = "all_required"
	ReleaseModeAllowPartial = "allow_partial"

	ReleaseStatusPending = "pending"
	ReleaseStatusRunning = "running"
	ReleaseStatusDone    = "done"
	ReleaseStatusPartial = "partial"
	ReleaseStatusFailed  = "failed"

	ReleaseActionPublish   = "publish"
	ReleaseActionUnpublish = "unpublish"

	ReleaseOutcomePending     = "pending"
	ReleaseOutcomePublished   = "published"
	ReleaseOutcomeUnpublished = "unpublished"
	ReleaseOutcomeSkipped     = "skipped"
	ReleaseOutcomeFailed      = "failed"
)

type ReleaseItem struct {
	ID                string `json:"id"`
	ReleaseID         string `json:"releaseId"`
	TypeID            string `json:"typeId"`
	TypeKey           string `json:"typeKey,omitempty"`
	TypeLabel         string `json:"typeLabel,omitempty"`
	DocumentID        string `json:"documentId"`
	DocumentTitle     string `json:"documentTitle,omitempty"`
	Locale            string `json:"locale"`
	Action            string `json:"action"`
	UnpublishMode     string `json:"unpublishMode"`
	SchemaRevision    string `json:"schemaRevision"`
	ExpectedDraft     string `json:"expectedDraft"`
	ExpectedPublished string `json:"expectedPublished"`
	Outcome           string `json:"outcome"`
	OutcomeDetail     string `json:"outcomeDetail,omitempty"`
	Ready             bool   `json:"ready"`
	ReadinessReason   string `json:"readinessReason,omitempty"`
}

type Release struct {
	ID                 string        `json:"id"`
	Name               string        `json:"name"`
	Mode               string        `json:"mode"`
	Status             string        `json:"status"`
	Readiness          string        `json:"readiness"`
	ScheduledAt        string        `json:"scheduledAt,omitempty"`
	Timezone           string        `json:"timezone"`
	GroupNotifications bool          `json:"groupNotifications"`
	FailureReason      string        `json:"failureReason,omitempty"`
	PublishedCount     int           `json:"publishedCount"`
	UnpublishedCount   int           `json:"unpublishedCount"`
	SkippedCount       int           `json:"skippedCount"`
	Creator            string        `json:"creator"`
	ExecutedBy         string        `json:"executedBy,omitempty"`
	ExecutedAt         string        `json:"executedAt,omitempty"`
	UpdatedAt          string        `json:"updatedAt"`
	Items              []ReleaseItem `json:"items"`
}

type ReleaseAddResult struct {
	AddedCount     int           `json:"addedCount"`
	DuplicateCount int           `json:"duplicateCount"`
	Items          []ReleaseItem `json:"items"`
}
