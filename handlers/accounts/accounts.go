package accounts

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"golang.org/x/oauth2"
)

const (
	issuer            = "https://accounts.yopem.com"
	authorizeEndpoint = issuer + "/authorize"
	tokenEndpoint     = issuer + "/api/oidc/token"
	jwksEndpoint      = issuer + "/.well-known/jwks.json"
	loginLifetime     = 5 * time.Minute
	pendingKey        = "yopem_login"
	subjectKey        = "yopem_subject"
	profileKey        = "yopem_profile"
	guestReturnKey    = "yopem_guest_return"
	signedOutKey      = "yopem_signed_out"
)

type pendingLogin struct {
	State     string
	Nonce     string
	Verifier  string
	Return    string
	ExpiresAt time.Time
}

type profile struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
}

func Enabled(r *web.Request) bool {
	return laravel.ServicesOf[*Settings](r).enabled
}

func Share(r *web.Request) inertia.Props {
	enabled := Enabled(r)
	_, signedIn := r.Session().Value[string](subjectKey)
	signedIn = enabled && signedIn
	props := inertia.Props{"menuAuthEnabled": enabled, "menuSignedIn": signedIn}
	if signedIn && r.URL.Path == "/" {
		identity, _ := r.Session().Value[profile](profileKey)
		props["menuIdentity"] = inertia.Defer(func(context.Context) (profile, error) {
			return identity, nil
		})
	}
	return props
}

func Check(r *web.Request, next web.Next) *web.Response {
	if !Enabled(r) {
		return next(r)
	}
	s := r.Session()
	_, signedIn := s.Value[string](subjectKey)
	signedOut, _ := s.Value[bool](signedOutKey)
	destination := documentDestination(r)
	if destination != "" && !signedIn && !signedOut {
		guestReturn, _ := s.Value[string](guestReturnKey)
		pending, exists := s.Value[pendingLogin](pendingKey)
		if guestReturn == destination {
			s.Forget(guestReturnKey)
		} else if !exists || !time.Now().Before(pending.ExpiresAt) {
			settings := laravel.ServicesOf[*Settings](r)
			if _, ok := settings.oauthConfig(); ok {
				return begin(r, settings, destination)
			}
		}
	}
	return next(r).WithHeader("Cache-Control", "no-store")
}

func Require(r *web.Request, next web.Next) *web.Response {
	inertia.WithoutSSR(r)
	if !Enabled(r) {
		return private(web.Abort(http.StatusNotFound))
	}
	if _, ok := laravel.ServicesOf[*Settings](r).oauthConfig(); !ok {
		return failure(http.StatusServiceUnavailable)
	}
	if _, ok := r.Session().Value[string](subjectKey); ok {
		return next(r)
	}
	if r.Header.Get("X-Inertia") != "" {
		return private(inertia.Location("/auth/login"))
	}
	return private(web.Redirect("/auth/login"))
}

func Login(r *web.Request) *web.Response {
	if !Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	settings := laravel.ServicesOf[*Settings](r)
	if _, ok := settings.oauthConfig(); !ok {
		return failure(http.StatusServiceUnavailable)
	}
	if _, ok := r.Session().Value[string](subjectKey); ok {
		return private(web.Redirect("/account"))
	}
	return begin(r, settings, "")
}

func Callback(r *web.Request) *web.Response {
	if !Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	settings := laravel.ServicesOf[*Settings](r)
	config, ok := settings.oauthConfig()
	if !ok {
		return failure(http.StatusServiceUnavailable)
	}
	login, exists := r.Session().Value[pendingLogin](pendingKey)
	query := r.URL.Query()
	if !exists || !login.valid(query.Get("state")) {
		return failure(http.StatusBadRequest)
	}
	r.Session().Forget(pendingKey)
	claimed, err := cache.Use("database").Add(r, "yopem-callback:"+login.State, true, loginLifetime)
	if err != nil {
		return failure(http.StatusServiceUnavailable)
	}
	if !claimed {
		return failure(http.StatusBadRequest)
	}
	if failureCode := query.Get("error"); failureCode != "" {
		if login.Return != "" && requiresInteraction(failureCode) {
			r.Session().Put(guestReturnKey, login.Return)
			return private(web.Redirect(login.Return).WithStatus(http.StatusSeeOther))
		}
		return failure(http.StatusForbidden)
	}
	code := query.Get("code")
	if code == "" || len(code) > 8192 {
		return failure(http.StatusBadRequest)
	}
	account, status := finish(r, config, login, code)
	if status != 0 {
		return failure(status)
	}
	r.Session().Regenerate()
	r.Session().Forget(signedOutKey, guestReturnKey)
	r.Session().Put(subjectKey, account.Subject)
	r.Session().Put(profileKey, account.Profile)
	destination := login.Return
	if destination == "" {
		destination = "/account"
	}
	return private(web.Redirect(destination))
}

func Logout(r *web.Request) *web.Response {
	if !Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	r.Session().Invalidate()
	r.Session().Put(signedOutKey, true)
	inertia.ClearHistory(r)
	if r.Header.Get("X-Inertia") != "" {
		return private(inertia.Location("/signed-out"))
	}
	return private(web.Redirect("/signed-out").WithStatus(http.StatusSeeOther))
}

func Show(r *web.Request) *web.Response {
	if !Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	subject, ok := r.Session().Value[string](subjectKey)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	identity, _ := r.Session().Value[profile](profileKey)
	inertia.WithoutSSR(r)
	inertia.EncryptHistory(r)
	return private(inertia.Render("account", inertia.Props{"account": map[string]string{"subject": subject}, "profile": identity}))
}

func begin(r *web.Request, settings *Settings, destination string) *web.Response {
	config, ok := settings.oauthConfig()
	if !ok {
		return failure(http.StatusServiceUnavailable)
	}
	state, err := randomString()
	if err != nil {
		return failure(http.StatusServiceUnavailable)
	}
	nonce, err := randomString()
	if err != nil {
		return failure(http.StatusServiceUnavailable)
	}
	verifier := oauth2.GenerateVerifier()
	options := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("nonce", nonce)}
	if destination != "" {
		options = append(options, oauth2.SetAuthURLParam("prompt", "none"))
	}
	r.Session().Put(pendingKey, pendingLogin{State: state, Nonce: nonce, Verifier: verifier, Return: destination, ExpiresAt: time.Now().Add(loginLifetime)})
	response := web.Redirect(config.AuthCodeURL(state, options...))
	if destination != "" {
		response.WithStatus(http.StatusSeeOther)
	}
	return private(response)
}

func randomString() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func (p pendingLogin) valid(state string) bool {
	return state != "" && len(state) <= 256 && time.Now().Before(p.ExpiresAt) && subtle.ConstantTimeCompare([]byte(state), []byte(p.State)) == 1
}

func documentDestination(r *web.Request) string {
	if r.Method != http.MethodGet || r.Header.Get("Sec-Fetch-Mode") != "navigate" || (r.Header.Get("Sec-Fetch-Dest") != "document" && r.Header.Get("Sec-Fetch-Dest") != "empty") || r.Header.Get("X-Inertia") != "" || r.Header.Get("Sec-Purpose") != "" || r.Header.Get("Purpose") != "" {
		return ""
	}
	path := r.URL.RequestURI()
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, "\\") {
		return ""
	}
	return path
}

func requiresInteraction(value string) bool {
	switch value {
	case "login_required", "consent_required", "interaction_required", "account_selection_required":
		return true
	}
	return false
}

func private(response *web.Response) *web.Response {
	return response.WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "no-referrer")
}

func failure(status int) *web.Response {
	return private(web.View("sign-in-error", nil).WithStatus(status))
}

func (s *Settings) oauthConfig() (*oauth2.Config, bool) {
	callback, ok := callbackURL(s.appURL, s.redirectURI, s.environment)
	if !ok || strings.TrimSpace(s.clientID) == "" || strings.TrimSpace(s.clientSecret) == "" {
		return nil, false
	}
	return &oauth2.Config{ClientID: s.clientID, ClientSecret: s.clientSecret, RedirectURL: callback, Scopes: []string{"openid", "profile", "email"}, Endpoint: oauth2.Endpoint{AuthURL: authorizeEndpoint, TokenURL: tokenEndpoint}}, true
}

func callbackURL(base, override, environment string) (string, bool) {
	expected := strings.TrimRight(base, "/") + "/auth/callback"
	if override != "" && override != expected {
		return "", false
	}
	u, err := url.Parse(expected)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "/auth/callback" {
		return "", false
	}
	local := (environment == "local" || environment == "testing") && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
	return expected, u.Scheme == "https" || local && u.Scheme == "http"
}
