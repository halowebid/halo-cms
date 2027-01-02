package migrations

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addUniqueRoleNames(ctx context.Context) error {
	roles, err := db.Table("cms_roles").Select("id", "name").Get[struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}](ctx)
	if err != nil {
		return err
	}
	names := make(map[string]string, len(roles))
	for _, role := range roles {
		name := strings.ToLower(strings.TrimSpace(role.Name))
		if other, exists := names[name]; exists {
			return fmt.Errorf("roles %s and %s have the same name; rename one before upgrading", other, role.ID)
		}
		names[name] = role.ID
	}
	hasColumn, err := schema.HasColumn(ctx, "cms_roles", "name_digest")
	if err != nil {
		return err
	}
	if !hasColumn {
		if err := schema.Alter(ctx, "cms_roles", func(table *schema.Blueprint) { table.String("name_digest").Length(64).Default("") }); err != nil {
			return err
		}
	}
	for name, id := range names {
		if _, err := db.Table("cms_roles").WhereEq("id", id).Update(ctx, db.Values{"name_digest": fmt.Sprintf("%x", sha256.Sum256([]byte(name)))}); err != nil {
			return err
		}
	}
	indexed, err := schema.HasIndex(ctx, "cms_roles", "name_digest")
	if err != nil || indexed {
		return err
	}
	return schema.Alter(ctx, "cms_roles", func(table *schema.Blueprint) { table.Unique("name_digest") })
}
