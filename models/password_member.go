package models

import (
	"context"

	gonanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	MemberActive   = "active"
	MemberInactive = "in_trash"
)

type PasswordMember struct {
	Status    string `db:"status"`
	AccessKey string `db:"access_key"`
}

func FindPasswordMember(ctx context.Context, userID string) (PasswordMember, error) {
	return db.Table("cms_password_members").WhereEq("user_id", userID).First[PasswordMember](ctx)
}

func CreatePasswordMember(ctx context.Context, user User) error {
	return CreatePasswordMemberWithRole(ctx, user, "")
}

func CreatePasswordMemberWithRole(ctx context.Context, user User, roleID string) error {
	key, err := gonanoid.New()
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &user); err != nil {
			return err
		}
		if err := db.Table("cms_password_members").Insert(ctx, db.Values{"user_id": user.ID, "status": MemberActive, "access_key": key}); err != nil {
			return err
		}
		if roleID == "" {
			return nil
		}
		_, err := AssignRole(ctx, user.ID, roleID)
		return err
	})
}

func UpdatePasswordMember(ctx context.Context, userID, name, status string) error {
	key, err := gonanoid.New()
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		member, err := FindPasswordMember(ctx, userID)
		if err != nil {
			return err
		}
		user, err := model.Find[User](ctx, userID)
		if err != nil {
			return err
		}
		if err := model.Update(ctx, &user, db.Values{"name": name}); err != nil {
			return err
		}
		if member.Status == status {
			return nil
		}
		_, err = db.Table("cms_password_members").WhereEq("user_id", userID).
			Update(ctx, db.Values{"status": status, "access_key": key})
		return err
	})
}
