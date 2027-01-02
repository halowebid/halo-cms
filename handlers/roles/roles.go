package roles

import (
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/inertia"
	"net/http"
	"regexp"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type roleFormInput struct {
	ContentActionsJSON    string `json:"contentActionsJson"`
	AdminPermissionsJSON  string `json:"adminPermissionsJson"`
	Name                  string `json:"name"`
	Description           string `json:"description"`
	Key                   string `json:"key"`
	DesignTypes           bool   `json:"designTypes"`
	ActivateTypes         bool   `json:"activateTypes"`
	ManageContent         bool   `json:"manageContent"`
	PublishContent        bool   `json:"publishContent"`
	ContentScope          string `json:"contentScope"`
	AllowedTypesJSON      string `json:"allowedTypesJson"`
	DeniedFieldsJSON      string `json:"deniedFieldsJson"`
	LocaleRestricted      bool   `json:"localeRestricted"`
	AllowedLocalesJSON    string `json:"allowedLocalesJson"`
	LocaleFieldGrantsJSON string `json:"localeFieldGrantsJson"`
	ConditionKey          string `json:"conditionKey"`
}

func (f *roleFormInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Description, rule.Max(500)),
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Key, rule.Required, rule.Max(64)),
		rule.Field(&f.ContentScope, rule.In("own", "all")),
		rule.Field(&f.AllowedTypesJSON, rule.Max(16384)),
		rule.Field(&f.DeniedFieldsJSON, rule.Max(65536)),
		rule.Field(&f.ContentActionsJSON, rule.Max(32768)),
		rule.Field(&f.AdminPermissionsJSON, rule.Max(512)),
		rule.Field(&f.AllowedLocalesJSON, rule.Max(8192)),
		rule.Field(&f.LocaleFieldGrantsJSON, rule.Max(65536)),
		rule.Field(&f.ConditionKey, rule.Max(64)),
	)
}

func parseRoleForm(r *web.Request) (models.Role, *web.Response) {
	form, err := r.Validate[roleFormInput]()
	if err != nil {
		return models.Role{}, web.Fail(err)
	}
	if !rules.ContentFields(r,
		"name", "description", "key", "adminPermissionsJson", "contentActionsJson", "designTypes", "activateTypes", "manageContent", "publishContent",
		"contentScope", "allowedTypesJson", "deniedFieldsJson",
		"localeRestricted", "allowedLocalesJson", "localeFieldGrantsJson", "conditionKey",
	) {
		return models.Role{}, web.Invalid("form", "Submit only the listed fields, once each.")
	}
	var actions map[string][]string
	if form.ContentActionsJSON != "" {
		if err := json.Unmarshal([]byte(form.ContentActionsJSON), &actions); err != nil || actions == nil {
			return models.Role{}, web.Invalid("form", "Select valid content actions.")
		}
		types, err := posttypes.ListActive(r)
		if err != nil {
			return models.Role{}, web.Fail(err)
		}
		kinds := make(map[string]string, len(types))
		for _, pt := range types {
			kinds[pt.Key] = pt.Kind
		}
		for key, grants := range actions {
			if kinds[key] == "" {
				return models.Role{}, web.Invalid("form", "Select an active content type.")
			}
			for _, grant := range grants {
				if kinds[key] == "singleton" && (grant == "create" || grant == "delete") {
					return models.Role{}, web.Invalid("form", "Select actions available for a singleton.")
				}
			}
		}
	}
	var permissions []string
	if form.AdminPermissionsJSON != "" {
		if err := json.Unmarshal([]byte(form.AdminPermissionsJSON), &permissions); err != nil || permissions == nil {
			return models.Role{}, web.Invalid("adminPermissionsJson", "Select valid permissions.")
		}
	}
	var allowedTypes, deniedFields, allowedLocales []string
	var localeFieldGrants []models.LocaleFieldGrant
	if form.AllowedTypesJSON != "" {
		if err := json.Unmarshal([]byte(form.AllowedTypesJSON), &allowedTypes); err != nil {
			return models.Role{}, web.Invalid("allowedTypesJson", "Allowed types must be a JSON array of post type keys.")
		}
	}
	if form.DeniedFieldsJSON != "" {
		if err := json.Unmarshal([]byte(form.DeniedFieldsJSON), &deniedFields); err != nil {
			return models.Role{}, web.Invalid("deniedFieldsJson", "Denied fields must be a JSON array of typeKey.fieldKey strings.")
		}
	}
	if form.AllowedLocalesJSON != "" {
		if err := json.Unmarshal([]byte(form.AllowedLocalesJSON), &allowedLocales); err != nil {
			return models.Role{}, web.Invalid("allowedLocalesJson", "Allowed locales must be a JSON array of locale codes.")
		}
	}
	if form.LocaleFieldGrantsJSON != "" {
		invalid := func() (models.Role, *web.Response) {
			return models.Role{}, web.Invalid("localeFieldGrantsJson", "Locale field grants must be a valid JSON array.")
		}
		var rows []json.RawMessage
		if err := json.Unmarshal([]byte(form.LocaleFieldGrantsJSON), &rows); err != nil || rows == nil {
			return invalid()
		}
		fieldKey := regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
		localeFieldGrants = make([]models.LocaleFieldGrant, 0, len(rows))
		for _, row := range rows {
			var properties map[string]json.RawMessage
			if err := json.Unmarshal(row, &properties); err != nil || properties == nil {
				return invalid()
			}
			for key := range properties {
				if key != "typeKey" && key != "locale" && key != "fields" {
					return invalid()
				}
			}
			if string(properties["typeKey"]) == "null" || string(properties["fields"]) == "null" {
				return invalid()
			}
			var grant struct {
				TypeKey string    `json:"typeKey"`
				Locale  string    `json:"locale"`
				Fields  []*string `json:"fields"`
			}
			if err := json.Unmarshal(row, &grant); err != nil || strings.TrimSpace(grant.Locale) == "" {
				return invalid()
			}
			parsed := models.LocaleFieldGrant{TypeKey: grant.TypeKey, Locale: grant.Locale}
			if grant.Fields != nil {
				parsed.Fields = make([]string, 0, len(grant.Fields))
			}
			for _, field := range grant.Fields {
				if field == nil || !fieldKey.MatchString(*field) {
					return invalid()
				}
				parsed.Fields = append(parsed.Fields, *field)
			}
			localeFieldGrants = append(localeFieldGrants, parsed)
		}
	}
	return models.Role{
		AdminPermissions:  permissions,
		ContentActions:    actions,
		Name:              form.Name,
		Description:       form.Description,
		Key:               form.Key,
		DesignTypes:       form.DesignTypes,
		ActivateTypes:     form.ActivateTypes,
		ManageContent:     form.ManageContent,
		PublishContent:    form.PublishContent,
		ContentScope:      form.ContentScope,
		AllowedTypes:      allowedTypes,
		DeniedFields:      deniedFields,
		LocaleRestricted:  form.LocaleRestricted,
		AllowedLocales:    allowedLocales,
		LocaleFieldGrants: localeFieldGrants,
		ConditionKey:      form.ConditionKey,
	}, nil
}

type assignInput struct {
	Subject string `json:"subject"`
	RoleID  string `json:"roleId"`
}

func (f *assignInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Subject, rule.Required, rule.Max(128)),
		rule.Field(&f.RoleID, rule.Required, rule.Max(64)),
	)
}

func Store(r *web.Request) *web.Response {
	role, resp := parseRoleForm(r)
	if resp != nil {
		return resp
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	var created models.Role
	if scope.FullAdmin {
		created, err = models.CreateRoleWithScope(r, role, scope)
	} else {
		err = models.WithDelegatedRoleAuthority(r, accounts.Subject(r), scope.Actor, "roles.create", func(ctx context.Context, current models.AccessScope) error {
			var createErr error
			created, createErr = models.CreateRoleWithScope(ctx, role, current)
			return createErr
		})
	}
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", "Role details are invalid or the role name or key is already in use.")
	}
	if err != nil {
		return web.Fail(err)
	}
	if wantsRoleJSON(r) {
		return web.JSON(map[string]any{"role": created}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect(roleReturnPath(scope)).WithStatus(http.StatusSeeOther)
}

func Update(r *web.Request) *web.Response {
	role, resp := parseRoleForm(r)
	if resp != nil {
		return resp
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	var updated models.Role
	if scope.FullAdmin {
		updated, err = models.UpdateRoleWithScope(r, r.PathValue("role"), role, scope)
	} else {
		err = models.WithDelegatedRoleAuthority(r, accounts.Subject(r), scope.Actor, "roles.update", func(ctx context.Context, current models.AccessScope) error {
			return models.ChangeUnassignedRole(ctx, r.PathValue("role"), current, func(ctx context.Context) error {
				var updateErr error
				updated, updateErr = models.UpdateRoleWithScope(ctx, r.PathValue("role"), role, current)
				return updateErr
			})
		})
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", "Role details are invalid or the role name or key is already in use.")
	}
	if err != nil {
		return web.Fail(err)
	}
	if wantsRoleJSON(r) {
		return web.JSON(map[string]any{"role": updated}).WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect(roleReturnPath(scope)).WithStatus(http.StatusSeeOther)
}

func Assign(r *web.Request) *web.Response {
	form, err := r.Validate[assignInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "subject", "roleId") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	_, err = models.AssignRole(r, form.Subject, form.RoleID)
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", "Role assignment is invalid or already exists.")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/dashboard/users").WithStatus(http.StatusSeeOther)
}

func Revoke(r *web.Request) *web.Response {
	err := models.RevokeRoleAssignment(r, r.PathValue("assignment"))
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/dashboard/users").WithStatus(http.StatusSeeOther)
}

func Destroy(r *web.Request) *web.Response {
	force := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("force")), "true")
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	var assignedCount int
	if scope.FullAdmin {
		assignedCount, err = models.DeleteRole(r, r.PathValue("role"), force)
	} else if force {
		return web.Abort(http.StatusForbidden)
	} else {
		err = models.WithDelegatedRoleAuthority(r, accounts.Subject(r), scope.Actor, "roles.delete", func(ctx context.Context, current models.AccessScope) error {
			return models.ChangeUnassignedRole(ctx, r.PathValue("role"), current, func(ctx context.Context) error {
				_, deleteErr := models.DeleteRole(ctx, r.PathValue("role"), false)
				return deleteErr
			})
		})
	}
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		if wantsRoleJSON(r) {
			return web.JSON(map[string]any{
				"message":       ve.Message,
				"errors":        ve.Fields,
				"assignedCount": assignedCount,
			}).WithStatus(http.StatusUnprocessableEntity).WithHeader("Cache-Control", "no-store")
		}
		return web.Invalid("form", ve.Message)
	}
	if err != nil {
		return web.Fail(err)
	}
	if wantsRoleJSON(r) {
		return web.JSON(map[string]any{
			"deleted":       r.PathValue("role"),
			"unassignedCnt": assignedCount,
		}).WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect(roleReturnPath(scope)).WithStatus(http.StatusSeeOther)
}

func wantsRoleJSON(r *web.Request) bool {
	return r.Header.Get("X-Inertia") == "" && (r.IsJSON() || strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json"))
}

func roleReturnPath(scope models.AccessScope) string {
	if scope.FullAdmin {
		return "/dashboard/users"
	}
	return "/dashboard/roles"
}

func Index(r *web.Request) *web.Response {
	roles, err := models.ListRoles(r)
	if err != nil {
		return web.Fail(err)
	}
	assignments, err := models.ListRoleAssignments(r)
	if err != nil {
		return web.Fail(err)
	}
	counts := map[string]int{}
	for _, a := range assignments {
		counts[a.RoleID]++
	}
	props := inertia.Props{"section": "roles", "roles": roles, "roleCounts": counts}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if scope.FullAdmin {
		types, err := accounts.ListRoleTypes(r)
		if err != nil {
			return web.Fail(err)
		}
		props["roleTypes"] = types
	}
	return inertia.Render("dashboard", props)
}
