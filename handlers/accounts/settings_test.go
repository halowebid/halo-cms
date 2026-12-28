package accounts

import (
	"net/http"
	"testing"

	"go.laravel.com/config"
)

func TestValidateAuthMode(t *testing.T) {
	for _, value := range []string{"", "true", "false", "off"} {
		env := config.NewEnv(map[string]string{"AUTH_MODE": value})
		if err := Validate(env); err != nil {
			t.Fatalf("mode %q: %v", value, err)
		}
	}
	for _, value := range []string{"TRUE", "yes", "secret-value"} {
		err := Validate(config.NewEnv(map[string]string{"AUTH_MODE": value}))
		if err == nil || err.Error() != "AUTH_MODE must be true, false, or off" {
			t.Fatalf("invalid mode: got %v", err)
		}
	}
}

func TestConfigureSessionOnlyForEnabledAccounts(t *testing.T) {
	for _, mode := range []string{"", "off", "false"} {
		cfg := config.Default()
		before := cfg.Session
		Configure(cfg, config.NewEnv(map[string]string{"AUTH_MODE": mode}))
		if cfg.Session != before {
			t.Fatalf("mode %q changed session configuration", mode)
		}
	}
	cfg := config.Default()
	cfg.Session.Driver = "cookie"
	cfg.Session.Cookie = "halo-cms_session"
	cfg.Session.Domain = "example.com"
	Configure(cfg, config.NewEnv(map[string]string{"AUTH_MODE": "true"}))
	if cfg.Session.Cookie != "__Host-halo-cms_session_oidc" || cfg.Session.Driver != "database" || cfg.Session.Path != "/" || cfg.Session.Domain != "" || cfg.Session.Secure != config.SecureAlways || !cfg.Session.HTTPOnly || cfg.Session.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unsafe session configuration: %+v", cfg.Session)
	}
}
