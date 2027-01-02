package integrations

import (
	"context"
	"slices"
	"strings"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

func hasDashboardAccess(scope models.AccessScope) bool {
	return scope.FullAdmin || scope.CanDesignTypes || scope.CanActivateTypes || scope.CanManageContent || scope.CanPublishContent
}

func scopePermittedByAccess(sc string, scope models.AccessScope) bool {
	if scope.FullAdmin {
		return true
	}
	switch sc {
	case "admin:read", "content:read", "media:read", "menus:read":
		return hasDashboardAccess(scope)
	case "admin:write":
		return scope.CanManageContent || scope.CanPublishContent || scope.CanDesignTypes
	case "content:write", "content:draft", "media:write":
		return scope.CanManageContent
	case "content:publish":
		return scope.CanPublishContent
	case "transfer:push", "transfer:pull":
		return false
	default:
		return false
	}
}

// CreateScopedAdminToken mints an owner-bound admin token that cannot exceed the issuer's
// current effective AccessScope ceiling (T04 / R05).
func CreateScopedAdminToken(ctx context.Context, issuerSubject string, issuerScope models.AccessScope, opts TokenOptions) (models.APIToken, string, error) {
	issuerSubject = strings.TrimSpace(issuerSubject)
	if issuerSubject == "" || !hasDashboardAccess(issuerScope) || (!issuerScope.FullAdmin && issuerScope.HasContentMatrix()) {
		return models.APIToken{}, "", models.ErrForbidden
	}
	opts.Audience = models.TokenAudienceAdmin
	opts.OwnerSubject = issuerSubject
	if opts.Creator == "" {
		opts.Creator = issuerScope.Actor
	}

	reqScopes := make([]string, 0, len(opts.Scopes))
	for _, sc := range opts.Scopes {
		trimmed := strings.TrimSpace(sc)
		if trimmed == "" {
			continue
		}
		if !slices.Contains(allowedScopes, trimmed) {
			return models.APIToken{}, "", &models.ValidationError{
				Message: "Unsupported scope requested.",
				Fields:  map[string][]string{"scopesCsv": {"Unknown scope: " + trimmed}},
			}
		}
		if !scopePermittedByAccess(trimmed, issuerScope) {
			return models.APIToken{}, "", models.ErrForbidden
		}
		reqScopes = append(reqScopes, trimmed)
	}
	if len(reqScopes) == 0 {
		reqScopes = []string{"admin:read"}
	}
	opts.Scopes = reqScopes

	// Enforce issuer type-restriction ceiling: a restricted issuer cannot mint an unrestricted token
	// or a token targeting types outside their effective AccessScope.
	if !issuerScope.FullAdmin && len(issuerScope.AllowedTypes) > 0 {
		if len(opts.AllowedTypes) == 0 {
			return models.APIToken{}, "", models.ErrForbidden
		}
		for _, typeKey := range opts.AllowedTypes {
			if !issuerScope.CanAccessType(strings.TrimSpace(typeKey)) {
				return models.APIToken{}, "", models.ErrForbidden
			}
		}
	}

	tok, rawToken, err := CreateTokenWithOptions(ctx, opts)
	if err != nil {
		return models.APIToken{}, "", err
	}
	if strings.TrimSpace(issuerScope.Actor) != "" {
		_, _ = auditactions.Record(ctx, "admin_token.created", issuerScope.Actor, "api_token", tok.ID, map[string]any{
			"ownerSubject": issuerSubject,
			"scopes":       tok.Scopes,
		})
	}
	return tok, rawToken, nil
}

// UpdateOwnedAdminToken updates an owner-bound admin token while enforcing ownership and
// the caller's live effective AccessScope ceiling (T05 / R05).
func UpdateOwnedAdminToken(ctx context.Context, id, callerSubject string, callerScope models.AccessScope, opts TokenOptions) (models.APIToken, error) {
	callerSubject = strings.TrimSpace(callerSubject)
	if callerSubject == "" || !hasDashboardAccess(callerScope) || (!callerScope.FullAdmin && callerScope.HasContentMatrix()) {
		return models.APIToken{}, models.ErrForbidden
	}
	row, err := db.Table("cms_api_tokens").
		Select("id", "audience", "owner_subject", "revoked").
		WhereEq("id", id).
		First[struct {
		ID           string `db:"id"`
		Audience     string `db:"audience"`
		OwnerSubject string `db:"owner_subject"`
		Revoked      bool   `db:"revoked"`
	}](ctx)
	if db.IsNotFound(err) {
		return models.APIToken{}, models.ErrNotFound
	}
	if err != nil {
		return models.APIToken{}, err
	}
	if row.Audience != models.TokenAudienceAdmin {
		return models.APIToken{}, models.ErrNotFound
	}
	if row.Revoked {
		return models.APIToken{}, models.ErrConflict
	}
	if !callerScope.FullAdmin && row.OwnerSubject != callerSubject {
		return models.APIToken{}, models.ErrForbidden
	}

	reqScopes := make([]string, 0, len(opts.Scopes))
	for _, sc := range opts.Scopes {
		trimmed := strings.TrimSpace(sc)
		if trimmed == "" {
			continue
		}
		if !slices.Contains(allowedScopes, trimmed) {
			return models.APIToken{}, &models.ValidationError{
				Message: "Unsupported scope requested.",
				Fields:  map[string][]string{"scopesCsv": {"Unknown scope: " + trimmed}},
			}
		}
		if !scopePermittedByAccess(trimmed, callerScope) {
			return models.APIToken{}, models.ErrForbidden
		}
		reqScopes = append(reqScopes, trimmed)
	}
	if len(reqScopes) == 0 {
		reqScopes = []string{"admin:read"}
	}
	opts.Scopes = reqScopes

	if !callerScope.FullAdmin && len(callerScope.AllowedTypes) > 0 {
		if len(opts.AllowedTypes) == 0 {
			return models.APIToken{}, models.ErrForbidden
		}
		for _, typeKey := range opts.AllowedTypes {
			if !callerScope.CanAccessType(strings.TrimSpace(typeKey)) {
				return models.APIToken{}, models.ErrForbidden
			}
		}
	}
	if opts.AllowedTypes == nil {
		opts.AllowedTypes = []string{}
	}
	if opts.AllowedLocales == nil {
		opts.AllowedLocales = []string{}
	}

	updated, err := UpdateToken(ctx, id, opts)
	if err != nil {
		return models.APIToken{}, err
	}
	if strings.TrimSpace(callerScope.Actor) != "" {
		_, _ = auditactions.Record(ctx, "admin_token.updated", callerScope.Actor, "api_token", updated.ID, map[string]any{
			"scopes": updated.Scopes,
		})
	}
	return updated, nil
}

// RegenerateOwnedToken rotates an admin token secret only when called by the token's owner (T05).
func RegenerateOwnedToken(ctx context.Context, id, callerSubject string) (models.APIToken, string, error) {
	row, err := db.Table("cms_api_tokens").
		Select("id", "owner_subject", "revoked").
		WhereEq("id", id).
		First[struct {
		ID           string `db:"id"`
		OwnerSubject string `db:"owner_subject"`
		Revoked      bool   `db:"revoked"`
	}](ctx)
	if db.IsNotFound(err) {
		return models.APIToken{}, "", models.ErrNotFound
	}
	if err != nil {
		return models.APIToken{}, "", err
	}
	if row.OwnerSubject != "" && row.OwnerSubject != strings.TrimSpace(callerSubject) {
		return models.APIToken{}, "", models.ErrForbidden
	}
	return RegenerateToken(ctx, id)
}

// RevokeOwnedToken allows either the token owner or a full administrator to revoke a token.
func RevokeOwnedToken(ctx context.Context, id, callerSubject string, fullAdmin bool) error {
	row, err := db.Table("cms_api_tokens").
		Select("id", "owner_subject").
		WhereEq("id", id).
		First[struct {
		ID           string `db:"id"`
		OwnerSubject string `db:"owner_subject"`
	}](ctx)
	if db.IsNotFound(err) {
		return models.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !fullAdmin && row.OwnerSubject != strings.TrimSpace(callerSubject) {
		return models.ErrForbidden
	}
	return RevokeToken(ctx, id)
}

// applyLiveOwnerCeiling re-evaluates an owner-bound admin token against its owner's live status
// and current role permissions on every request (T05 / R04).
func applyLiveOwnerCeiling(ctx context.Context, tok models.APIToken) (models.APIToken, error) {
	installed, err := models.InstalledCMS(ctx)
	if err != nil {
		return models.APIToken{}, err
	}
	isAdmin := false
	switch installed.AuthMode {
	case models.AuthOff:
		return tok, nil
	case models.AuthLaravel:
		isAdmin = installed.AdminUserID != nil && *installed.AdminUserID == tok.OwnerSubject
		if !isAdmin {
			member, mErr := models.FindPasswordMember(ctx, tok.OwnerSubject)
			if mErr != nil || member.Status != models.MemberActive {
				// Owner deactivated or deleted: immediately invalidate token!
				return models.APIToken{}, models.ErrNotFound
			}
		}
	case models.AuthOIDC:
		isAdmin = installed.OIDCSubject != nil && *installed.OIDCSubject == tok.OwnerSubject
		if !isAdmin {
			member, mErr := models.FindOIDCMember(ctx, tok.OwnerSubject)
			if mErr != nil || member.Status != models.MemberActive {
				return models.APIToken{}, models.ErrNotFound
			}
		}
	}

	liveScope, err := models.ResolveAccessScope(ctx, tok.OwnerSubject, tok.Creator, isAdmin)
	if err != nil {
		return models.APIToken{}, err
	}
	if !hasDashboardAccess(liveScope) {
		return models.APIToken{}, models.ErrForbidden
	}
	if liveScope.FullAdmin {
		return tok, nil
	}
	if liveScope.HasContentMatrix() {
		return models.APIToken{}, models.ErrForbidden
	}

	// Intersect token scopes with the owner's live effective AccessScope.
	effectiveScopes := make([]string, 0, len(tok.Scopes))
	for _, sc := range tok.Scopes {
		if scopePermittedByAccess(sc, liveScope) {
			effectiveScopes = append(effectiveScopes, sc)
		}
	}
	tok.Scopes = effectiveScopes

	// Intersect token AllowedTypes with the owner's live AllowedTypes.
	if len(liveScope.AllowedTypes) > 0 {
		effectiveTypes := make([]string, 0, len(tok.AllowedTypes))
		for _, tk := range tok.AllowedTypes {
			if liveScope.CanAccessType(tk) {
				effectiveTypes = append(effectiveTypes, tk)
			}
		}
		if len(tok.AllowedTypes) == 0 {
			for tk := range liveScope.AllowedTypes {
				effectiveTypes = append(effectiveTypes, tk)
			}
			slices.Sort(effectiveTypes)
		}
		if len(effectiveTypes) == 0 {
			return models.APIToken{}, models.ErrForbidden
		}
		tok.AllowedTypes = effectiveTypes
	}
	return tok, nil
}
