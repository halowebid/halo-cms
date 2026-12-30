package models

type MenuItem struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	URL          string `json:"url"`
	OpenInNewTab bool   `json:"openInNewTab,omitempty"`
}

type SiteMenu struct {
	Revision string     `json:"revision,omitempty"`
	ID       string     `json:"id"`
	Key      string     `json:"key"`
	Name     string     `json:"name"`
	Location string     `json:"location"`
	Items    []MenuItem `json:"items"`
}

type SiteRedirect struct {
	ID         string `json:"id"`
	SourcePath string `json:"sourcePath"`
	TargetURL  string `json:"targetUrl"`
	StatusCode int    `json:"statusCode"`
	Enabled    bool   `json:"enabled"`
	Hits       int    `json:"hits"`
	Notes      string `json:"notes"`
}
