package models

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var (
	ErrForbidden     = errors.New("forbidden")
	roleKeyPattern   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	deniedFieldRegex = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}\.[a-z][a-z0-9_]{0,63}$`)
)

type Role struct {
	ID             string   `json:"id"`
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	DesignTypes    bool     `json:"designTypes"`
	ActivateTypes  bool     `json:"activateTypes"`
	ManageContent  bool     `json:"manageContent"`
	PublishContent bool     `json:"publishContent"`
	ContentScope   string   `json:"contentScope"`
	AllowedTypes   []string `json:"allowedTypes"`
	DeniedFields   []string `json:"deniedFields"`
}

type roleRow struct {
	ID             string `db:"id"`
	Key            string `db:"role_key"`
	Name           string `db:"name"`
	DesignTypes    bool   `db:"design_types"`
	ActivateTypes  bool   `db:"activate_types"`
	ManageContent  bool   `db:"manage_content"`
	PublishContent bool   `db:"publish_content"`
	ContentScope   string `db:"content_scope"`
	AllowedTypes   string `db:"allowed_types"`
	DeniedFields   string `db:"denied_fields"`
}

type RoleAssignment struct {
	ID      string `db:"id" json:"id"`
	Subject string `db:"subject" json:"subject"`
	RoleID  string `db:"role_id" json:"roleId"`
}

type AccessScope struct {
	Actor             string
	FullAdmin         bool
	CanDesignTypes    bool
	CanActivateTypes  bool
	CanManageContent  bool
	CanPublishContent bool
	OwnContentOnly    bool
	AllowedTypes      map[string]bool
	DeniedFields      map[string]bool
}

func FullAccess(actor string) AccessScope {
	return AccessScope{
		Actor:             actor,
		FullAdmin:         true,
		CanDesignTypes:    true,
		CanActivateTypes:  true,
		CanManageContent:  true,
		CanPublishContent: true,
	}
}

func (s AccessScope) CanAccessType(typeKey string) bool {
	if s.FullAdmin {
		return true
	}
	if !s.CanManageContent {
		return false
	}
	if s.AllowedTypes == nil {
		return true
	}
	return s.AllowedTypes[typeKey]
}

func (s AccessScope) CanAccessField(typeKey, fieldKey string) bool {
	if s.FullAdmin {
		return true
	}
	if !s.CanAccessType(typeKey) {
		return false
	}
	return !s.DeniedFields[typeKey+"."+fieldKey]
}

func (r roleRow) toRole() Role {
	var allowed, denied []string
	_ = json.Unmarshal([]byte(r.AllowedTypes), &allowed)
	_ = json.Unmarshal([]byte(r.DeniedFields), &denied)
	if allowed == nil {
		allowed = []string{}
	}
	if denied == nil {
		denied = []string{}
	}
	return Role{
		ID:             r.ID,
		Key:            r.Key,
		Name:           r.Name,
		DesignTypes:    r.DesignTypes,
		ActivateTypes:  r.ActivateTypes,
		ManageContent:  r.ManageContent,
		PublishContent: r.PublishContent,
		ContentScope:   r.ContentScope,
		AllowedTypes:   allowed,
		DeniedFields:   denied,
	}
}

func ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := db.Table("cms_roles").OrderBy("name").OrderBy("id").Get[roleRow](ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Role, 0, len(rows))
	for _, row := range rows {
		result = append(result, row.toRole())
	}
	return result, nil
}

func ListRoleAssignments(ctx context.Context) ([]RoleAssignment, error) {
	return db.Table("cms_role_assignments").
		Select("id", "subject", "role_id").
		OrderBy("subject").OrderBy("id").
		Get[RoleAssignment](ctx)
}

func CreateRole(ctx context.Context, role Role) (Role, error) {
	role.Name = strings.TrimSpace(role.Name)
	role.Key = strings.TrimSpace(role.Key)
	if role.Name == "" || len(role.Name) > 120 {
		return Role{}, ErrInvalid
	}
	if !roleKeyPattern.MatchString(role.Key) {
		return Role{}, ErrInvalid
	}
	if role.ContentScope == "" {
		role.ContentScope = "own"
	}
	if role.ContentScope != "own" && role.ContentScope != "all" {
		return Role{}, ErrInvalid
	}
	for _, tk := range role.AllowedTypes {
		if !roleKeyPattern.MatchString(tk) {
			return Role{}, ErrInvalid
		}
	}
	for _, df := range role.DeniedFields {
		if !deniedFieldRegex.MatchString(df) {
			return Role{}, ErrInvalid
		}
	}
	id, err := nanoid.New()
	if err != nil {
		return Role{}, err
	}
	allowedJSON, err := json.Marshal(role.AllowedTypes)
	if err != nil {
		return Role{}, err
	}
	deniedJSON, err := json.Marshal(role.DeniedFields)
	if err != nil {
		return Role{}, err
	}
	now := date.Now(ctx).UTC()
	err = db.Table("cms_roles").Insert(ctx, db.Values{
		"id":              id,
		"role_key":        role.Key,
		"name":            role.Name,
		"design_types":    role.DesignTypes,
		"activate_types":  role.ActivateTypes,
		"manage_content":  role.ManageContent,
		"publish_content": role.PublishContent,
		"content_scope":   role.ContentScope,
		"allowed_types":   string(allowedJSON),
		"denied_fields":   string(deniedJSON),
		"created_at":      now,
		"updated_at":      now,
	})
	if db.IsUniqueViolation(err) {
		return Role{}, ErrInvalid
	}
	if err != nil {
		return Role{}, err
	}
	role.ID = id
	if role.AllowedTypes == nil {
		role.AllowedTypes = []string{}
	}
	if role.DeniedFields == nil {
		role.DeniedFields = []string{}
	}
	return role, nil
}

func AssignRole(ctx context.Context, subject, roleID string) (string, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" || len(subject) > 128 || roleID == "" {
		return "", ErrInvalid
	}
	exists, err := db.Table("cms_roles").WhereEq("id", roleID).Exists(ctx)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrNotFound
	}
	id, err := nanoid.New()
	if err != nil {
		return "", err
	}
	err = db.Table("cms_role_assignments").Insert(ctx, db.Values{
		"id":         id,
		"subject":    subject,
		"role_id":    roleID,
		"created_at": date.Now(ctx).UTC(),
	})
	if db.IsUniqueViolation(err) {
		return "", ErrInvalid
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func RevokeRoleAssignment(ctx context.Context, assignmentID string) error {
	count, err := db.Table("cms_role_assignments").WhereEq("id", assignmentID).Delete(ctx)
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

func ResolveAccessScope(ctx context.Context, subject, actor string, fullAdmin bool) (AccessScope, error) {
	if fullAdmin {
		return FullAccess(actor), nil
	}
	scope := AccessScope{Actor: actor}
	if subject == "" {
		return scope, nil
	}
	rows, err := db.Table("cms_roles").
		Join("cms_role_assignments", "cms_role_assignments.role_id", "=", "cms_roles.id").
		WhereEq("cms_role_assignments.subject", subject).
		Select(
			"cms_roles.id", "cms_roles.role_key", "cms_roles.name",
			"cms_roles.design_types", "cms_roles.activate_types",
			"cms_roles.manage_content", "cms_roles.publish_content",
			"cms_roles.content_scope", "cms_roles.allowed_types", "cms_roles.denied_fields",
		).
		Get[roleRow](ctx)
	if err != nil {
		return scope, err
	}
	if len(rows) == 0 {
		return scope, nil
	}
	contentRoles := make([]Role, 0, len(rows))
	for _, row := range rows {
		role := row.toRole()
		if role.DesignTypes {
			scope.CanDesignTypes = true
		}
		if role.ActivateTypes {
			scope.CanActivateTypes = true
		}
		if role.PublishContent {
			scope.CanPublishContent = true
		}
		if role.ManageContent {
			scope.CanManageContent = true
			contentRoles = append(contentRoles, role)
		}
	}
	if len(contentRoles) == 0 {
		return scope, nil
	}
	allScopeGranted := false
	unrestrictedTypes := false
	allowedUnion := map[string]bool{}
	for _, role := range contentRoles {
		if role.ContentScope == "all" {
			allScopeGranted = true
		}
		if len(role.AllowedTypes) == 0 {
			unrestrictedTypes = true
		} else {
			for _, tk := range role.AllowedTypes {
				allowedUnion[tk] = true
			}
		}
	}
	scope.OwnContentOnly = !allScopeGranted
	if !unrestrictedTypes {
		scope.AllowedTypes = allowedUnion
	}
	// A field is denied only when every content role that covers that type denies the field.
	candidateDenied := map[string]bool{}
	for _, role := range contentRoles {
		for _, df := range role.DeniedFields {
			candidateDenied[df] = true
		}
	}
	effectiveDenied := map[string]bool{}
	for df := range candidateDenied {
		typeKey, _, _ := strings.Cut(df, ".")
		allDeny := true
		for _, role := range contentRoles {
			if len(role.AllowedTypes) > 0 && !slices.Contains(role.AllowedTypes, typeKey) {
				continue
			}
			if !slices.Contains(role.DeniedFields, df) {
				allDeny = false
				break
			}
		}
		if allDeny {
			effectiveDenied[df] = true
		}
	}
	if len(effectiveDenied) > 0 {
		scope.DeniedFields = effectiveDenied
	}
	return scope, nil
}
