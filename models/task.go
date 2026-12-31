package models

type ScheduledTask struct {
	ID         string `json:"id"`
	Category   string `json:"category"`
	Name       string `json:"name"`
	TaskKind   string `json:"taskKind"`
	CronExpr   string `json:"cronExpr"`
	Timezone   string `json:"timezone"`
	StartsAt   string `json:"startsAt,omitempty"`
	EndsAt     string `json:"endsAt,omitempty"`
	Enabled    bool   `json:"enabled"`
	LastRunAt  string `json:"lastRunAt,omitempty"`
	LastStatus string `json:"lastStatus,omitempty"`
	LastError  string `json:"lastError,omitempty"`
	RunCount   int    `json:"runCount"`
	Creator    string `json:"creator"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}
