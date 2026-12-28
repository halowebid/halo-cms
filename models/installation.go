package models

import (
	"context"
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

type Installation struct {
	AuthMode    AuthMode `db:"auth_mode"`
	AdminUserID *string  `db:"admin_user_id"`
	OIDCSubject *string  `db:"oidc_subject"`
}

const installationID = "cms"

func InstalledCMS(ctx context.Context) (Installation, error) {
	return db.Table("cms_installation").Where("id", "=", installationID).First[Installation](ctx)
}

func (i Installation) Save(ctx context.Context) error {
	return db.Table("cms_installation").Insert(ctx, db.Values{
		"id": installationID, "auth_mode": i.AuthMode,
		"admin_user_id": i.AdminUserID, "oidc_subject": i.OIDCSubject,
	})
}
