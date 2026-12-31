package models

type SchemaFolder struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parentId"`
}

type PostTypeLayout struct {
	TypeID               string            `json:"typeId"`
	ListColumns          []string          `json:"listColumns"`
	DefaultSort          string            `json:"defaultSort"`
	PageSize             int               `json:"pageSize"`
	RelationDisplayField string            `json:"relationDisplayField,omitempty"`
	FieldWidths          map[string]string `json:"fieldWidths"`
	UpdatedBy            string            `json:"updatedBy,omitempty"`
	UpdatedAt            string            `json:"updatedAt,omitempty"`
}
