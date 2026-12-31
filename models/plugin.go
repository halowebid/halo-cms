package models

type PluginEntries struct {
	Admin     string `json:"admin,omitempty"`
	Server    string `json:"server,omitempty"`
	Converter string `json:"converter,omitempty"`
}

type PluginDependencies struct {
	Required map[string]string `json:"required,omitempty"`
	Optional map[string]string `json:"optional,omitempty"`
}

type PluginNodeContribution struct {
	Type             string `json:"type"`
	SchemaVersion    int    `json:"schemaVersion"`
	Renderer         string `json:"renderer"`
	HistoricalReader string `json:"historicalReader"`
}

type PluginRouteContribution struct {
	Method             string `json:"method"`
	Path               string `json:"path"`
	Auth               string `json:"auth,omitempty"`
	Handler            string `json:"handler,omitempty"`
	RequiredPermission string `json:"requiredPermission,omitempty"`
}

type PluginAdminMenuItem struct {
	ID                 string            `json:"id"`
	Label              string            `json:"label"`
	Translations       map[string]string `json:"translations,omitempty"`
	Path               string            `json:"path"`
	RequiredPermission string            `json:"requiredPermission,omitempty"`
}

type PluginWidgetContribution struct {
	ID                 string            `json:"id"`
	Title              string            `json:"title"`
	Translations       map[string]string `json:"translations,omitempty"`
	RequiredPermission string            `json:"requiredPermission,omitempty"`
}

type PluginDocumentAction struct {
	ID                 string            `json:"id"`
	Label              string            `json:"label"`
	Translations       map[string]string `json:"translations,omitempty"`
	Handler            string            `json:"handler,omitempty"`
	RequiredPermission string            `json:"requiredPermission,omitempty"`
}

type PluginCustomField struct {
	Key          string            `json:"key"`
	Label        string            `json:"label"`
	Translations map[string]string `json:"translations,omitempty"`
	ValueType    string            `json:"valueType,omitempty"`
}

type PluginContributions struct {
	Nodes            []PluginNodeContribution   `json:"nodes,omitempty"`
	WordPressBlocks  []string                   `json:"wordpressBlocks,omitempty"`
	Commands         []string                   `json:"commands,omitempty"`
	Routes           []PluginRouteContribution  `json:"routes,omitempty"`
	AdminMenuItems   []PluginAdminMenuItem      `json:"adminMenuItems,omitempty"`
	DashboardWidgets []PluginWidgetContribution `json:"dashboardWidgets,omitempty"`
	DocumentActions  []PluginDocumentAction     `json:"documentActions,omitempty"`
	CustomFields     []PluginCustomField        `json:"customFields,omitempty"`
}

type PluginManifest struct {
	ManifestVersion int                 `json:"manifestVersion"`
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Version         string              `json:"version"`
	SDK             string              `json:"sdk"`
	Entries         PluginEntries       `json:"entries,omitempty"`
	Dependencies    PluginDependencies  `json:"dependencies,omitempty"`
	Capabilities    []string            `json:"capabilities,omitempty"`
	Contributes     PluginContributions `json:"contributes,omitempty"`
}

type InstalledPlugin struct {
	ID                   string         `json:"id"`
	Name                 string         `json:"name"`
	Version              string         `json:"version"`
	SDKRange             string         `json:"sdkRange"`
	Manifest             PluginManifest `json:"manifest"`
	ApprovedCapabilities []string       `json:"approvedCapabilities"`
	PendingCapabilities  []string       `json:"pendingCapabilities"`
	Enabled              bool           `json:"enabled"`
	ServerWorkerEnabled  bool           `json:"serverWorkerEnabled"`
	Status               string         `json:"status"`
	LastError            string         `json:"lastError,omitempty"`
	InstalledBy          string         `json:"installedBy"`
	UpdatedAt            string         `json:"updatedAt,omitempty"`
}

type EmailTemplate struct {
	Key       string `json:"key"`
	Subject   string `json:"subject"`
	TextBody  string `json:"textBody"`
	HTMLBody  string `json:"htmlBody"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}
