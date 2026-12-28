package accounts

import (
	"errors"
	"net/http"

	"go.laravel.com"
	"go.laravel.com/config"
)

func Validate(env *config.Env) error {
	switch env.String("AUTH_MODE") {
	case "", "true", "false", "off":
		return nil
	default:
		return errors.New("AUTH_MODE must be true, false, or off")
	}
}

func Configure(cfg *config.Config, env *config.Env) {
	if env.String("AUTH_MODE") != "true" {
		return
	}
	cfg.Session.Cookie = "__Host-" + cfg.Session.Cookie + "_oidc"
	cfg.Session.Path = "/"
	cfg.Session.Domain = ""
	cfg.Session.Secure = config.SecureAlways
	cfg.Session.HTTPOnly = true
	cfg.Session.SameSite = http.SameSiteLaxMode
	if cfg.Session.Driver == "cookie" {
		cfg.Session.Driver = "database"
	}
}

type Settings struct {
	enabled      bool
	clientID     string
	clientSecret string
	redirectURI  string
	appURL       string
	environment  string
}

func New(env *config.Env, app *laravel.App) *Settings {
	return &Settings{
		enabled:      env.String("AUTH_MODE") == "true",
		clientID:     env.String("OIDC_CLIENTS_CLIENT_ID"),
		clientSecret: env.String("OIDC_CLIENTS_CLIENT_SECRET"),
		redirectURI:  env.String("OIDC_REDIRECT_URI"),
		appURL:       app.Config().App.URL,
		environment:  string(app.Config().App.Env),
	}
}
