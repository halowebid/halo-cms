package models

const (
	TokenAudienceContent  = "content"
	TokenAudienceAdmin    = "admin"
	TokenAudienceTransfer = "transfer"
)

type DeliveryPolicy struct {
	TypeID         string            `json:"typeId"`
	TypeKey        string            `json:"typeKey,omitempty"`
	PublicRead     bool              `json:"publicRead"`
	AllowedFields  []string          `json:"allowedFields"`
	PrivateFields  []string          `json:"privateFields"`
	APIVersion     int               `json:"apiVersion"`
	KeyAliases     map[string]string `json:"keyAliases"`
	GraphQLEnabled bool              `json:"graphqlEnabled"`
	UpdatedAt      string            `json:"updatedAt,omitempty"`
}

type DeliverySettings struct {
	GraphQLEnabled   bool   `json:"graphqlEnabled"`
	OpenAPIPublic    bool   `json:"openapiPublic"`
	RecordAPIHistory bool   `json:"recordApiHistory"`
	MaxPageSize      int    `json:"maxPageSize"`
	MaxDepth         int    `json:"maxDepth"`
	MaxQueryCost     int    `json:"maxQueryCost"`
	UpdatedAt        string `json:"updatedAt,omitempty"`
}
