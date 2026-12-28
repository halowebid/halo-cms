package accounts

import (
	"net/http"
	"testing"

	"go.laravel.com/config"
)

func TestValidateAuthMode(t *testing.T) {
	for _, value := range []string{"", "on", "default", "oidc", "true", "false", "off"} {
		env := config.NewEnv(map[string]string{"AUTH_MODE": value})
		if err := Validate(env); err != nil {
			t.Fatalf("mode %q: %v", value, err)
		}
	}
	for _, value := range []string{"TRUE", "yes", "secret-value"} {
		err := Validate(config.NewEnv(map[string]string{"AUTH_MODE": value}))
		if err == nil {
			t.Fatalf("invalid mode: got %v", err)
		}
	}
}

func TestConfigureSessionUsesHostOnlyCookie(t *testing.T) {
	cfg := config.Default()
	cfg.App.URL = "https://cms.example"
	cfg.Session.Driver = "cookie"
	cfg.Session.Cookie = "halo-cms_session"
	cfg.Session.Domain = "example.com"
	Configure(cfg, config.NewEnv(nil))
	if cfg.Session.Cookie != "__Host-halo-cms_session_cms" || cfg.Session.Driver != "database" || cfg.Session.Path != "/" || cfg.Session.Domain != "" || cfg.Session.Secure != config.SecureAlways || !cfg.Session.HTTPOnly || cfg.Session.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unsafe session configuration: %+v", cfg.Session)
	}
}
