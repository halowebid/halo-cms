package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	gonanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/db"
)

const MemberPending = "pending"

type OIDCMember struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	AccessKey string `db:"access_key" json:"-"`
}

func FindOIDCMember(ctx context.Context, subject string) (OIDCMember, error) {
	return db.Table("cms_oidc_members").WhereEq("subject_key", oidcSubjectKey(subject)).First[OIDCMember](ctx)
}

func OIDCRequest(ctx context.Context, id string) (OIDCMember, error) {
	return db.Table("cms_oidc_members").WhereEq("id", id).First[OIDCMember](ctx)
}

func RequestOIDCAccess(ctx context.Context, subject string) (OIDCMember, error) {
	member, err := FindOIDCMember(ctx, subject)
	if !db.IsNotFound(err) {
		return member, err
	}
	id, err := gonanoid.New()
	if err != nil {
		return OIDCMember{}, err
	}
	member = OIDCMember{ID: id, Status: MemberPending}
	err = db.Table("cms_oidc_members").Insert(ctx, db.Values{
		"id": id, "subject_key": oidcSubjectKey(subject), "status": MemberPending, "access_key": "",
	})
	if db.IsUniqueViolation(err) {
		return FindOIDCMember(ctx, subject)
	}
	return member, err
}

func SetOIDCMemberAccess(ctx context.Context, id, status string) error {
	member, err := OIDCRequest(ctx, id)
	if err != nil || member.Status == status {
		return err
	}
	key, err := gonanoid.New()
	if err != nil {
		return err
	}
	_, err = db.Table("cms_oidc_members").WhereEq("id", id).Update(ctx, db.Values{"status": status, "access_key": key})
	return err
}

func oidcSubjectKey(subject string) string {
	// Keep subject matching case-sensitive on every database.
	digest := sha256.Sum256([]byte(subject))
	return hex.EncodeToString(digest[:])
}
