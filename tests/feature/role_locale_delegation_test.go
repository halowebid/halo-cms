package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
)

func TestRoleDelegationRespectsLocaleFieldCeiling(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	admin.Post("/dashboard/users", url.Values{"name": {"Delegate"}, "email": {"locale-delegate@example.com"}, "password": {"sufficiently long password"}}).AssertRedirect("/dashboard/users")
	user, err := model.Query[models.User]().WhereEq("email", "locale-delegate@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ceiling, err := models.CreateRole(ctx, models.Role{
		Name: "Locale delegate", Key: "locale_delegate", AdminPermissions: []string{"roles.create"},
		ManageContent: true, ContentScope: "own", AllowedTypes: []string{"articles"},
		LocaleRestricted: true, AllowedLocales: []string{"en"},
		LocaleFieldGrants: []models.LocaleFieldGrant{{TypeKey: "articles", Locale: "en", Fields: []string{"title"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, user.ID, ceiling.ID); err != nil {
		t.Fatal(err)
	}
	actor := client.NewBrowser()
	actor.Post("/auth/login", url.Values{"email": {user.Email}, "password": {"sufficiently long password"}}).AssertRedirect("/dashboard")

	cases := []struct {
		name, key, types, locales, grants string
		status                            int
	}{
		{"Unrestricted fields", "wide_fields", `["articles"]`, `["en"]`, `[]`, 403},
		{"Unrestricted types", "wide_types", `[]`, `["en"]`, `[]`, 403},
		{"Other locale", "wide_locale", `["articles"]`, `["fr"]`, `[]`, 403},
		{"Other field", "wide_field", `["articles"]`, `["en"]`, `[{"typeKey":"articles","locale":"en","fields":["body"]}]`, 403},
		{"Allowed field", "allowed_field", `["articles"]`, `["en"]`, `[{"typeKey":"articles","locale":"en","fields":["title"]}]`, 201},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actor.PostJSON("/dashboard/roles", map[string]string{
				"name": tc.name, "key": tc.key, "manageContent": "true", "contentScope": "own",
				"allowedTypesJson": tc.types, "localeRestricted": "true", "allowedLocalesJson": tc.locales,
				"localeFieldGrantsJson": tc.grants,
			}).AssertStatus(tc.status)
		})
	}
	roles, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(roles) != 2 {
		t.Fatalf("expected only the ceiling and permitted role, got %+v", roles)
	}

	unrestricted, err := models.CreateRole(ctx, models.Role{
		Name: "All English fields", Key: "all_english_fields", ManageContent: true,
		ContentScope: "own", AllowedTypes: []string{"articles"},
		LocaleRestricted: true, AllowedLocales: []string{"en"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, user.ID, unrestricted.ID); err != nil {
		t.Fatal(err)
	}
	actor.PostJSON("/dashboard/roles", map[string]string{
		"name": "All permitted fields", "key": "all_permitted_fields", "manageContent": "true",
		"contentScope": "own", "allowedTypesJson": `["articles"]`,
		"localeRestricted": "true", "allowedLocalesJson": `["en"]`,
	}).AssertStatus(201)
}
