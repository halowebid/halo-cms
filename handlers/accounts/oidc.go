package accounts

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type verifiedAccount struct {
	Subject string
	Profile profile
}

type accountsTransport struct{}

func (accountsTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	switch request.URL.String() {
	case issuer + "/.well-known/openid-configuration", tokenEndpoint, jwksEndpoint:
		return http.DefaultTransport.RoundTrip(request)
	default:
		return nil, errors.New("Accounts endpoint is not allowed")
	}
}

var accountsHTTP = &http.Client{
	Transport:     accountsTransport{},
	Timeout:       8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func finish(ctx context.Context, config *oauth2.Config, login pendingLogin, code string) (verifiedAccount, int) {
	ctx = oidc.ClientContext(ctx, accountsHTTP)
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return verifiedAccount{}, http.StatusBadGateway
	}
	var metadata struct {
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		JWKSURI               string `json:"jwks_uri"`
	}
	if provider.Claims(&metadata) != nil || metadata.AuthorizationEndpoint != authorizeEndpoint || metadata.TokenEndpoint != tokenEndpoint || metadata.JWKSURI != jwksEndpoint {
		return verifiedAccount{}, http.StatusBadGateway
	}
	token, err := config.Exchange(ctx, code, oauth2.VerifierOption(login.Verifier))
	if err != nil {
		return verifiedAccount{}, http.StatusBadGateway
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return verifiedAccount{}, http.StatusForbidden
	}
	verified, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: config.ClientID, SupportedSigningAlgs: []string{oidc.RS256}}).Verify(ctx, raw)
	if err != nil || subtle.ConstantTimeCompare([]byte(verified.Nonce), []byte(login.Nonce)) != 1 || !validSubject(verified.Subject) {
		return verifiedAccount{}, http.StatusForbidden
	}
	var claims struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if verified.Claims(&claims) != nil {
		return verifiedAccount{}, http.StatusForbidden
	}
	return verifiedAccount{Subject: verified.Subject, Profile: profile{Name: safeProfile(claims.Name, 500, true), Email: safeProfile(claims.Email, 254, false)}}, 0
}

func validSubject(value string) bool {
	if len(value) == 0 || len(value) > 255 {
		return false
	}
	for _, b := range []byte(value) {
		if b < 33 || b > 126 {
			return false
		}
	}
	return true
}

func safeProfile(value string, limit int, utf16Length bool) *string {
	value = strings.TrimSpace(value)
	if value == "" || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return nil
	}
	if utf16Length && len(utf16.Encode([]rune(value))) > limit || !utf16Length && len(value) > limit {
		return nil
	}
	return &value
}
