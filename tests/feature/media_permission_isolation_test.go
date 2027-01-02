package feature_test

import (
	"image/color"
	"net/http"
	"net/url"
	"strings"
	"testing"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestU16MediaPermissionIsolation(t *testing.T) {
	for _, scenario := range []string{"listing", "folder", "file", "references", "update", "replace", "delete", "bulk"} {
		t.Run(scenario, func(t *testing.T) {
			const password = "sufficiently long password"
			client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
			client.Post("/setup", url.Values{
				"setup_token": {setupToken}, "mode": {"on"}, "name": {"Admin"}, "email": {"admin@example.com"},
				"password": {password}, "password_confirmation": {password},
				"site_name": {"Media Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
			}).AssertRedirect("/setup/complete")
			ctx := client.Context()
			admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(ctx)
			if err != nil {
				t.Fatal(err)
			}
			adminBrowser := client.ActingAs(&admin)
			adminBrowser.Post("/dashboard/users", url.Values{"name": {"Writer"}, "email": {"writer@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
			writer, err := model.Query[models.User]().WhereEq("email", "writer@example.com").First(ctx)
			if err != nil {
				t.Fatal(err)
			}
			role, err := models.CreateRole(ctx, models.Role{Key: "own-media", Name: "Own Media", ManageContent: true, ContentScope: "own"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := models.AssignRole(ctx, writer.ID, role.ID); err != nil {
				t.Fatal(err)
			}
			writerBrowser := client.NewBrowser()
			writerBrowser.Post("/auth/login", url.Values{"email": {writer.Email}, "password": {password}}).AssertRedirect("/dashboard")

			folder, err := mediaactions.CreateFolder(ctx, "Private Folder U16", "")
			if err != nil {
				t.Fatal(err)
			}
			image := tinyPNG(t, 4, 4, color.RGBA{R: 20, G: 40, B: 60, A: 255})
			adminBrowser.Upload("/dashboard/media/assets", url.Values{"name": {"Private Asset U16"}, "caption": {"Private Caption U16"}, "folderId": {folder.ID}}, webtest.File{Field: "file", Name: "private.png", Content: image}).AssertRedirect("/dashboard/media?folder=" + folder.ID)
			writerBrowser.Upload("/dashboard/media/assets", url.Values{"name": {"Own Asset U16"}}, webtest.File{Field: "file", Name: "own.png", Content: image}).AssertRedirect("/dashboard/media")
			privateAssets, err := mediaactions.ListAssets(ctx, folder.ID, "", "")
			if err != nil || len(privateAssets) != 1 {
				t.Fatalf("private asset fixture: count=%d error=%v", len(privateAssets), err)
			}
			ownAssets, err := mediaactions.ListAssets(ctx, "", "Own Asset U16", "")
			if err != nil || len(ownAssets) != 1 {
				t.Fatalf("own asset fixture: count=%d error=%v", len(ownAssets), err)
			}
			private := privateAssets[0]
			own := ownAssets[0]
			path := "/dashboard/media/assets/" + private.ID

			switch scenario {
			case "listing":
				response := writerBrowser.Get("/dashboard/media?search=Private")
				if response.Status != http.StatusOK || strings.Contains(response.Body, "Private Asset U16") || strings.Contains(response.Body, "Private Caption U16") {
					t.Errorf("search exposes private asset metadata: status=%d", response.Status)
				}
			case "folder":
				response := writerBrowser.Get("/dashboard/media?folder=" + folder.ID)
				if strings.Contains(response.Body, "Private Asset U16") || strings.Contains(response.Body, "Private Caption U16") {
					t.Errorf("direct folder listing exposes private asset metadata: status=%d", response.Status)
				}
				root := writerBrowser.Get("/dashboard/media")
				if strings.Contains(root.Body, "Private Folder U16") {
					t.Error("folder listing exposes folder containing only another user's asset")
				}
			case "file", "references":
				response := writerBrowser.Get(path + "/" + scenario)
				if response.Status != http.StatusForbidden && response.Status != http.StatusNotFound {
					t.Errorf("direct %s: got %d, want 403 or 404", scenario, response.Status)
				}
			case "update", "replace", "delete", "bulk":
				var response *webtest.Response
				writerBrowser = writerBrowser.WithoutRedirects()
				switch scenario {
				case "update":
					response = writerBrowser.Patch(path, url.Values{"name": {"Forged U16"}, "folderId": {folder.ID}})
				case "replace":
					response = writerBrowser.Upload(path+"/replace", url.Values{}, webtest.File{Field: "file", Name: "replacement.png", Content: tinyPNG(t, 2, 2, color.RGBA{R: 200, A: 255})})
				case "delete":
					response = writerBrowser.Delete(path)
				case "bulk":
					response = writerBrowser.Post("/dashboard/media/assets/bulk-delete", url.Values{"assetIdsCsv": {own.ID + "," + private.ID}})
				}
				if response.Status != http.StatusForbidden && response.Status != http.StatusNotFound {
					t.Errorf("%s other user's asset: got %d, want 403 or 404", scenario, response.Status)
				}
				after, err := mediaactions.GetAsset(ctx, private.ID)
				if err != nil {
					t.Errorf("private asset removed: %v", err)
				} else if after.Name != private.Name || after.SHA256 != private.SHA256 || after.FolderID != private.FolderID {
					t.Errorf("private asset changed: before=%+v after=%+v", private, after)
				}
				if scenario == "bulk" {
					if _, err := mediaactions.GetAsset(ctx, own.ID); err != nil {
						t.Errorf("bulk denial removed authorized asset: %v", err)
					}
				}
			}
		})
	}
}
