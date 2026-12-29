package models

type APIToken struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	TokenPrefix string   `json:"tokenPrefix"`
	Scopes      []string `json:"scopes"`
	LastUsedAt  string   `json:"lastUsedAt"`
	Revoked     bool     `json:"revoked"`
	Creator     string   `json:"creator"`
}

type Webhook struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	URL        string   `json:"url"`
	Events     []string `json:"events"`
	Enabled    bool     `json:"enabled"`
	LastStatus int      `json:"lastStatus"`
	LastError  string   `json:"lastError"`
}
