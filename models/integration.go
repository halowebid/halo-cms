package models

type APIToken struct {
	ID             string              `json:"id"`
	Name           string              `json:"name"`
	Description    string              `json:"description,omitempty"`
	Audience       string              `json:"audience"`
	TokenPrefix    string              `json:"tokenPrefix"`
	Scopes         []string            `json:"scopes"`
	Grants         map[string][]string `json:"grants,omitempty"`
	OwnerSubject   string              `json:"ownerSubject,omitempty"`
	AllowedTypes   []string            `json:"allowedTypes,omitempty"`
	AllowedLocales []string            `json:"allowedLocales,omitempty"`
	ExpiresAt      string              `json:"expiresAt,omitempty"`
	CreatedAt      string              `json:"createdAt"`
	LastUsedAt     string              `json:"lastUsedAt"`
	Revoked        bool                `json:"revoked"`
	Creator        string              `json:"creator"`
}

type Webhook struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	URL        string            `json:"url"`
	Events     []string          `json:"events"`
	TypeKeys   []string          `json:"typeKeys,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Enabled    bool              `json:"enabled"`
	LastStatus int               `json:"lastStatus"`
	LastError  string            `json:"lastError"`
}
