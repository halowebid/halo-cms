package accounts

import (
	"net/http"
	"slices"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func AccessScope(r *web.Request) (models.AccessScope, error) {
	installed := installation(r)
	actor := Actor(r)
	if installed.AuthMode == models.AuthOff {
		return models.FullAccess(actor), nil
	}
	subject, _, signedIn := currentIdentity(r)
	if !signedIn {
		return models.AccessScope{}, nil
	}
	return models.ResolveAccessScope(r, subject, actor, isInstallationAdmin(installed, subject))
}

func RequireDesignTypes(r *web.Request, next web.Next) *web.Response {
	return requireScope(r, next, func(s models.AccessScope) bool { return s.CanDesignTypes })
}

func RequireActivateTypes(r *web.Request, next web.Next) *web.Response {
	return requireScope(r, next, func(s models.AccessScope) bool { return s.CanActivateTypes })
}

func RequireManageContent(r *web.Request, next web.Next) *web.Response {
	return requireScope(r, next, func(s models.AccessScope) bool { return s.CanManageContent })
}

func RequirePublishContent(r *web.Request, next web.Next) *web.Response {
	return requireScope(r, next, func(s models.AccessScope) bool { return s.CanPublishContent })
}

func requireScope(r *web.Request, next web.Next, allowed func(models.AccessScope) bool) *web.Response {
	if installation(r).AuthMode == models.AuthOff {
		inertia.WithoutSSR(r)
		return private(next(r))
	}
	return Require(r, func(r *web.Request) *web.Response {
		scope, err := AccessScope(r)
		if err != nil {
			return web.Fail(err)
		}
		if allowed(scope) {
			return private(next(r))
		}
		return private(web.Abort(http.StatusForbidden))
	})
}

func RequirePermission(permission string) web.MiddlewareFunc {
	return func(r *web.Request, next web.Next) *web.Response {
		if !Enabled(r) {
			return private(web.Abort(http.StatusForbidden))
		}
		return requireScope(r, next, func(scope models.AccessScope) bool { return slices.Contains(scope.AdminPermissions, permission) })
	}
}
