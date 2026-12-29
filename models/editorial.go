package models

type EditorialReview struct {
	ID         string `json:"id"`
	DocumentID string `json:"documentId"`
	Locale     string `json:"locale"`
	Stage      string `json:"stage"`
	Reviewer   string `json:"reviewer"`
	Note       string `json:"note"`
	UpdatedAt  string `json:"updatedAt"`
}

type EditorialComment struct {
	ID         string `json:"id"`
	DocumentID string `json:"documentId"`
	Locale     string `json:"locale"`
	Author     string `json:"author"`
	Body       string `json:"body"`
	Resolved   bool   `json:"resolved"`
	CreatedAt  string `json:"createdAt"`
}

type RevisionFieldDiff struct {
	FieldKey   string `json:"fieldKey"`
	Label      string `json:"label"`
	Changed    bool   `json:"changed"`
	LeftValue  string `json:"leftValue"`
	RightValue string `json:"rightValue"`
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
	Media      []BackupMedia       `json:"media"`
	Version    string              `json:"version"`
	ExportedAt string              `json:"exportedAt"`
	PostTypes  []PostType          `json:"postTypes"`
	Taxonomies []TaxonomyWithTerms `json:"taxonomies"`
	Menus      []SiteMenu          `json:"menus"`
	Redirects  []SiteRedirect      `json:"redirects"`
	Documents  []BackupDocument    `json:"documents"`
}
