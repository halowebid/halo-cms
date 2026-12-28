package models

import (
	"context"
	"encoding/json"
	"errors"

	"go.laravel.com/db"
)

type AuthMode string

const (
	AuthLaravel AuthMode = "on"
	AuthOIDC    AuthMode = "oidc"
	AuthOff     AuthMode = "off"
)

func ParseAuthMode(value string) (AuthMode, error) {
	switch value {
	case "", "default", "on":
		return AuthLaravel, nil
	case "oidc", "true":
		return AuthOIDC, nil
	case "off", "false":
		return AuthOff, nil
	default:
		return "", errors.New("AUTH_MODE must be on, default, oidc, off, or false (true is a legacy alias for oidc)")
	}
}

type SiteSettings struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	Timezone string `json:"timezone"`
}

type Installation struct {
	SiteSettingsJSON *string  `db:"site_settings"`
	AuthMode         AuthMode `db:"auth_mode"`
	AdminUserID      *string  `db:"admin_user_id"`
	OIDCSubject      *string  `db:"oidc_subject"`
}

const installationID = "cms"

func InstalledCMS(ctx context.Context) (Installation, error) {
	query := db.Table("cms_installation").Where("id", "=", installationID)
	installed, err := query.First[Installation](ctx)
	if err == nil || db.IsNotFound(err) {
		return installed, err
	}
	// Installations created before site settings remain accessible before migration.
	ready, checkErr := db.From(ctx).Writer().Schema().HasColumn(ctx, "cms_installation", "site_settings")
	if checkErr != nil || ready {
		return installed, err
	}
	legacy, legacyErr := query.First[struct {
		AuthMode    AuthMode `db:"auth_mode"`
		AdminUserID *string  `db:"admin_user_id"`
		OIDCSubject *string  `db:"oidc_subject"`
	}](ctx)
	return Installation{AuthMode: legacy.AuthMode, AdminUserID: legacy.AdminUserID, OIDCSubject: legacy.OIDCSubject}, legacyErr
}

func (i Installation) Settings() SiteSettings {
	var site SiteSettings
	if i.SiteSettingsJSON != nil {
		if json.Unmarshal([]byte(*i.SiteSettingsJSON), &site) != nil {
			return SiteSettings{}
		}
	}
	return site
}

func (site SiteSettings) Update(ctx context.Context) error {
	encoded, err := json.Marshal(site)
	if err != nil {
		return err
	}
	_, err = db.Table("cms_installation").WhereEq("id", installationID).Update(ctx, db.Values{"site_settings": string(encoded)})
	return err
}

func (i Installation) Save(ctx context.Context, site ...SiteSettings) error {
	values := db.Values{
		"id": installationID, "auth_mode": i.AuthMode,
		"admin_user_id": i.AdminUserID, "oidc_subject": i.OIDCSubject,
	}
	if len(site) > 0 {
		encoded, err := json.Marshal(site[0])
		if err != nil {
			return err
		}
		values["site_settings"] = string(encoded)
	}
	return db.Table("cms_installation").Insert(ctx, values)
}
