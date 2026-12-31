package roles

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type createInput struct {
	Name             string `json:"name"`
	Key              string `json:"key"`
	DesignTypes      bool   `json:"designTypes"`
	ActivateTypes    bool   `json:"activateTypes"`
	ManageContent    bool   `json:"manageContent"`
	PublishContent   bool   `json:"publishContent"`
	ContentScope     string `json:"contentScope"`
	AllowedTypesJSON string `json:"allowedTypesJson"`
	DeniedFieldsJSON string `json:"deniedFieldsJson"`
}

func (f *createInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Key, rule.Required, rule.Max(64)),
		rule.Field(&f.ContentScope, rule.In("own", "all")),
		rule.Field(&f.AllowedTypesJSON, rule.Max(16384)),
		rule.Field(&f.DeniedFieldsJSON, rule.Max(65536)),
	)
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
	form, err := r.Validate[createInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "name", "key", "designTypes", "activateTypes", "manageContent", "publishContent", "contentScope", "allowedTypesJson", "deniedFieldsJson") {
		return web.Invalid("form", "Submit only the listed fields, once each.")
	}
	var allowedTypes, deniedFields []string
	if form.AllowedTypesJSON != "" {
		if err := json.Unmarshal([]byte(form.AllowedTypesJSON), &allowedTypes); err != nil {
			return web.Invalid("allowedTypesJson", "Allowed types must be a JSON array of post type keys.")
		}
	}
	if form.DeniedFieldsJSON != "" {
		if err := json.Unmarshal([]byte(form.DeniedFieldsJSON), &deniedFields); err != nil {
			return web.Invalid("deniedFieldsJson", "Denied fields must be a JSON array of typeKey.fieldKey strings.")
		}
	}
	_, err = models.CreateRole(r, models.Role{
		Name:           form.Name,
		Key:            form.Key,
		DesignTypes:    form.DesignTypes,
		ActivateTypes:  form.ActivateTypes,
		ManageContent:  form.ManageContent,
		PublishContent: form.PublishContent,
		ContentScope:   form.ContentScope,
		AllowedTypes:   allowedTypes,
		DeniedFields:   deniedFields,
	})
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", "Role details are invalid or the role key is already in use.")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/dashboard/users").WithStatus(http.StatusSeeOther)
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
	assignedCount, err := models.DeleteRole(r, r.PathValue("role"), force)
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		if r.IsJSON() || strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json") {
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
	if r.IsJSON() || strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json") {
		return web.JSON(map[string]any{
			"deleted":       r.PathValue("role"),
			"unassignedCnt": assignedCount,
		}).WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect("/dashboard/users").WithStatus(http.StatusSeeOther)
}
