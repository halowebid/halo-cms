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

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com"
	"go.laravel.com/auth"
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
	State      string
	Nonce      string
	Verifier   string
	Return     string
	ExpiresAt  time.Time
	SetupProof string
	Site       models.SiteSettings
}

type profile struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
}

func Enabled(r *web.Request) bool {
	mode := installation(r).AuthMode
	return mode == models.AuthLaravel || mode == models.AuthOIDC
}

func RequirePasswordMode(r *web.Request, next web.Next) *web.Response {
	if installation(r).AuthMode != models.AuthLaravel {
		return private(web.Abort(http.StatusNotFound))
	}
	return next(r)
}

func Share(r *web.Request) inertia.Props {
	enabled := Enabled(r)
	subject, identity, signedIn := currentIdentity(r)
	admin := !enabled || signedIn && isInstallationAdmin(installation(r), subject)
	scope, _ := AccessScope(r)
	if scope.AdminPermissions == nil {
		scope.AdminPermissions = []string{}
	}
	props := inertia.Props{
		"adminPermissions":     scope.AdminPermissions,
		"menuAuthEnabled":      enabled,
		"menuStaffInvitations": admin && installation(r).AuthMode == models.AuthLaravel,
		"menuSignedIn":         signedIn,
		"menuManageCMS":        admin,
		"menuDesignTypes":      scope.CanDesignTypes,
		"menuActivateTypes":    scope.CanActivateTypes,
		"menuManageContent":    scope.CanManageContent,
		"menuPublishContent":   scope.CanPublishContent,
	}
	if site := installation(r).Settings(); site.Name != "" {
		props["name"] = site.Name
	}
	if signedIn && r.URL.Path == "/" {
		props["menuIdentity"] = inertia.Defer(func(context.Context) (profile, error) {
			return identity, nil
		})
	}
	return props
}

func Check(r *web.Request, next web.Next) *web.Response {
	if installation(r).AuthMode != models.AuthOIDC {
		return next(r)
	}
	s := r.Session()
	_, _, signedIn := currentIdentity(r)
	signedOut, _ := s.Value[bool](signedOutKey)
	_, awaitingAccess := s.Value[string](oidcRequestKey)
	destination := documentDestination(r)
	if destination != "" && !signedIn && !signedOut && !awaitingAccess {
		guestReturn, _ := s.Value[string](guestReturnKey)
		pending, exists := s.Value[pendingLogin](pendingKey)
		if guestReturn == destination {
			s.Forget(guestReturnKey)
		} else if !exists || !time.Now().Before(pending.ExpiresAt) {
			settings := laravel.ServicesOf[*Settings](r)
			if _, ok := settings.oauthConfig(); ok {
				return begin(r, settings, destination, "")
			}
		}
	}
	return next(r).WithHeader("Cache-Control", "no-store")
}

func CanManageContent(r *web.Request) bool {
	installed := installation(r)
	if installed.AuthMode == models.AuthOff {
		return true
	}
	subject, _, signedIn := currentIdentity(r)
	return signedIn && isInstallationAdmin(installed, subject)
}

func Actor(r *web.Request) string {
	if installation(r).AuthMode == models.AuthOff {
		return "scope:trusted-network"
	}
	subject, _, ok := currentIdentity(r)
	if !ok {
		return ""
	}
	return "staff:" + subject
}

func Subject(r *web.Request) string {
	if installation(r).AuthMode == models.AuthOff {
		return "trusted-network"
	}
	subject, _, ok := currentIdentity(r)
	if !ok {
		return ""
	}
	return subject
}

func RequireDashboard(r *web.Request, next web.Next) *web.Response {
	if installation(r).AuthMode == models.AuthOff {
		return private(next(r))
	}
	return Require(r, next)
}

func Require(r *web.Request, next web.Next) *web.Response {
	inertia.WithoutSSR(r)
	if !Enabled(r) {
		return private(web.Abort(http.StatusNotFound))
	}
	if _, ok := laravel.ServicesOf[*Settings](r).oauthConfig(); installation(r).AuthMode == models.AuthOIDC && !ok {
		return failure(http.StatusServiceUnavailable)
	}
	if _, _, ok := currentIdentity(r); ok {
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
	if _, _, ok := currentIdentity(r); ok {
		return private(web.Redirect("/account"))
	}
	if installation(r).AuthMode == models.AuthLaravel {
		return private(inertia.Render("password-login"))
	}
	settings := laravel.ServicesOf[*Settings](r)
	if _, ok := settings.oauthConfig(); !ok {
		return failure(http.StatusServiceUnavailable)
	}
	return begin(r, settings, "", "")
}

func Callback(r *web.Request) *web.Response {
	installed := installation(r)
	if installed.AuthMode != "" && installed.AuthMode != models.AuthOIDC {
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
	setup := login.SetupProof != ""
	if setup {
		if installed.AuthMode != "" || subtle.ConstantTimeCompare([]byte(login.SetupProof), []byte(settings.setupProof(r))) != 1 {
			return failure(http.StatusForbidden)
		}
	} else if installed.AuthMode != models.AuthOIDC {
		return failure(http.StatusForbidden)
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
	accessKey := ""
	if setup {
		if err := (models.Installation{AuthMode: models.AuthOIDC, OIDCSubject: &account.Subject}).Save(r, login.Site); err != nil {
			return installationError(err)
		}
	} else if !isInstallationAdmin(installed, account.Subject) {
		var response *web.Response
		accessKey, response = oidcMemberSignIn(r, login, account.Subject)
		if response != nil {
			return response
		}
	}
	r.Session().Regenerate()
	r.Session().Forget(signedOutKey, guestReturnKey, oidcRequestKey)
	r.Session().Put(oidcMemberKey, accessKey)
	r.Session().Put(subjectKey, account.Subject)
	r.Session().Put(profileKey, account.Profile)
	if setup {
		return installationComplete(r)
	}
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
	if installation(r).AuthMode == models.AuthLaravel {
		if err := auth.Logout(r); err != nil {
			return web.Fail(err)
		}
	} else {
		r.Session().Invalidate()
	}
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
	subject, identity, ok := currentIdentity(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	inertia.WithoutSSR(r)
	inertia.EncryptHistory(r)
	return private(inertia.Render("account", inertia.Props{"account": map[string]string{"subject": subject}, "profile": identity}))
}

func currentIdentity(r *web.Request) (string, profile, bool) {
	installed := installation(r)
	switch installed.AuthMode {
	case models.AuthLaravel:
		user := models.CurrentUser(r)
		if user != nil {
			if isInstallationAdmin(installed, user.ID) {
				return user.ID, profile{Name: &user.Name, Email: &user.Email}, true
			}
			if key, ok := r.Session().Value[string](passwordMemberKey); ok && key != "" {
				member, err := models.FindPasswordMember(r, user.ID)
				if err == nil && member.Status == models.MemberActive && member.AccessKey == key {
					return user.ID, profile{Name: &user.Name, Email: &user.Email}, true
				}
			}
		}
	case models.AuthOIDC:
		subject, ok := r.Session().Value[string](subjectKey)
		if ok && oidcIdentityAllowed(r, installed, subject) {
			identity, _ := r.Session().Value[profile](profileKey)
			return subject, identity, true
		}
	}
	return "", profile{}, false
}

func begin(r *web.Request, settings *Settings, destination, setupProof string, site ...models.SiteSettings) *web.Response {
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
	pending := pendingLogin{State: state, Nonce: nonce, Verifier: verifier, Return: destination, SetupProof: setupProof, ExpiresAt: time.Now().Add(loginLifetime)}
	if len(site) > 0 {
		pending.Site = site[0]
	}
	r.Session().Put(pendingKey, pending)
	location := config.AuthCodeURL(state, options...)
	if r.Header.Get("X-Inertia") != "" {
		return private(inertia.Location(location))
	}
	response := web.Redirect(location)
	if destination != "" || setupProof != "" {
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
