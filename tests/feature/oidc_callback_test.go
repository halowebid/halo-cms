package feature_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

const testAccountsIssuer = "https://accounts.yopem.com"

func TestOIDCCallbackRequestsAccessOnlyAfterVerifiedInteractiveSignIn(t *testing.T) {
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"APP_URL": "https://halo-cms.example", "AUTH_MODE": "oidc",
		"OIDC_CLIENTS_CLIENT_ID": "cms-test-client", "OIDC_CLIENTS_CLIENT_SECRET": "test-client-secret",
	}))
	admin := "oidc-admin"
	if err := (models.Installation{AuthMode: models.AuthOIDC, OIDCSubject: &admin}).Save(client.Context()); err != nil {
		t.Fatal(err)
	}
	provider := fakeAccountsProvider(t)
	passive := client.WithHeader("Sec-Fetch-Mode", "navigate").WithHeader("Sec-Fetch-Dest", "document").Get("/").AssertStatus(303)
	client.Get(provider.callbackURL(t, passive.Header.Get("Location"))).AssertRedirect("/")
	client.AssertDatabaseMissing("cms_oidc_members", db.Values{"status": models.MemberPending})

	login := client.Get("/auth/login").AssertStatus(302)
	client.Get(provider.callbackURL(t, login.Header.Get("Location"))).AssertRedirect("/auth/access-request")
	request, err := models.FindOIDCMember(client.Context(), "oidc-requester")
	if err != nil || request.Status != models.MemberPending {
		t.Fatalf("expected a pending request, got %q: %v", request.Status, err)
	}
	client.Get("/auth/access-request").AssertOK().AssertInertia("access-request").AssertProp("reference", request.ID)
	client.Get("/dashboard").AssertRedirect("/auth/login")

	client.WithSession(map[string]any{"yopem_subject": admin}).
		Post("/dashboard/users/requests/"+request.ID, url.Values{"status": {models.MemberActive}}).
		AssertRedirect("/dashboard/users")
	client.Post("/auth/logout", nil).AssertRedirect("/signed-out")
	login = client.Get("/auth/login").AssertStatus(302)
	client.Get(provider.callbackURL(t, login.Header.Get("Location"))).AssertRedirect("/account")
	client.Get("/dashboard").AssertOK().AssertProp("menuManageCMS", false)
	client.Get("/dashboard/users").AssertStatus(403)
}

type accountsProvider struct {
	key   *rsa.PrivateKey
	nonce string
}

func fakeAccountsProvider(t *testing.T) *accountsProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	provider := &accountsProvider{key: key}
	original := http.DefaultTransport
	http.DefaultTransport = provider
	t.Cleanup(func() { http.DefaultTransport = original })
	return provider
}

func (p *accountsProvider) callbackURL(t *testing.T, location string) string {
	t.Helper()
	request, err := url.Parse(location)
	if err != nil || request.Query().Get("nonce") == "" || request.Query().Get("state") == "" {
		t.Fatalf("invalid authorization redirect: %v", err)
	}
	p.nonce = request.Query().Get("nonce")
	return "/auth/callback?" + url.Values{"state": {request.Query().Get("state")}, "code": {"provider-test-code"}}.Encode()
}

func (p *accountsProvider) RoundTrip(request *http.Request) (*http.Response, error) {
	var body string
	switch request.URL.String() {
	case testAccountsIssuer + "/.well-known/openid-configuration":
		body = fmt.Sprintf(`{"issuer":%q,"authorization_endpoint":%q,"token_endpoint":%q,"jwks_uri":%q}`, testAccountsIssuer,
			testAccountsIssuer+"/authorize", testAccountsIssuer+"/api/oidc/token", testAccountsIssuer+"/.well-known/jwks.json")
	case testAccountsIssuer + "/.well-known/jwks.json":
		body = fmt.Sprintf(`{"keys":[{"kty":"RSA","alg":"RS256","use":"sig","kid":"test","n":%q,"e":%q}]}`,
			base64.RawURLEncoding.EncodeToString(p.key.N.Bytes()), base64.RawURLEncoding.EncodeToString(big.NewInt(int64(p.key.E)).Bytes()))
	case testAccountsIssuer + "/api/oidc/token":
		if request.ParseForm() != nil || request.Form.Get("code_verifier") == "" || request.Form.Get("code") != "provider-test-code" {
			return nil, fmt.Errorf("invalid OAuth token request")
		}
		token, err := p.idToken()
		if err != nil {
			return nil, err
		}
		body = fmt.Sprintf(`{"access_token":"test-access-token","token_type":"Bearer","id_token":%q}`, token)
	default:
		return nil, fmt.Errorf("unexpected Accounts test endpoint")
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func (p *accountsProvider) idToken() (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"test"}`))
	claims := fmt.Sprintf(`{"iss":%q,"sub":"oidc-requester","aud":"cms-test-client","nonce":%q,"iat":%d,"exp":%d}`,
		testAccountsIssuer, p.nonce, time.Now().Unix(), time.Now().Add(time.Minute).Unix())
	payload := header + "." + base64.RawURLEncoding.EncodeToString([]byte(claims))
	digest := sha256.Sum256([]byte(payload))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return payload + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
