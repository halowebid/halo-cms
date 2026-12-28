package accounts

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com"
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
	installed, err := models.InstalledCMS(r)
	if err != nil && !db.IsNotFound(err) {
		return private(web.Abort(http.StatusServiceUnavailable))
	}
	if db.IsNotFound(err) {
		switch r.URL.Path {
		case "/setup", "/auth/callback":
			return private(next(r))
		default:
			if r.Header.Get("X-Inertia") != "" {
				return private(inertia.Location("/setup"))
			}
			return private(web.Redirect("/setup").WithStatus(http.StatusSeeOther))
		}
	}
	switch installed.AuthMode {
	case models.AuthLaravel, models.AuthOIDC, models.AuthOff:
		return next(r.WithContext(context.WithValue(r.Context(), installationKey{}, installed)))
	default:
		return private(web.Abort(http.StatusServiceUnavailable))
	}
}

type installForm struct {
	Token    string          `json:"setup_token"`
	Mode     models.AuthMode `json:"mode"`
	Name     string          `json:"name"`
	Email    string          `json:"email" transform:"lowercase"`
	Password string          `json:"password"`
}

func (f *installForm) Rules() validation.Rules {
	laravel := f.Mode == models.AuthLaravel
	return validation.For(f,
		rule.Field(&f.Token, rule.Required, rule.Max(256)),
		rule.Field(&f.Mode, rule.Required, rule.In(models.AuthLaravel, models.AuthOIDC, models.AuthOff)),
		rule.Field(&f.Name, rule.When(laravel, rule.Required, rule.Max(255))),
		rule.Field(&f.Email, rule.When(laravel, rule.Required, rule.Email, rule.Max(255))),
		rule.Field(&f.Password, rule.When(laravel, rule.Required, rule.Min(12), hash.Password)),
	)
}

func Setup(r *web.Request) *web.Response {
	if installation(r).AuthMode != "" {
		return private(web.Abort(http.StatusNotFound))
	}
	settings := laravel.ServicesOf[*Settings](r)
	if settings.setupProof() == "" {
		return private(web.View("setup", nil).WithStatus(http.StatusServiceUnavailable))
	}
	_, oidcAvailable := settings.oauthConfig()
	return private(web.View("setup", map[string]bool{
		"Laravel":       settings.defaultMode == models.AuthLaravel || settings.defaultMode == models.AuthOIDC && !oidcAvailable,
		"OIDC":          settings.defaultMode == models.AuthOIDC && oidcAvailable,
		"Off":           settings.defaultMode == models.AuthOff,
		"OIDCAvailable": oidcAvailable,
	}))
}

func Install(r *web.Request) *web.Response {
	if installation(r).AuthMode != "" {
		return private(web.Abort(http.StatusNotFound))
	}
	settings := laravel.ServicesOf[*Settings](r)
	if settings.setupProof() == "" {
		return private(web.Abort(http.StatusServiceUnavailable))
	}
	input, err := r.Validate[installForm]()
	if err != nil {
		return web.Fail(err)
	}
	expected := sha256.Sum256([]byte(settings.setupToken))
	provided := sha256.Sum256([]byte(input.Token))
	if subtle.ConstantTimeCompare(expected[:], provided[:]) != 1 {
		return private(web.Abort(http.StatusForbidden))
	}

	switch input.Mode {
	case models.AuthOIDC:
		r.Session().Regenerate()
		return begin(r, settings, "", settings.setupProof())
	case models.AuthOff:
		return finishInstallation(r, models.Installation{AuthMode: models.AuthOff}, "/")
	case models.AuthLaravel:
		return installLaravel(r, input)
	default:
		return private(web.Abort(http.StatusBadRequest))
	}
}

func (s *Settings) setupProof() string {
	if len(s.setupToken) < 32 || len(s.setupToken) > 256 {
		return ""
	}
	digest := sha256.Sum256([]byte(s.setupToken))
	return hex.EncodeToString(digest[:])
}

func finishInstallation(r *web.Request, installed models.Installation, destination string) *web.Response {
	if err := installed.Save(r); err != nil {
		return installationError(err)
	}
	return private(web.Redirect(destination).WithStatus(http.StatusSeeOther))
}

var adminEmailExists = errors.New("admin email exists")

func installLaravel(r *web.Request, input installForm) *web.Response {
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
		return (models.Installation{AuthMode: models.AuthLaravel, AdminUserID: &admin.ID}).Save(ctx)
	})
	if errors.Is(err, adminEmailExists) {
		return web.Invalid("email", "Use an email address that does not belong to an existing account.")
	}
	if err != nil {
		return installationError(err)
	}
	return private(web.Redirect("/auth/login").WithStatus(http.StatusSeeOther))
}

func installationError(err error) *web.Response {
	if db.IsUniqueViolation(err) {
		return private(web.Abort(http.StatusConflict))
	}
	return private(web.Abort(http.StatusServiceUnavailable))
}
