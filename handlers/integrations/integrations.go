package integrations

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/delivery"
	intactions "github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type createTokenForm struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Audience    string `json:"audience"`
	ScopesCSV   string `json:"scopesCsv"`
	GrantsJSON  string `json:"grantsJson"`
	ExpiresAt   string `json:"expiresAt"`
}

func (f *createTokenForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Description, rule.Max(255)),
		rule.Field(&f.Audience, rule.In("", "content", "admin", "transfer")),
		rule.Field(&f.ScopesCSV, rule.Max(255)),
		rule.Field(&f.GrantsJSON, rule.Max(32768)),
		rule.Field(&f.ExpiresAt, rule.Max(64)),
	)
}

type createWebhookForm struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	EventsCSV   string `json:"eventsCsv"`
	TypeKeysCSV string `json:"typeKeysCsv"`
	HeadersJSON string `json:"headersJson"`
	Secret      string `json:"secret"`
}

func (f *createWebhookForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.URL, rule.Required, rule.Max(512)),
		rule.Field(&f.EventsCSV, rule.Max(255)),
		rule.Field(&f.TypeKeysCSV, rule.Max(512)),
		rule.Field(&f.HeadersJSON, rule.Max(4096)),
		rule.Field(&f.Secret, rule.Max(128)),
	)
}

type emailTemplateForm struct {
	Key      string `json:"key"`
	Subject  string `json:"subject"`
	TextBody string `json:"textBody"`
	HTMLBody string `json:"htmlBody"`
}

func (f *emailTemplateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Max(64)),
		rule.Field(&f.Subject, rule.Required, rule.Max(255)),
		rule.Field(&f.TextBody, rule.Required, rule.Max(16384)),
		rule.Field(&f.HTMLBody, rule.Max(32768)),
	)
}

type toggleWebhookForm struct {
	Enabled bool `json:"enabled"`
}

func (f *toggleWebhookForm) Rules() validation.Rules {
	return validation.For(f)
}

type deliveryPolicyForm struct {
	TypeID           string `json:"typeId"`
	PublicRead       bool   `json:"publicRead"`
	AllowedFieldsCSV string `json:"allowedFieldsCsv"`
	PrivateFieldsCSV string `json:"privateFieldsCsv"`
	APIVersion       int    `json:"apiVersion"`
	KeyAliasesJSON   string `json:"keyAliasesJson"`
	GraphQLEnabled   bool   `json:"graphqlEnabled"`
}

func (f *deliveryPolicyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TypeID, rule.Required, rule.Max(64)),
		rule.Field(&f.AllowedFieldsCSV, rule.Max(4096)),
		rule.Field(&f.PrivateFieldsCSV, rule.Max(4096)),
		rule.Field(&f.KeyAliasesJSON, rule.Max(8192)),
	)
}

type deliverySettingsForm struct {
	GraphQLEnabled   bool  `json:"graphqlEnabled"`
	OpenAPIPublic    bool  `json:"openapiPublic"`
	RecordAPIHistory *bool `json:"recordApiHistory"`
	MaxPageSize      int   `json:"maxPageSize"`
	MaxDepth         int   `json:"maxDepth"`
	MaxQueryCost     int   `json:"maxQueryCost"`
}

func (f *deliverySettingsForm) Rules() validation.Rules {
	return validation.For(f)
}

func Index(r *web.Request) *web.Response {
	tokens, err := intactions.ListTokens(r)
	if err != nil {
		return web.Fail(err)
	}
	webhooks, err := intactions.ListWebhooks(r)
	if err != nil {
		return web.Fail(err)
	}
	policies, err := delivery.ListPolicies(r)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := delivery.GetSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	emailTemplates, err := intactions.ListEmailTemplates(r)
	if err != nil {
		return web.Fail(err)
	}
	allTypes, err := posttypes.List(r)
	if err != nil {
		return web.Fail(err)
	}
	activeTypes := make([]map[string]any, 0, len(allTypes))
	for _, pt := range allTypes {
		if pt.ActiveID == "" {
			continue
		}
		fieldKeys := make([]string, 0, len(pt.Fields))
		for _, f := range pt.Fields {
			fieldKeys = append(fieldKeys, f.Key)
		}
		activeTypes = append(activeTypes, map[string]any{
			"id":     pt.ID,
			"key":    pt.Key,
			"plural": pt.Plural,
			"fields": fieldKeys,
		})
	}
	createdToken, _ := r.Session().Get("created_api_token").(string)
	r.Session().Forget("created_api_token")
	return inertia.Render("integrations/index", inertia.Props{
		"tokens":           tokens,
		"webhooks":         webhooks,
		"emailTemplates":   emailTemplates,
		"createdToken":     createdToken,
		"deliveryPolicies": policies,
		"deliverySettings": settings,
		"activeTypes":      activeTypes,
	})
}

func parseGrantsJSON(raw string) (map[string][]string, *web.Response) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var grants map[string][]string
	if err := json.Unmarshal([]byte(raw), &grants); err != nil {
		return nil, web.Invalid("grantsJson", "Submit valid JSON mapping type keys to action arrays.")
	}
	return grants, nil
}

type createAdminTokenForm struct {
	Name              string `json:"name"`
	Description       string `json:"description"`
	ScopesCSV         string `json:"scopesCsv"`
	AllowedTypesCSV   string `json:"allowedTypesCsv"`
	AllowedLocalesCSV string `json:"allowedLocalesCsv"`
	ExpiresAt         string `json:"expiresAt"`
}

func (f *createAdminTokenForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Description, rule.Max(255)),
		rule.Field(&f.ScopesCSV, rule.Max(255)),
		rule.Field(&f.AllowedTypesCSV, rule.Max(1024)),
		rule.Field(&f.AllowedLocalesCSV, rule.Max(255)),
		rule.Field(&f.ExpiresAt, rule.Max(64)),
	)
}

func StoreAdminToken(r *web.Request) *web.Response {
	form, err := r.Validate[createAdminTokenForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	tok, rawToken, err := intactions.CreateScopedAdminToken(r, accounts.Subject(r), scope, intactions.TokenOptions{
		Name:           form.Name,
		Description:    form.Description,
		Scopes:         splitNonEmptyCSV(form.ScopesCSV),
		AllowedTypes:   splitNonEmptyCSV(form.AllowedTypesCSV),
		AllowedLocales: splitNonEmptyCSV(form.AllowedLocalesCSV),
		ExpiresAt:      form.ExpiresAt,
		Creator:        accounts.Actor(r),
	})
	if err != nil {
		return adminTokenFailure(err)
	}
	return web.JSON(map[string]any{
		"token":    tok,
		"rawToken": rawToken,
	}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func UpdateAdminToken(r *web.Request) *web.Response {
	form, err := r.Validate[createAdminTokenForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	tok, err := intactions.UpdateOwnedAdminToken(r, r.PathValue("token"), accounts.Subject(r), scope, intactions.TokenOptions{
		Name:           form.Name,
		Description:    form.Description,
		Scopes:         splitNonEmptyCSV(form.ScopesCSV),
		AllowedTypes:   splitNonEmptyCSV(form.AllowedTypesCSV),
		AllowedLocales: splitNonEmptyCSV(form.AllowedLocalesCSV),
		ExpiresAt:      form.ExpiresAt,
	})
	if err != nil {
		return adminTokenFailure(err)
	}
	return web.JSON(map[string]any{"token": tok}).WithHeader("Cache-Control", "no-store")
}

func RegenerateAdminToken(r *web.Request) *web.Response {
	tok, rawToken, err := intactions.RegenerateOwnedToken(r, r.PathValue("token"), accounts.Subject(r))
	if err != nil {
		return adminTokenFailure(err)
	}
	return web.JSON(map[string]any{
		"token":    tok,
		"rawToken": rawToken,
	}).WithHeader("Cache-Control", "no-store")
}

func RevokeAdminToken(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := intactions.RevokeOwnedToken(r, r.PathValue("token"), accounts.Subject(r), scope.FullAdmin); err != nil {
		return adminTokenFailure(err)
	}
	return web.JSON(map[string]any{"revoked": true}).WithHeader("Cache-Control", "no-store")
}

func splitNonEmptyCSV(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func adminTokenFailure(err error) *web.Response {
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrConflict) {
		return web.Abort(http.StatusConflict)
	}
	var valErr *models.ValidationError
	if errors.As(err, &valErr) {
		return web.JSON(map[string]any{"message": valErr.Message, "errors": valErr.Fields}).WithStatus(http.StatusUnprocessableEntity)
	}
	return web.Fail(err)
}

func StoreToken(r *web.Request) *web.Response {
	form, err := r.Validate[createTokenForm]()
	if err != nil {
		return web.Fail(err)
	}
	grants, invalid := parseGrantsJSON(form.GrantsJSON)
	if invalid != nil {
		return invalid
	}
	scopes := strings.Split(form.ScopesCSV, ",")
	_, rawToken, err := intactions.CreateTokenWithOptions(r, intactions.TokenOptions{
		Name:        form.Name,
		Description: form.Description,
		Audience:    form.Audience,
		Scopes:      scopes,
		Grants:      grants,
		ExpiresAt:   form.ExpiresAt,
		Creator:     accounts.Actor(r),
	})
	if err != nil {
		return failure(err)
	}
	r.Session().Put("created_api_token", rawToken)
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func UpdateToken(r *web.Request) *web.Response {
	form, err := r.Validate[createTokenForm]()
	if err != nil {
		return web.Fail(err)
	}
	grants, invalid := parseGrantsJSON(form.GrantsJSON)
	if invalid != nil {
		return invalid
	}
	updated, err := intactions.UpdateToken(r, r.PathValue("token"), intactions.TokenOptions{
		Name:        form.Name,
		Description: form.Description,
		Scopes:      strings.Split(form.ScopesCSV, ","),
		Grants:      grants,
		ExpiresAt:   form.ExpiresAt,
	})
	if err != nil {
		return failure(err)
	}
	if r.IsJSON() || strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json") {
		return web.JSON(map[string]any{"token": updated}).WithHeader("Cache-Control", "no-store")
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func RegenerateToken(r *web.Request) *web.Response {
	_, rawToken, err := intactions.RegenerateToken(r, r.PathValue("token"))
	if err != nil {
		return failure(err)
	}
	r.Session().Put("created_api_token", rawToken)
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func RevokeToken(r *web.Request) *web.Response {
	if err := intactions.RevokeToken(r, r.PathValue("token")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func SaveDeliveryPolicy(r *web.Request) *web.Response {
	form, err := r.Validate[deliveryPolicyForm]()
	if err != nil {
		return web.Fail(err)
	}
	var aliases map[string]string
	if strings.TrimSpace(form.KeyAliasesJSON) != "" {
		if err := json.Unmarshal([]byte(form.KeyAliasesJSON), &aliases); err != nil {
			return web.Invalid("keyAliasesJson", "Submit valid JSON mapping legacy keys to field keys.")
		}
	}
	if _, err := delivery.SavePolicy(r, delivery.PolicyInput{
		TypeID:         form.TypeID,
		PublicRead:     form.PublicRead,
		AllowedFields:  strings.Split(form.AllowedFieldsCSV, ","),
		PrivateFields:  strings.Split(form.PrivateFieldsCSV, ","),
		APIVersion:     form.APIVersion,
		KeyAliases:     aliases,
		GraphQLEnabled: form.GraphQLEnabled,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func SaveDeliverySettings(r *web.Request) *web.Response {
	form, err := r.Validate[deliverySettingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := delivery.SaveSettings(r, delivery.SettingsInput{
		GraphQLEnabled:   form.GraphQLEnabled,
		OpenAPIPublic:    form.OpenAPIPublic,
		RecordAPIHistory: form.RecordAPIHistory,
		MaxPageSize:      form.MaxPageSize,
		MaxDepth:         form.MaxDepth,
		MaxQueryCost:     form.MaxQueryCost,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func StoreWebhook(r *web.Request) *web.Response {
	form, err := r.Validate[createWebhookForm]()
	if err != nil {
		return web.Fail(err)
	}
	var headers map[string]string
	if strings.TrimSpace(form.HeadersJSON) != "" {
		if err := json.Unmarshal([]byte(form.HeadersJSON), &headers); err != nil {
			return web.Invalid("headersJson", "Submit valid JSON mapping header names to values.")
		}
	}
	var typeKeys []string
	if strings.TrimSpace(form.TypeKeysCSV) != "" {
		for _, part := range strings.Split(form.TypeKeysCSV, ",") {
			if k := strings.TrimSpace(part); k != "" {
				typeKeys = append(typeKeys, k)
			}
		}
	}
	events := strings.Split(form.EventsCSV, ",")
	if _, _, err := intactions.CreateWebhookWithOptions(r, intactions.WebhookOptions{
		Name:     form.Name,
		URL:      form.URL,
		Events:   events,
		TypeKeys: typeKeys,
		Headers:  headers,
		Secret:   form.Secret,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func TestWebhook(r *web.Request) *web.Response {
	_, _, err := intactions.TestWebhook(r, r.PathValue("webhook"), nil)
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func SaveEmailTemplate(r *web.Request) *web.Response {
	form, err := r.Validate[emailTemplateForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := intactions.SaveEmailTemplate(r, form.Key, form.Subject, form.TextBody, form.HTMLBody); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func UpdateWebhook(r *web.Request) *web.Response {
	form, err := r.Validate[toggleWebhookForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := intactions.ToggleWebhook(r, r.PathValue("webhook"), form.Enabled); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func DestroyWebhook(r *web.Request) *web.Response {
	if err := intactions.DeleteWebhook(r, r.PathValue("webhook")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrConflict) {
		return web.Invalid("form", "This resource cannot be modified in its current state.")
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		var invalid validation.Errors
		invalid.Add("form", ve.Message)
		for field, messages := range ve.Fields {
			for _, message := range messages {
				invalid.Add(field, message)
			}
		}
		return web.InvalidErrors(invalid)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
