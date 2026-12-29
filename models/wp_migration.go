package models

type WPMigrationSite struct {
	ID           string `db:"id" json:"id"`
	Name         string `db:"name" json:"name"`
	SourceKind   string `db:"source_kind" json:"sourceKind"`
	Installation string `db:"installation" json:"installation"`
	Prefix       string `db:"prefix" json:"prefix"`
	Timezone     string `db:"timezone" json:"timezone"`
	Status       string `db:"status" json:"status"`
	Creator      string `db:"creator" json:"creator"`
}

type WPMigrationRun struct {
	ID           string `db:"id" json:"id"`
	SiteID       string `db:"site_id" json:"siteId"`
	Mode         string `db:"mode" json:"mode"`
	Status       string `db:"status" json:"status"`
	Checkpoint   int    `db:"checkpoint" json:"checkpoint"`
	CreatedCount int    `db:"created_count" json:"createdCount"`
	UpdatedCount int    `db:"updated_count" json:"updatedCount"`
	SkippedCount int    `db:"skipped_count" json:"skippedCount"`
	ErrorCount   int    `db:"error_count" json:"errorCount"`
	Actor        string `db:"actor" json:"actor"`
	CreatedAt    string `json:"createdAt"`
}
