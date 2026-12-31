package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestAuthorizationMatrixLocaleFieldGrantsFailClosedConditionsAndRevocation(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)

	// Create localized Articles with localized title + body.
	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "body", Label: "Body", Kind: "textarea", Localized: true},
	})
	ids := map[string]string{}
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
	}

	// Admin seeds an article with both en and fr variants.
	enVals, _ := json.Marshal(map[string]any{ids["title"]: "English Title", ids["body"]: "English Body"})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {"authz-en-1"}, "changesJson": {string(enVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})
	frVals, _ := json.Marshal(map[string]any{ids["title"]: "Titre Francais", ids["body"]: "Corps Francais"})
	auth.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "operationId": {"authz-fr-1"}, "changesJson": {string(frVals)}, "clearJson": {"[]"},
	}).AssertValid()

	adminScope := models.FullAccess(admin.Email)

	createMember := func(name, email string) (models.User, string) {
		const pw = "member strong password 2026"
		hashed, err := hash.Make(client.Context(), pw)
		if err != nil {
			t.Fatal(err)
		}
		if err := models.CreatePasswordMember(client.Context(), models.User{Name: name, Email: email, Password: hashed}); err != nil {
			t.Fatal(err)
		}
		u, err := model.Query[models.User]().WhereEq("email", email).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return u, pw
	}

	// 1. Empty locale selection on a localized grant grants NO locale (fail-closed!).
	emptyLocRole, err := models.CreateRole(client.Context(), models.Role{
		Key:              "empty-locale-role",
		Name:             "Empty Locale Role",
		ManageContent:    true,
		ContentScope:     "all",
		AllowedTypes:     []string{"articles"},
		LocaleRestricted: true,
		AllowedLocales:   []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	emptyUser, emptyPass := createMember("No Locale", "nolocale@example.com")
	if _, err := models.AssignRole(client.Context(), emptyUser.ID, emptyLocRole.ID); err != nil {
		t.Fatal(err)
	}
	client.Post("/auth/login", url.Values{"email": {"nolocale@example.com"}, "password": {emptyPass}}).AssertRedirect("/dashboard")
	client.Get("/dashboard/content/" + articleType.ID + "/" + docID + "/edit?locale=en").AssertStatus(http.StatusForbidden)
	client.Get("/dashboard/content/" + articleType.ID + "/" + docID + "/edit?locale=fr").AssertStatus(http.StatusForbidden)
	client.Post("/auth/logout", nil)

	// 2. Authorization Matrix Custom Writer (R01):
	// Two separate roles: Role A allows ONLY en:title; Role B allows ONLY fr:body.
	// Union must permit en:title and fr:body while DENYING fr:title, en:body, and mixed writes!
	enTitleRole, err := models.CreateRole(client.Context(), models.Role{
		Key:           "en-title-writer",
		Name:          "English Title Writer",
		ManageContent: true,
		ContentScope:  "all",
		AllowedTypes:  []string{"articles"},
		LocaleFieldGrants: []models.LocaleFieldGrant{
			{TypeKey: "articles", Locale: "en", Fields: []string{"title"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	frBodyRole, err := models.CreateRole(client.Context(), models.Role{
		Key:           "fr-body-writer",
		Name:          "French Body Writer",
		ManageContent: true,
		ContentScope:  "all",
		AllowedTypes:  []string{"articles"},
		LocaleFieldGrants: []models.LocaleFieldGrant{
			{TypeKey: "articles", Locale: "fr", Fields: []string{"body"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	customUser, customPass := createMember("Custom Writer", "writer@example.com")
	assign1, err := models.AssignRole(client.Context(), customUser.ID, enTitleRole.ID)
	if err != nil {
		t.Fatal(err)
	}
	assign2, err := models.AssignRole(client.Context(), customUser.ID, frBodyRole.ID)
	if err != nil {
		t.Fatal(err)
	}
	client.Post("/auth/login", url.Values{"email": {"writer@example.com"}, "password": {customPass}}).AssertRedirect("/dashboard")

	// Allowed: en:title update!
	enBefore, err := entries.Get(client.Context(), adminScope, articleType.ID, docID, "en")
	if err != nil {
		t.Fatal(err)
	}
	enTitleOnly, _ := json.Marshal(map[string]any{ids["title"]: "Updated English Title"})
	client.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "expectedDraft": {enBefore.DraftID},
		"operationId": {"cw-en-title-ok"}, "changesJson": {string(enTitleOnly)}, "clearJson": {"[]"},
	}).AssertValid()

	// Denied: en:body update!
	enAfterTitle, err := entries.Get(client.Context(), adminScope, articleType.ID, docID, "en")
	if err != nil {
		t.Fatal(err)
	}
	enBodyDenied, _ := json.Marshal(map[string]any{ids["body"]: "Unauthorized English Body"})
	client.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "expectedDraft": {enAfterTitle.DraftID},
		"operationId": {"cw-en-body-deny"}, "changesJson": {string(enBodyDenied)}, "clearJson": {"[]"},
	}).AssertStatus(http.StatusForbidden)

	// Denied: mixed permitted (en:title) + denied (en:body) in one write must fail atomically with zero partial write!
	mixedEn, _ := json.Marshal(map[string]any{ids["title"]: "Mixed Should Not Persist", ids["body"]: "Blocked Body"})
	client.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "expectedDraft": {enAfterTitle.DraftID},
		"operationId": {"cw-en-mixed-deny"}, "changesJson": {string(mixedEn)}, "clearJson": {"[]"},
	}).AssertStatus(http.StatusForbidden)
	enVerify, _ := entries.Get(client.Context(), adminScope, articleType.ID, docID, "en")
	if !strings.Contains(string(enVerify.Values[ids["title"]]), "Updated English Title") {
		t.Fatalf("mixed denied write partially mutated en:title: %+v", enVerify.Values)
	}

	// Allowed: fr:body update!
	frBefore, err := entries.Get(client.Context(), adminScope, articleType.ID, docID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	frBodyOnly, _ := json.Marshal(map[string]any{ids["body"]: "Corps Francais Mis a Jour"})
	client.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "expectedDraft": {frBefore.DraftID},
		"operationId": {"cw-fr-body-ok"}, "changesJson": {string(frBodyOnly)}, "clearJson": {"[]"},
	}).AssertValid()

	// Denied: fr:title update (no cross-pollination from Role A)!
	frAfterBody, _ := entries.Get(client.Context(), adminScope, articleType.ID, docID, "fr")
	frTitleDenied, _ := json.Marshal(map[string]any{ids["title"]: "Unauthorized French Title"})
	client.Patch("/dashboard/content/"+articleType.ID+"/"+docID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"fr"}, "expectedDraft": {frAfterBody.DraftID},
		"operationId": {"cw-fr-title-deny"}, "changesJson": {string(frTitleDenied)}, "clearJson": {"[]"},
	}).AssertStatus(http.StatusForbidden)

	// 3. Immediate role revocation takes effect on the very next request with no stale cache (R04)!
	if err := models.RevokeRoleAssignment(client.Context(), assign1); err != nil {
		t.Fatal(err)
	}
	if err := models.RevokeRoleAssignment(client.Context(), assign2); err != nil {
		t.Fatal(err)
	}
	client.Get("/dashboard/content/" + articleType.ID + "/" + docID + "/edit?locale=en").AssertStatus(http.StatusForbidden)
	client.Post("/auth/logout", nil)

	// 4. Unknown / unregistered condition key fails closed (R03)!
	unknownCondRole, err := models.CreateRole(client.Context(), models.Role{
		Key:           "unknown-cond-role",
		Name:          "Unknown Condition Role",
		ManageContent: true,
		ContentScope:  "all",
		AllowedTypes:  []string{"articles"},
		ConditionKey:  "unregistered_custom_predicate",
	})
	if err != nil {
		t.Fatal(err)
	}
	unknownUser, unknownPass := createMember("Unknown Cond", "unknown@example.com")
	if _, err := models.AssignRole(client.Context(), unknownUser.ID, unknownCondRole.ID); err != nil {
		t.Fatal(err)
	}
	client.Post("/auth/login", url.Values{"email": {"unknown@example.com"}, "password": {unknownPass}}).AssertRedirect("/dashboard")
	client.Get("/dashboard/content/" + articleType.ID).AssertStatus(http.StatusForbidden)
	client.Get("/dashboard/content/" + articleType.ID + "/" + docID + "/edit?locale=en").AssertStatus(http.StatusForbidden)
}
