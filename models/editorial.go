package models

type EditorialReview struct {
	ID         string `json:"id"`
	DocumentID string `json:"documentId"`
	Locale     string `json:"locale"`
	WorkflowID string `json:"workflowId,omitempty"`
	Stage      string `json:"stage"`
	Reviewer   string `json:"reviewer"`
	Assignee   string `json:"assignee"`
	Note       string `json:"note"`
	UpdatedAt  string `json:"updatedAt"`
}

type ReviewStage struct {
	Key                 string `json:"key"`
	Name                string `json:"name"`
	Color               string `json:"color"`
	RequirePublishRight bool   `json:"requirePublishRight"`
}

type ReviewWorkflow struct {
	ID                   string        `json:"id"`
	Name                 string        `json:"name"`
	RequiredPublishStage string        `json:"requiredPublishStage"`
	Stages               []ReviewStage `json:"stages"`
	TypeIDs              []string      `json:"typeIds"`
	UpdatedAt            string        `json:"updatedAt,omitempty"`
}

type StaffAssignee struct {
	Subject string `json:"subject"`
	Name    string `json:"name"`
	Email   string `json:"email"`
}

type EditorialComment struct {
	ID         string `json:"id"`
	DocumentID string `json:"documentId"`
	Locale     string `json:"locale"`
	FieldID    string `json:"fieldId,omitempty"`
	AnchorID   string `json:"anchorId,omitempty"`
	QuoteText  string `json:"quoteText,omitempty"`
	Placed     bool   `json:"placed"`
	Author     string `json:"author"`
	Body       string `json:"body"`
	Resolved   bool   `json:"resolved"`
	CreatedAt  string `json:"createdAt"`
}

type RevisionRowDiff struct {
	RowID      string `json:"rowId"`
	Status     string `json:"status"`
	LeftIndex  int    `json:"leftIndex"`
	RightIndex int    `json:"rightIndex"`
	LeftValue  string `json:"leftValue,omitempty"`
	RightValue string `json:"rightValue,omitempty"`
}

type RevisionFieldDiff struct {
	FieldID    string            `json:"fieldId,omitempty"`
	FieldKey   string            `json:"fieldKey"`
	LeftKey    string            `json:"leftKey,omitempty"`
	RightKey   string            `json:"rightKey,omitempty"`
	Label      string            `json:"label"`
	LeftLabel  string            `json:"leftLabel,omitempty"`
	RightLabel string            `json:"rightLabel,omitempty"`
	Renamed    bool              `json:"renamed,omitempty"`
	Changed    bool              `json:"changed"`
	LeftValue  string            `json:"leftValue"`
	RightValue string            `json:"rightValue"`
	Rows       []RevisionRowDiff `json:"rows,omitempty"`
}

type RevisionDiff struct {
	LeftRevisionID  string              `json:"leftRevisionId"`
	RightRevisionID string              `json:"rightRevisionId"`
	Fields          []RevisionFieldDiff `json:"fields"`
}

type BackupDocument struct {
	ID      string         `json:"id"`
	TypeID  string         `json:"typeId"`
	Title   string         `json:"title"`
	Status  string         `json:"status"`
	Locale  string         `json:"locale"`
	DraftID string         `json:"draftId"`
	Values  map[string]any `json:"values"`
}

type BackupMedia struct {
	ID        string `db:"id" json:"id"`
	Filename  string `db:"filename" json:"filename"`
	MimeType  string `db:"mime_type" json:"mimeType"`
	SizeBytes int64  `db:"size_bytes" json:"sizeBytes"`
	SHA256    string `db:"sha256" json:"sha256"`
}

type BackupBundle struct {
	Media      []BackupMedia    `json:"media"`
	Version    string           `json:"version"`
	ExportedAt string           `json:"exportedAt"`
	PostTypes  []PostType       `json:"postTypes"`
	Menus      []SiteMenu       `json:"menus"`
	Redirects  []SiteRedirect   `json:"redirects"`
	Documents  []BackupDocument `json:"documents"`
}
