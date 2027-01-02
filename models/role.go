package models

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var (
	ErrForbidden     = errors.New("forbidden")
	roleKeyPattern   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	deniedFieldRegex = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}\.[a-z][a-z0-9_]{0,63}$`)
)

// LocaleFieldGrant restricts a role's field write permissions to explicit (type, locale, fields) tuples.
type LocaleFieldGrant struct {
	TypeKey string   `json:"typeKey"`
	Locale  string   `json:"locale"`
	Fields  []string `json:"fields"`
}

type Role struct {
	ContentActions    map[string][]string `json:"contentActions"`
	ID                string              `json:"id"`
	Key               string              `json:"key"`
	Name              string              `json:"name"`
	Description       string              `json:"description"`
	AdminPermissions  []string            `json:"adminPermissions"`
	DesignTypes       bool                `json:"designTypes"`
	ActivateTypes     bool                `json:"activateTypes"`
	ManageContent     bool                `json:"manageContent"`
	PublishContent    bool                `json:"publishContent"`
	ContentScope      string              `json:"contentScope"`
	AllowedTypes      []string            `json:"allowedTypes"`
	DeniedFields      []string            `json:"deniedFields"`
	LocaleRestricted  bool                `json:"localeRestricted,omitempty"`
	AllowedLocales    []string            `json:"allowedLocales,omitempty"`
	LocaleFieldGrants []LocaleFieldGrant  `json:"localeFieldGrants,omitempty"`
	ConditionKey      string              `json:"conditionKey,omitempty"`
}

type roleRow struct {
	ContentActions    *string `db:"content_actions"`
	ID                string  `db:"id"`
	Key               string  `db:"role_key"`
	Name              string  `db:"name"`
	Description       string  `db:"description"`
	AdminPermissions  string  `db:"admin_permissions"`
	DesignTypes       bool    `db:"design_types"`
	ActivateTypes     bool    `db:"activate_types"`
	ManageContent     bool    `db:"manage_content"`
	PublishContent    bool    `db:"publish_content"`
	ContentScope      string  `db:"content_scope"`
	AllowedTypes      string  `db:"allowed_types"`
	DeniedFields      string  `db:"denied_fields"`
	LocaleRestricted  bool    `db:"locale_restricted"`
	AllowedLocales    string  `db:"allowed_locales"`
	LocaleFieldGrants string  `db:"locale_field_grants"`
	ConditionKey      string  `db:"condition_key"`
}

type RoleAssignment struct {
	ID      string `db:"id" json:"id"`
	Subject string `db:"subject" json:"subject"`
	RoleID  string `db:"role_id" json:"roleId"`
}

type AccessScope struct {
	Actor             string
	FullAdmin         bool
	AdminPermissions  []string
	CanDesignTypes    bool
	CanActivateTypes  bool
	CanManageContent  bool
	CanPublishContent bool
	OwnContentOnly    bool
	AllowedTypes      map[string]bool
	DeniedFields      map[string]bool
	ContentRoles      []Role
}

func FullAccess(actor string) AccessScope {
	return AccessScope{
		Actor:             actor,
		FullAdmin:         true,
		AdminPermissions:  slices.Clone(adminPermissions),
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

func isRegisteredCondition(cond string) bool {
	switch strings.TrimSpace(cond) {
	case "", "creator":
		return true
	default:
		return false
	}
}

func roleCoversType(role Role, typeKey string) bool {
	if len(role.AllowedTypes) == 0 {
		return true
	}
	return slices.Contains(role.AllowedTypes, typeKey)
}

func roleAllowsLocale(role Role, typeKey, locale string) bool {
	if !isRegisteredCondition(role.ConditionKey) || !roleCoversType(role, typeKey) {
		return false
	}
	if locale == "" {
		return true
	}
	if role.LocaleRestricted {
		if !slices.Contains(role.AllowedLocales, locale) {
			return false
		}
	}
	if len(role.LocaleFieldGrants) > 0 {
		for _, g := range role.LocaleFieldGrants {
			if (g.TypeKey == "" || g.TypeKey == typeKey) && g.Locale == locale && len(g.Fields) > 0 {
				return true
			}
		}
		return false
	}
	return true
}

func roleAllowsFieldInLocale(role Role, typeKey, fieldKey, locale string) bool {
	if !roleAllowsLocale(role, typeKey, locale) {
		return false
	}
	if slices.Contains(role.DeniedFields, typeKey+"."+fieldKey) {
		return false
	}
	if len(role.LocaleFieldGrants) > 0 {
		for _, g := range role.LocaleFieldGrants {
			if (g.TypeKey == "" || g.TypeKey == typeKey) && g.Locale == locale && slices.Contains(g.Fields, fieldKey) {
				return true
			}
		}
		return false
	}
	return true
}

// CanAccessLocale checks whether at least one active role permits the given type+locale combination.
// A localized grant with LocaleRestricted=true and empty AllowedLocales grants no locale (fail-closed).
func (s AccessScope) CanAccessLocale(typeKey, locale string) bool {
	if s.FullAdmin {
		return true
	}
	if !s.CanAccessType(typeKey) {
		return false
	}
	if len(s.ContentRoles) == 0 {
		return true
	}
	for _, role := range s.ContentRoles {
		if roleAllowsLocale(role, typeKey, locale) {
			return true
		}
	}
	return false
}

// CanEditFieldInLocale enforces exact per-role (type, locale, field) union semantics without
// cross-pollinating locale and field grants across unrelated roles (R01 / Authorization Matrix).
func (s AccessScope) CanEditFieldInLocale(typeKey, fieldKey, locale string) bool {
	if s.FullAdmin {
		return true
	}
	if !s.CanAccessField(typeKey, fieldKey) {
		return false
	}
	if len(s.ContentRoles) == 0 {
		return true
	}
	for _, role := range s.ContentRoles {
		if roleAllowsFieldInLocale(role, typeKey, fieldKey, locale) {
			return true
		}
	}
	return false
}

func (r roleRow) toRole() Role {
	var actions map[string][]string
	if r.ContentActions != nil && (json.Unmarshal([]byte(*r.ContentActions), &actions) != nil || actions == nil) {
		actions = map[string][]string{}
		r.ManageContent = false
		r.PublishContent = false
	}
	var allowed, denied, allowedLocales []string
	var localeFieldGrants []LocaleFieldGrant
	_ = json.Unmarshal([]byte(r.AllowedTypes), &allowed)
	_ = json.Unmarshal([]byte(r.DeniedFields), &denied)
	_ = json.Unmarshal([]byte(r.AllowedLocales), &allowedLocales)
	_ = json.Unmarshal([]byte(r.LocaleFieldGrants), &localeFieldGrants)
	if allowed == nil {
		allowed = []string{}
	}
	if denied == nil {
		denied = []string{}
	}
	if allowedLocales == nil {
		allowedLocales = []string{}
	}
	if localeFieldGrants == nil {
		localeFieldGrants = []LocaleFieldGrant{}
	}
	return Role{
		ContentActions:    actions,
		ID:                r.ID,
		Key:               r.Key,
		Name:              r.Name,
		Description:       r.Description,
		AdminPermissions:  strings.Fields(r.AdminPermissions),
		DesignTypes:       r.DesignTypes,
		ActivateTypes:     r.ActivateTypes,
		ManageContent:     r.ManageContent,
		PublishContent:    r.PublishContent,
		ContentScope:      r.ContentScope,
		AllowedTypes:      allowed,
		DeniedFields:      denied,
		LocaleRestricted:  r.LocaleRestricted,
		AllowedLocales:    allowedLocales,
		LocaleFieldGrants: localeFieldGrants,
		ConditionKey:      r.ConditionKey,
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
	contentActions, actionErr := role.encodeContentActions()
	if actionErr != nil {
		return Role{}, actionErr
	}
	if !validAdminPermissions(role.AdminPermissions) {
		return Role{}, ErrInvalid
	}
	role.Name = strings.TrimSpace(role.Name)
	role.Description = strings.TrimSpace(role.Description)
	if utf8.RuneCountInString(role.Description) > 500 {
		return Role{}, ErrInvalid
	}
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
	if role.AllowedLocales == nil {
		role.AllowedLocales = []string{}
	}
	if role.LocaleFieldGrants == nil {
		role.LocaleFieldGrants = []LocaleFieldGrant{}
	}
	allowedLocalesJSON, err := json.Marshal(role.AllowedLocales)
	if err != nil {
		return Role{}, err
	}
	localeFieldGrantsJSON, err := json.Marshal(role.LocaleFieldGrants)
	if err != nil {
		return Role{}, err
	}
	now := date.Now(ctx).UTC()
	err = db.Table("cms_roles").Insert(ctx, db.Values{
		"id":                  id,
		"role_key":            role.Key,
		"name":                role.Name,
		"name_digest":         fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(role.Name)))),
		"description":         role.Description,
		"admin_permissions":   strings.Join(role.AdminPermissions, " "),
		"content_actions":     contentActions,
		"design_types":        role.DesignTypes,
		"activate_types":      role.ActivateTypes,
		"manage_content":      role.ManageContent,
		"publish_content":     role.PublishContent,
		"content_scope":       role.ContentScope,
		"allowed_types":       string(allowedJSON),
		"denied_fields":       string(deniedJSON),
		"locale_restricted":   role.LocaleRestricted,
		"allowed_locales":     string(allowedLocalesJSON),
		"locale_field_grants": string(localeFieldGrantsJSON),
		"condition_key":       strings.TrimSpace(role.ConditionKey),
		"created_at":          now,
		"updated_at":          now,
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
	id, err := nanoid.New()
	if err != nil {
		return "", err
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		// A write locks the role on SQLite as well as on row-locking databases.
		if _, err := db.Table("cms_roles").WhereEq("id", roleID).Update(ctx, db.Values{"id": db.Raw("id")}); err != nil {
			return err
		}
		roles, err := db.Table("cms_roles").Select("id").WhereEq("id", roleID).LockForUpdate().Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return err
		}
		if len(roles) == 0 {
			return ErrNotFound
		}
		err = db.Table("cms_role_assignments").Insert(ctx, db.Values{
			"id":         id,
			"subject":    subject,
			"role_id":    roleID,
			"created_at": date.Now(ctx).UTC(),
		})
		if db.IsUniqueViolation(err) {
			return ErrInvalid
		}
		return err
	})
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
			"cms_roles.id", "cms_roles.role_key", "cms_roles.name", "cms_roles.description", "cms_roles.admin_permissions", "cms_roles.content_actions",
			"cms_roles.design_types", "cms_roles.activate_types",
			"cms_roles.manage_content", "cms_roles.publish_content",
			"cms_roles.content_scope", "cms_roles.allowed_types", "cms_roles.denied_fields",
			"cms_roles.locale_restricted", "cms_roles.allowed_locales",
			"cms_roles.locale_field_grants", "cms_roles.condition_key",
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
		// Unknown or unregistered conditions fail closed (R03).
		if !isRegisteredCondition(role.ConditionKey) {
			continue
		}
		for _, permission := range role.AdminPermissions {
			if !slices.Contains(scope.AdminPermissions, permission) {
				scope.AdminPermissions = append(scope.AdminPermissions, permission)
			}
		}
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
	scope.ContentRoles = contentRoles
	allScopeGranted := false
	unrestrictedTypes := false
	allowedUnion := map[string]bool{}
	for _, role := range contentRoles {
		if role.ContentScope == "all" && strings.TrimSpace(role.ConditionKey) != "creator" {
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

// ValidateRoleWithinScope enforces U09 permission ceiling checks: an actor cannot create or edit
// a role that grants rights outside the actor's own effective ceiling.
func ValidateRoleWithinScope(role Role, actorScope AccessScope) error {
	if actorScope.FullAdmin {
		return nil
	}
	if len(role.AdminPermissions) > 0 || role.ContentActions != nil || (actorScope.HasContentMatrix() && (role.ManageContent || role.PublishContent)) {
		return ErrForbidden
	}
	if role.DesignTypes && !actorScope.CanDesignTypes {
		return ErrForbidden
	}
	if role.ActivateTypes && !actorScope.CanActivateTypes {
		return ErrForbidden
	}
	if role.ManageContent && !actorScope.CanManageContent {
		return ErrForbidden
	}
	if role.PublishContent && !actorScope.CanPublishContent {
		return ErrForbidden
	}
	if role.ManageContent {
		scope := role.ContentScope
		if scope == "" {
			scope = "own"
		}
		if scope == "all" && actorScope.OwnContentOnly {
			return ErrForbidden
		}
		if actorScope.AllowedTypes != nil {
			if len(role.AllowedTypes) == 0 {
				return ErrForbidden
			}
			for _, tk := range role.AllowedTypes {
				if !actorScope.CanAccessType(tk) {
					return ErrForbidden
				}
			}
		}
		if len(actorScope.DeniedFields) > 0 {
			for df := range actorScope.DeniedFields {
				typeKey, _, _ := strings.Cut(df, ".")
				if len(role.AllowedTypes) > 0 && !slices.Contains(role.AllowedTypes, typeKey) {
					continue
				}
				if !slices.Contains(role.DeniedFields, df) {
					return ErrForbidden
				}
			}
		}
		actorHasLocaleRestriction := false
		for _, cr := range actorScope.ContentRoles {
			if cr.LocaleRestricted || len(cr.LocaleFieldGrants) > 0 {
				actorHasLocaleRestriction = true
				break
			}
		}
		if actorHasLocaleRestriction && !role.LocaleRestricted && len(role.LocaleFieldGrants) == 0 {
			return ErrForbidden
		}
		checkTypes := role.AllowedTypes
		if len(checkTypes) == 0 && len(actorScope.AllowedTypes) > 0 {
			for tk := range actorScope.AllowedTypes {
				checkTypes = append(checkTypes, tk)
			}
		}
		if actorHasLocaleRestriction && len(role.LocaleFieldGrants) == 0 {
			types := checkTypes
			if len(types) == 0 {
				types = []string{""}
			}
			for _, typeKey := range types {
				for _, locale := range role.AllowedLocales {
					covered := false
					for _, contentRole := range actorScope.ContentRoles {
						if len(contentRole.LocaleFieldGrants) > 0 || !roleAllowsLocale(contentRole, typeKey, locale) {
							continue
						}
						covered = true
						for _, denied := range contentRole.DeniedFields {
							deniedType, _, _ := strings.Cut(denied, ".")
							if (typeKey == "" || deniedType == typeKey) && !slices.Contains(role.DeniedFields, denied) {
								covered = false
								break
							}
						}
						if covered {
							break
						}
					}
					if !covered {
						return ErrForbidden
					}
				}
			}
		}
		for _, loc := range role.AllowedLocales {
			if len(checkTypes) == 0 {
				if !actorScope.CanAccessLocale("", loc) {
					return ErrForbidden
				}
			} else {
				for _, tk := range checkTypes {
					if !actorScope.CanAccessLocale(tk, loc) {
						return ErrForbidden
					}
				}
			}
		}
		for _, g := range role.LocaleFieldGrants {
			for _, field := range g.Fields {
				if !actorScope.CanEditFieldInLocale(g.TypeKey, field, g.Locale) {
					return ErrForbidden
				}
			}
		}
	}
	return nil
}

func CreateRoleWithScope(ctx context.Context, role Role, actorScope AccessScope) (Role, error) {
	if err := ValidateRoleWithinScope(role, actorScope); err != nil {
		return Role{}, err
	}
	return CreateRole(ctx, role)
}

func UpdateRoleWithScope(ctx context.Context, roleID string, role Role, actorScope AccessScope) (Role, error) {
	if err := ValidateRoleWithinScope(role, actorScope); err != nil {
		return Role{}, err
	}
	return UpdateRole(ctx, roleID, role)
}

func UpdateRole(ctx context.Context, roleID string, role Role) (Role, error) {
	roleID = strings.TrimSpace(roleID)
	if roleID == "" {
		return Role{}, ErrNotFound
	}
	exists, err := db.Table("cms_roles").WhereEq("id", roleID).Exists(ctx)
	if err != nil {
		return Role{}, err
	}
	if !exists {
		return Role{}, ErrNotFound
	}
	contentActions, actionErr := role.encodeContentActions()
	if actionErr != nil {
		return Role{}, actionErr
	}
	if !validAdminPermissions(role.AdminPermissions) {
		return Role{}, ErrInvalid
	}
	role.Name = strings.TrimSpace(role.Name)
	role.Description = strings.TrimSpace(role.Description)
	if utf8.RuneCountInString(role.Description) > 500 {
		return Role{}, ErrInvalid
	}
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
	if role.AllowedTypes == nil {
		role.AllowedTypes = []string{}
	}
	if role.DeniedFields == nil {
		role.DeniedFields = []string{}
	}
	if role.AllowedLocales == nil {
		role.AllowedLocales = []string{}
	}
	if role.LocaleFieldGrants == nil {
		role.LocaleFieldGrants = []LocaleFieldGrant{}
	}
	allowedJSON, err := json.Marshal(role.AllowedTypes)
	if err != nil {
		return Role{}, err
	}
	deniedJSON, err := json.Marshal(role.DeniedFields)
	if err != nil {
		return Role{}, err
	}
	allowedLocalesJSON, err := json.Marshal(role.AllowedLocales)
	if err != nil {
		return Role{}, err
	}
	localeFieldGrantsJSON, err := json.Marshal(role.LocaleFieldGrants)
	if err != nil {
		return Role{}, err
	}
	_, err = db.Table("cms_roles").WhereEq("id", roleID).Update(ctx, db.Values{
		"role_key":            role.Key,
		"name":                role.Name,
		"name_digest":         fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(role.Name)))),
		"description":         role.Description,
		"admin_permissions":   strings.Join(role.AdminPermissions, " "),
		"content_actions":     contentActions,
		"design_types":        role.DesignTypes,
		"activate_types":      role.ActivateTypes,
		"manage_content":      role.ManageContent,
		"publish_content":     role.PublishContent,
		"content_scope":       role.ContentScope,
		"allowed_types":       string(allowedJSON),
		"denied_fields":       string(deniedJSON),
		"locale_restricted":   role.LocaleRestricted,
		"allowed_locales":     string(allowedLocalesJSON),
		"locale_field_grants": string(localeFieldGrantsJSON),
		"condition_key":       strings.TrimSpace(role.ConditionKey),
		"updated_at":          date.Now(ctx).UTC(),
	})
	if db.IsUniqueViolation(err) {
		return Role{}, ErrInvalid
	}
	if err != nil {
		return Role{}, err
	}
	role.ID = roleID
	return role, nil
}

// DeleteRole removes a role while protecting assigned staff from being silently stranded (U08, U13).
// When forceUnassign is false and one or more assignments exist, it returns a ValidationError with the count.
func DeleteRole(ctx context.Context, roleID string, forceUnassign bool) (int, error) {
	roleID = strings.TrimSpace(roleID)
	if roleID == "" {
		return 0, ErrNotFound
	}
	assignedCount := 0
	err := db.Transaction(ctx, func(ctx context.Context) error {
		// Take the same write lock as assignment before checking the guard.
		if _, err := db.Table("cms_roles").WhereEq("id", roleID).Update(ctx, db.Values{"id": db.Raw("id")}); err != nil {
			return err
		}
		roles, err := db.Table("cms_roles").Select("id").WhereEq("id", roleID).LockForUpdate().Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return err
		}
		if len(roles) == 0 {
			return ErrNotFound
		}
		assignments, err := db.Table("cms_role_assignments").Select("id").WhereEq("role_id", roleID).LockForUpdate().Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return err
		}
		assignedCount = len(assignments)
		if assignedCount > 0 && !forceUnassign {
			return &ValidationError{
				Message: "Cannot delete a role while staff members are assigned to it.",
				Fields: map[string][]string{
					"role": {fmt.Sprintf("%d staff member(s) are assigned to this role. Reassign them or confirm forced removal.", assignedCount)},
				},
			}
		}
		if assignedCount > 0 {
			if _, err := db.Table("cms_role_assignments").WhereEq("role_id", roleID).Delete(ctx); err != nil {
				return err
			}
		}
		deleted, err := db.Table("cms_roles").WhereEq("id", roleID).Delete(ctx)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return ErrNotFound
		}
		return nil
	})
	return assignedCount, err
}
