package accounts

import (
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com"
	"go.laravel.com/config"
)

func Validate(env *config.Env) error {
	_, err := models.ParseAuthMode(env.String("AUTH_MODE"))
	return err
}

func Configure(cfg *config.Config, _ *config.Env) {
	cfg.Session.Cookie += "_cms"
	cfg.Session.Path = "/"
	cfg.Session.Domain = ""
	cfg.Session.HTTPOnly = true
	cfg.Session.SameSite = http.SameSiteLaxMode
	if cfg.App.Env != "local" && cfg.App.Env != "testing" || strings.HasPrefix(cfg.App.URL, "https://") {
		cfg.Session.Cookie = "__Host-" + cfg.Session.Cookie
		cfg.Session.Secure = config.SecureAlways
	}
	if cfg.Session.Driver == "cookie" {
		cfg.Session.Driver = "database"
	}
}

type Settings struct {
	defaultMode  models.AuthMode
	setupToken   string
	clientID     string
	clientSecret string
	redirectURI  string
	appURL       string
	environment  string
}

func New(env *config.Env, app *laravel.App) *Settings {
	mode, _ := models.ParseAuthMode(env.String("AUTH_MODE"))
	return &Settings{
		defaultMode:  mode,
		setupToken:   env.String("SETUP_TOKEN"),
		clientID:     env.String("OIDC_CLIENTS_CLIENT_ID"),
		clientSecret: env.String("OIDC_CLIENTS_CLIENT_SECRET"),
		redirectURI:  env.String("OIDC_REDIRECT_URI"),
		appURL:       app.Config().App.URL,
		environment:  string(app.Config().App.Env),
	}
}
