package accounts

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type installationKey struct{}

func installation(r *web.Request) models.Installation {
	installed, _ := r.Value(installationKey{}).(models.Installation)
	return installed
}

func LoadInstallation(r *web.Request, next web.Next) *web.Response {
	ctx, cancel := context.WithTimeout(r, setupDatabaseCheckTimeout)
	installed, err := models.InstalledCMS(ctx)
	defer cancel()
	schemaReady := true
	if db.IsNotFound(err) {
		schemaReady, _ = db.From(ctx).Writer().Schema().HasColumn(ctx, "cms_installation", "site_settings")
	}
	if !schemaReady || err != nil && !db.IsNotFound(err) {
		if r.Header.Get("X-Inertia") != "" {
			return private(inertia.Location("/setup/database"))
		}
		return private(web.Redirect("/setup/database").WithStatus(http.StatusSeeOther))
	}
	if db.IsNotFound(err) {
		switch r.URL.Path {
		case "/setup", "/setup/site", "/setup/complete", "/auth/callback":
			return private(next(r))
		default:
			if r.Header.Get("X-Inertia") != "" {
				return private(inertia.Location("/setup"))
			}
			return private(web.Redirect("/setup").WithStatus(http.StatusSeeOther))
		}
	}
	cancel()
	switch installed.AuthMode {
	case models.AuthLaravel, models.AuthOIDC, models.AuthOff:
		return next(r.WithContext(context.WithValue(r.Context(), installationKey{}, installed)))
	default:
		return private(web.Abort(http.StatusServiceUnavailable))
	}
}

type siteForm struct {
	Name     string `json:"site_name"`
	Language string `json:"site_language"`
	Timezone string `json:"site_timezone"`
}

func (f *siteForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Language, rule.Required, rule.Max(35), rule.Regex(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)),
		rule.Field(&f.Timezone, rule.Required, rule.Max(64), rule.Func(validateSiteTimezone)),
	)
}

const siteSetupKey = "cms_site_draft"

func SetupSite(r *web.Request) *web.Response {
	if installation(r).AuthMode != "" {
		return private(web.Abort(http.StatusNotFound))
	}
	if laravel.ServicesOf[*Settings](r).setupProof(r) == "" {
		return private(web.Abort(http.StatusServiceUnavailable))
	}
	site, err := r.Validate[siteForm]()
	if invalid, ok := errors.AsType[*web.InputError](err); ok && !r.ExpectsJSON() {
		return private(web.Redirect("/setup?step=site").WithStatus(http.StatusSeeOther).WithErrors(invalid))
	}
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Put(siteSetupKey, site)
	return private(web.Redirect("/setup").WithStatus(http.StatusSeeOther))
}

type installForm struct {
	PasswordConfirmation string          `json:"password_confirmation"`
	Token                string          `json:"setup_token"`
	Mode                 models.AuthMode `json:"mode"`
	Name                 string          `json:"name"`
	Email                string          `json:"email" transform:"lowercase"`
	Password             string          `json:"password"`
}

func (f *installForm) Rules() validation.Rules {
	laravel := f.Mode == models.AuthLaravel
	return validation.For(f,
		rule.Field(&f.Token, rule.Max(256)),
		rule.Field(&f.Mode, rule.Required, rule.In(models.AuthLaravel, models.AuthOIDC, models.AuthOff)),
		rule.Field(&f.Name, rule.When(laravel, rule.Required, rule.Max(255))),
		rule.Field(&f.Email, rule.When(laravel, rule.Required, rule.Email, rule.Max(255))),
		rule.Field(&f.Password, rule.When(laravel, rule.Required, rule.Min(12), hash.Password)),
		rule.Field(&f.PasswordConfirmation, rule.When(laravel, rule.Required, rule.Same(&f.Password))),
	)
}

func validateSiteTimezone(_ context.Context, field validation.Field) error {
	const message = "Enter an IANA time zone such as Asia/Jakarta or UTC."
	value := field.String()
	if value != "UTC" && !strings.Contains(value, "/") {
		return field.Fail(message)
	}
	if _, err := time.LoadLocation(value); err != nil {
		return field.Fail(message)
	}
	return nil
}

func Setup(r *web.Request) *web.Response {
	if installation(r).AuthMode != "" {
		return private(web.Redirect("/dashboard"))
	}
	settings := laravel.ServicesOf[*Settings](r)
	_, oidcAvailable := settings.oauthConfig()
	mode := settings.defaultMode
	if mode == models.AuthOIDC && !oidcAvailable {
		mode = models.AuthLaravel
	}
	locked := settings.setupProof(r) == ""
	draft, hasDraft := r.Session().Value[siteForm](siteSetupKey)
	if !hasDraft {
		draft = siteForm{Name: config.From(r).App.Name, Language: "en", Timezone: "UTC"}
	}
	step := "site"
	if hasDraft && r.URL.Query().Get("step") != "site" {
		step = "authentication"
	}
	res := private(inertia.Render("setup", inertia.Props{
		"step": step, "defaultMode": mode, "oidcAvailable": oidcAvailable, "locked": locked, "localSetup": settings.localSetup(r),
		"appURL": settings.appURL, "siteName": draft.Name, "siteLanguage": draft.Language, "siteTimezone": draft.Timezone,
	}))
	if locked {
		return res.WithStatus(http.StatusServiceUnavailable)
	}
	return res
}

func Install(r *web.Request) *web.Response {
	if installation(r).AuthMode != "" {
		return private(web.Abort(http.StatusNotFound))
	}
	settings := laravel.ServicesOf[*Settings](r)
	if settings.setupProof(r) == "" {
		return private(web.Abort(http.StatusServiceUnavailable))
	}
	input, err := r.Validate[installForm]()
	if err != nil {
		return installationFormError(r, "/setup", err)
	}
	if !settings.localSetup(r) && !settings.matchesSetupToken(input.Token) {
		return private(web.Abort(http.StatusForbidden))
	}

	siteInput, err := r.Validate[siteForm]()
	if err != nil {
		return installationFormError(r, "/setup?step=site", err)
	}
	site := models.SiteSettings{Name: siteInput.Name, Language: siteInput.Language, Timezone: siteInput.Timezone}
	switch input.Mode {
	case models.AuthOIDC:
		r.Session().Regenerate()
		return begin(r, settings, "", settings.setupProof(r), site)
	case models.AuthOff:
		return finishInstallation(r, models.Installation{AuthMode: models.AuthOff}, site)
	case models.AuthLaravel:
		return installLaravel(r, input, site)
	default:
		return private(web.Abort(http.StatusBadRequest))
	}
}

func (s *Settings) matchesSetupToken(token string) bool {
	if len(token) < 32 || len(token) > 256 {
		return false
	}
	expected := sha256.Sum256([]byte(s.setupToken))
	provided := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(expected[:], provided[:]) == 1
}

func (s *Settings) setupProof(r *web.Request) string {
	if s.localSetup(r) {
		return "local-loopback"
	}
	if len(s.setupToken) < 32 || len(s.setupToken) > 256 {
		return ""
	}
	digest := sha256.Sum256([]byte(s.setupToken))
	return hex.EncodeToString(digest[:])
}

func finishInstallation(r *web.Request, installed models.Installation, site models.SiteSettings) *web.Response {
	if err := installed.Save(r, site); err != nil {
		return installationError(err)
	}
	return installationComplete(r)
}

var adminEmailExists = errors.New("admin email exists")

func installLaravel(r *web.Request, input installForm, site models.SiteSettings) *web.Response {
	password, err := hash.Make(r, input.Password)
	if err != nil {
		return installationError(err)
	}
	admin := models.User{Name: input.Name, Email: input.Email, Password: password}
	err = db.Transaction(r, func(ctx context.Context) error {
		exists, err := db.Table("users").WhereRaw("LOWER(email) = ?", admin.Email).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			return adminEmailExists
		}
		if err := model.Create(ctx, &admin); err != nil {
			if db.IsUniqueViolation(err) {
				return adminEmailExists
			}
			return err
		}
		return (models.Installation{AuthMode: models.AuthLaravel, AdminUserID: &admin.ID}).Save(ctx, site)
	})
	if errors.Is(err, adminEmailExists) {
		return private(web.Redirect("/setup").WithStatus(http.StatusSeeOther).
			WithError("email", "Use an email address that does not belong to an existing account."))
	}
	if err != nil {
		return installationError(err)
	}
	return installationComplete(r)
}

func installationFormError(r *web.Request, formURL string, err error) *web.Response {
	if invalid, ok := errors.AsType[*web.InputError](err); ok && !r.ExpectsJSON() {
		return private(web.Redirect(formURL).WithStatus(http.StatusSeeOther).WithErrors(invalid))
	}
	return web.Fail(err)
}

func installationError(err error) *web.Response {
	if db.IsUniqueViolation(err) {
		return private(web.Abort(http.StatusConflict))
	}
	return private(web.Abort(http.StatusServiceUnavailable))
}

const installationCompleteKey = "cms_installation_complete"

func installationComplete(r *web.Request) *web.Response {
	r.Session().Forget(siteSetupKey)
	r.Session().Put(installationCompleteKey, true)
	return private(web.Redirect("/setup/complete").WithStatus(http.StatusSeeOther))
}

func SetupComplete(r *web.Request) *web.Response {
	installed := installation(r)
	completed, _ := r.Session().Value[bool](installationCompleteKey)
	if !completed || installed.AuthMode == "" {
		return private(web.Abort(http.StatusNotFound))
	}
	r.Session().Forget(installationCompleteKey)
	return private(inertia.Render("setup", inertia.Props{"step": "complete", "siteName": installed.Settings().Name, "needsSignIn": installed.AuthMode == models.AuthLaravel}))
}
