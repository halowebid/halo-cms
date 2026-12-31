package models

type Locale struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type AffectedLocaleType struct {
	TypeID    string `json:"typeId"`
	Key       string `json:"key"`
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
}

type LocaleDeleteImpact struct {
	Code                 string               `json:"code"`
	IsDefault            bool                 `json:"isDefault"`
	BlockedReason        string               `json:"blockedReason,omitempty"`
	AffectedTypes        []AffectedLocaleType `json:"affectedTypes"`
	AffectedVariantCount int                  `json:"affectedVariantCount"`
	AffectedLinkCount    int                  `json:"affectedLinkCount"`
	SurvivingLocales     []string             `json:"survivingLocales"`
}
