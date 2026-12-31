package models

type AuditEntry struct {
	ID           string         `json:"id"`
	Event        string         `json:"event"`
	Actor        string         `json:"actor"`
	ResourceType string         `json:"resourceType"`
	ResourceID   string         `json:"resourceId"`
	Details      map[string]any `json:"details,omitempty"`
	CreatedAt    string         `json:"createdAt"`
}

type AuditPage struct {
	Items      []AuditEntry `json:"items"`
	Cutoff     string       `json:"cutoff"`
	NextCursor string       `json:"nextCursor,omitempty"`
	Done       bool         `json:"done"`
}
