package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/releases"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestReleaseChangesRequirePublishPermissionForEachItem(t *testing.T) {
	client, admin, user := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + user.ID)
	article := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
	})
	values, err := json.Marshal(map[string]string{article.Fields[0].ID: "Release entry"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/dashboard/content/" + article.ID
	admin.Post(path, url.Values{"schemaRevision": {article.CandidateID}, "locale": {"en"}, "operationId": {"create-release-entry"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	var entry models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { entry = value; return value.ID != "" }).Etc()
	})
	admin.Patch(path+"/"+entry.ID, url.Values{"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "expectedDraft": {""}, "operationId": {"create-french-release-entry"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()

	const password = "sufficiently long password"
	admin.Post("/dashboard/users", url.Values{"name": {"Release staff"}, "email": {"release-staff@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	staffUser, err := model.Query[models.User]().WhereEq("email", "release-staff@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []struct{ name, key, actions, locale, scope string }{
		{"English owner publisher", "english_owner_publisher", `["create","read","publish"]`, "en", "own"},
		{"French reader", "french_reader_release", `["read"]`, "fr", "all"},
		{"English reader", "english_reader_release", `["read"]`, "en", "all"},
	} {
		admin.Post("/dashboard/roles", url.Values{"name": {role.name}, "key": {role.key}, "contentScope": {role.scope}, "contentActionsJson": {`{"articles":` + role.actions + `}`}, "localeRestricted": {"true"}, "allowedLocalesJson": {`["` + role.locale + `"]`}}).AssertRedirect("/dashboard/users")
	}
	roles, err := models.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assigned := 0
	for _, role := range roles {
		if role.Key == "english_owner_publisher" || role.Key == "french_reader_release" || role.Key == "english_reader_release" {
			if _, err := models.AssignRole(ctx, staffUser.ID, role.ID); err != nil {
				t.Fatal(err)
			}
			assigned++
		}
	}
	if assigned != 3 {
		t.Fatal("expected all release roles")
	}
	admin.Post("/dashboard/users", url.Values{"name": {"Release reader"}, "email": {"release-reader@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	readerUser, err := model.Query[models.User]().WhereEq("email", "release-reader@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.Key == "english_reader_release" {
			if _, err := models.AssignRole(ctx, readerUser.ID, role.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	reader := client.NewBrowser()
	reader.Post("/auth/login", url.Values{"email": {readerUser.Email}, "password": {password}}).AssertRedirect("/dashboard")
	staff := client.NewBrowser()
	staff.Post("/auth/login", url.Values{"email": {staffUser.Email}, "password": {password}}).AssertRedirect("/dashboard")
	staff.Post(path, url.Values{"schemaRevision": {article.CandidateID}, "locale": {"en"}, "operationId": {"create-own-entry"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	var own models.Entry
	staff.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(items []models.Entry) bool {
			for _, item := range items {
				if item.ID != entry.ID {
					own = item
				}
			}
			return own.ID != ""
		}).Etc()
	})
	admin.Patch(path+"/"+own.ID, url.Values{"schemaRevision": {article.CandidateID}, "locale": {"fr"}, "expectedDraft": {""}, "operationId": {"create-own-french"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()

	release, err := releases.Create(ctx, scope, releases.ReleaseInput{Name: "Publisher release"})
	if err != nil {
		t.Fatal(err)
	}
	releasePath := "/dashboard/releases/" + release.ID
	reader.Post(releasePath+"/items", url.Values{"typeId": {article.ID}, "documentId": {entry.ID}, "locale": {"en"}}).AssertStatus(http.StatusForbidden)
	for _, locale := range []string{"en", "fr"} {
		staff.Post(releasePath+"/items", url.Values{"typeId": {article.ID}, "documentId": {entry.ID}, "locale": {locale}}).AssertStatus(http.StatusForbidden)
	}
	staff.Post(releasePath+"/items", url.Values{"typeId": {article.ID}, "documentId": {own.ID}, "locale": {"fr"}}).AssertStatus(http.StatusForbidden)
	current, err := releases.Get(ctx, scope, release.ID)
	if err != nil || len(current.Items) != 0 {
		t.Fatalf("unauthorized add changed release: %+v %v", current, err)
	}
	_, err = releases.AddItems(ctx, scope, release.ID, []releases.ItemInput{{TypeID: article.ID, DocumentID: entry.ID, Locale: "en"}, {TypeID: article.ID, DocumentID: entry.ID, Locale: "fr"}})
	if err != nil {
		t.Fatal(err)
	}
	current, err = releases.Get(ctx, scope, release.ID)
	if err != nil || len(current.Items) != 2 {
		t.Fatalf("expected two release items: %+v %v", current, err)
	}
	staff.Patch(releasePath+"/items/"+current.Items[0].ID, url.Values{"action": {"unpublish"}}).AssertStatus(http.StatusForbidden)
	staff.Patch(releasePath, url.Values{"name": {"Publisher release"}, "scheduledAt": {time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, "timezone": {"UTC"}}).AssertStatus(http.StatusForbidden)
	current, err = releases.Get(ctx, scope, release.ID)
	if err != nil || current.ScheduledAt != "" || current.Items[0].Action != models.ReleaseActionPublish {
		t.Fatalf("unauthorized changes persisted: %+v %v", current, err)
	}
	ownRelease, err := releases.Create(ctx, scope, releases.ReleaseInput{Name: "Own release"})
	if err != nil {
		t.Fatal(err)
	}
	ownPath := "/dashboard/releases/" + ownRelease.ID
	staff.Post(ownPath+"/items", url.Values{"typeId": {article.ID}, "documentId": {own.ID}, "locale": {"en"}}).AssertRedirect("/dashboard/releases")
	ownRelease, err = releases.Get(ctx, scope, ownRelease.ID)
	if err != nil || len(ownRelease.Items) != 1 {
		t.Fatalf("expected own item: %+v %v", ownRelease, err)
	}
	staff.Patch(ownPath+"/items/"+ownRelease.Items[0].ID, url.Values{"action": {"unpublish"}}).AssertRedirect("/dashboard/releases")
	staff.Patch(ownPath, url.Values{"name": {"Own release"}, "scheduledAt": {time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, "timezone": {"UTC"}}).AssertRedirect("/dashboard/releases")
	ownRelease, err = releases.Get(ctx, scope, ownRelease.ID)
	if err != nil || ownRelease.ScheduledAt == "" || ownRelease.Items[0].Action != models.ReleaseActionUnpublish {
		t.Fatalf("authorized changes missing: %+v %v", ownRelease, err)
	}
	previousSchedule := ownRelease.ScheduledAt
	_, err = releases.AddItems(ctx, scope, ownRelease.ID, []releases.ItemInput{{TypeID: article.ID, DocumentID: own.ID, Locale: "fr"}})
	if err != nil {
		t.Fatal(err)
	}
	staff.Patch(ownPath, url.Values{"name": {"Own release"}, "scheduledAt": {time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)}, "timezone": {"UTC"}}).AssertStatus(http.StatusForbidden)
	ownRelease, err = releases.Get(ctx, scope, ownRelease.ID)
	if err != nil || ownRelease.ScheduledAt != previousSchedule {
		t.Fatalf("unauthorized schedule changed: %+v %v", ownRelease, err)
	}
	unchanged, err := entries.Get(ctx, scope, article.ID, entry.ID, "en")
	if err != nil || unchanged.PublishedID != "" {
		t.Fatalf("entry published unexpectedly: %+v %v", unchanged, err)
	}
}
