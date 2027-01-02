package feature_test

import (
	"encoding/json"
	"fmt"
	"image/color"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestPasswordStaffRoleFilterU04(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	role, err := models.CreateRole(ctx, models.Role{Key: "staff_editor", Name: "Staff Editor", ContentScope: "all"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 21 {
		email := fmt.Sprintf("editor%02d@example.com", i)
		if err := models.CreatePasswordMember(ctx, models.User{Name: "Editor", Email: email, Password: "unused"}); err != nil {
			t.Fatal(err)
		}
		user, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := models.AssignRole(ctx, user.ID, role.ID); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := models.UpdatePasswordMember(ctx, user.ID, user.Name, models.MemberInactive); err != nil {
				t.Fatal(err)
			}
		}
	}

	auth.Get("/dashboard/users?role=" + url.QueryEscape(role.ID) + "&sort=email_desc&page=2").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("staffRole", func(v string) bool { return v == role.ID }).
			Where("members.current_page", func(v float64) bool { return v == 2 }).
			Where("members.data", func(v []map[string]any) bool {
				return len(v) == 1 && v[0]["email"] == "editor00@example.com"
			}).Etc()
	})
	auth.Get("/dashboard/users?role=" + url.QueryEscape(role.ID) + "&search=editor00&status=in_trash").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("members.data", func(v []map[string]any) bool {
			return len(v) == 1 && v[0]["email"] == "editor00@example.com"
		}).Etc()
	})
	auth.Get("/dashboard/users?role=unknown-role").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("staffRole", func(v string) bool { return v == "unknown-role" }).
			Where("members.data", func(v []map[string]any) bool { return len(v) == 0 }).Etc()
	})
}

func TestAdminListsU04StaffSearchFilterSortAndU16MediaBulkDelete(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()

	// Create two staff members and deactivate one for U04 search, status filter, and sort.
	const staffPass = "sufficiently long password"
	auth.WithoutRedirects().Post("/dashboard/users", url.Values{
		"name": {"Zara Editor"}, "email": {"zara@example.com"}, "password": {staffPass},
	}).AssertStatus(303)
	auth.WithoutRedirects().Post("/dashboard/users", url.Values{
		"name": {"Aaron Writer"}, "email": {"aaron@example.com"}, "password": {staffPass},
	}).AssertStatus(303)

	aaron, err := model.Query[models.User]().WhereEq("email", "aaron@example.com").First(ctx)
	if err != nil {
		t.Fatalf("load aaron: %v", err)
	}
	auth.PostJSON("/dashboard/users/bulk", map[string]any{
		"action":     "deactivate",
		"userIdsCsv": aaron.ID,
	}).AssertOK()

	// U04: Search by name/email returns only Zara.
	auth.Get("/dashboard/users?search=zara").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("staffSearch", func(v string) bool { return v == "zara" }).
			Where("members.data", func(v []map[string]any) bool {
				return len(v) == 1 && v[0]["email"] == "zara@example.com"
			}).Etc()
	})

	// U04: Status filter "in_trash" returns only inactive Aaron.
	auth.Get("/dashboard/users?status=in_trash").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("staffStatus", func(v string) bool { return v == "in_trash" }).
			Where("members.data", func(v []map[string]any) bool {
				return len(v) == 1 && v[0]["email"] == "aaron@example.com"
			}).Etc()
	})

	// U04: Sort by name_desc places Zara before CMS Admin and Aaron.
	auth.Get("/dashboard/users?sort=name_desc").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("staffSort", func(v string) bool { return v == "name_desc" }).
			Where("members.data.0.email", func(v string) bool { return v == "zara@example.com" }).Etc()
	})

	// U04: Direct request without staff-read/admin permission fails closed (403).
	zaraBrowser := client.NewBrowser()
	zaraBrowser.Post("/auth/login", url.Values{
		"email": {"zara@example.com"}, "password": {staffPass},
	}).AssertRedirect("/dashboard")
	zaraBrowser.Get("/dashboard/users").AssertStatus(http.StatusForbidden)

	// U16: Upload 3 media assets; attach asset 3 to a published entry; verify bulk delete is atomic.
	png1 := tinyPNG(t, 4, 4, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	png2 := tinyPNG(t, 4, 4, color.RGBA{R: 40, G: 50, B: 60, A: 255})
	png3 := tinyPNG(t, 4, 4, color.RGBA{R: 70, G: 80, B: 90, A: 255})
	auth.WithoutRedirects().Upload("/dashboard/media/assets", url.Values{"name": {"Asset One"}}, webtest.File{Field: "file", Name: "one.png", Content: png1}).AssertStatus(303)
	auth.WithoutRedirects().Upload("/dashboard/media/assets", url.Values{"name": {"Asset Two"}}, webtest.File{Field: "file", Name: "two.png", Content: png2}).AssertStatus(303)
	auth.WithoutRedirects().Upload("/dashboard/media/assets", url.Values{"name": {"Asset Three"}}, webtest.File{Field: "file", Name: "three.png", Content: png3}).AssertStatus(303)

	type assetRow struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	assets, err := db.Table("media_assets").Select("id", "name").OrderBy("name").Get[assetRow](ctx)
	if err != nil || len(assets) != 3 {
		t.Fatalf("load assets: %v (count=%d)", err, len(assets))
	}
	byName := map[string]string{}
	for _, a := range assets {
		byName[a.Name] = a.ID
	}

	// Publish a post referencing Asset Three so it cannot be deleted.
	pt := createAndActivateType(t, auth, "Post", "Posts", "posts", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "hero", Label: "Hero", Kind: "media"},
	})
	fID := map[string]string{}
	for _, f := range pt.Fields {
		fID[f.Key] = f.ID
	}
	scope := models.FullAccess(admin.ID)
	vals, _ := json.Marshal(map[string]any{fID["title"]: "Hero Post", fID["hero"]: byName["Asset Three"]})
	docID, err := entries.Write(ctx, scope, pt.ID, "", "create", entries.Input{
		SchemaRevision: pt.CandidateID, OperationID: "u16-hero", ChangesJSON: string(vals), ClearJSON: "[]",
	})
	if err != nil {
		t.Fatalf("create hero post: %v", err)
	}
	entry, _ := entries.Get(ctx, scope, pt.ID, docID, "")
	if err := entries.Publish(ctx, scope, pt.ID, docID, entries.PublicationInput{
		Input: entries.Input{SchemaRevision: pt.CandidateID, ExpectedDraft: entry.DraftID},
	}); err != nil {
		t.Fatalf("publish hero post: %v", err)
	}

	// Unauthorized staff user cannot bulk delete media (403).
	zaraBrowser.Post("/dashboard/media/assets/bulk-delete", url.Values{
		"assetIdsCsv": {byName["Asset One"]},
	}).AssertStatus(http.StatusForbidden)

	// Bulk deleting Asset One + published Asset Three must fail atomically without deleting Asset One!
	auth.Post("/dashboard/media/assets/bulk-delete", url.Values{
		"assetIdsCsv": {byName["Asset One"] + "," + byName["Asset Three"]},
	}).AssertInvalid("form")
	client.AssertDatabaseCount("media_assets", 3)

	// Bulk deleting unreferenced Asset One + Asset Two succeeds cleanly, leaving Asset Three intact.
	auth.WithoutRedirects().Post("/dashboard/media/assets/bulk-delete", url.Values{
		"assetIdsCsv": {byName["Asset One"] + "," + byName["Asset Two"]},
	}).AssertStatus(303)
	client.AssertDatabaseCount("media_assets", 1)
	client.AssertDatabaseHas("media_assets", db.Values{"id": byName["Asset Three"]})
}
