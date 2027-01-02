package feature_test

import (
	"context"
	"encoding/json"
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

func TestMediaAIMetadataAuthorizationAndConcurrentEdits(t *testing.T) {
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
	role, err := models.CreateRole(ctx, models.Role{Key: "own-media", Name: "Own media", ManageContent: true, ContentScope: "own"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.AssignRole(ctx, writer.ID, role.ID); err != nil {
		t.Fatal(err)
	}
	writerBrowser := client.NewBrowser()
	writerBrowser.Post("/auth/login", url.Values{"email": {writer.Email}, "password": {password}}).AssertRedirect("/dashboard")
	writerBrowser = writerBrowser.WithoutRedirects()
	adminBrowser.Upload("/dashboard/media/assets", url.Values{"name": {"Private image"}, "caption": {"Private caption"}}, webtest.File{
		Field: "file", Name: "private.png", Content: tinyPNG(t, 4, 4, color.RGBA{R: 20, A: 255}),
	}).AssertRedirect("/dashboard/media")
	assets, err := mediaactions.ListAssets(ctx, "", "Private image", "")
	if err != nil || len(assets) != 1 {
		t.Fatalf("private asset: count=%d error=%v", len(assets), err)
	}
	asset := assets[0]
	response := adminBrowser.PostJSON("/dashboard/media/ai-metadata/backfill", map[string]string{"mode": "auto", "assetIdsCsv": asset.ID}).AssertStatus(http.StatusCreated)
	var result struct {
		Jobs []models.MediaAIJob `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(response.Body), &result); err != nil || len(result.Jobs) != 1 {
		t.Fatalf("queue response: jobs=%d error=%v", len(result.Jobs), err)
	}
	job := result.Jobs[0]

	list := writerBrowser.Get("/dashboard/media/ai-metadata?assetId=" + asset.ID)
	if list.Status == http.StatusOK && strings.Contains(list.Body, job.ID) {
		t.Error("job list exposes another user's job")
	}
	list = writerBrowser.Get("/dashboard/media/ai-metadata")
	if list.Status != http.StatusOK || strings.Contains(list.Body, job.ID) {
		t.Errorf("unfiltered job list: status=%d body=%s", list.Status, list.Body)
	}
	backfill := writerBrowser.PostJSON("/dashboard/media/ai-metadata/backfill", map[string]string{"mode": "backfill"}).AssertStatus(http.StatusCreated)
	var backfillResult struct {
		Jobs []models.MediaAIJob `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(backfill.Body), &backfillResult); err != nil || len(backfillResult.Jobs) != 0 {
		t.Errorf("backfill includes another user's asset: jobs=%d error=%v", len(backfillResult.Jobs), err)
	}
	queued := writerBrowser.PostJSON("/dashboard/media/ai-metadata/backfill", map[string]string{"mode": "explicit", "assetIdsCsv": asset.ID})
	if queued.Status != http.StatusForbidden && queued.Status != http.StatusNotFound {
		t.Errorf("queue another user's asset: got %d, want 403 or 404", queued.Status)
	}
	interrupted := writerBrowser.PostJSON("/dashboard/media/ai-metadata/"+job.ID+"/interrupt", map[string]string{})
	if interrupted.Status != http.StatusForbidden && interrupted.Status != http.StatusNotFound {
		t.Errorf("interrupt another user's job: got %d, want 403 or 404", interrupted.Status)
	}
	current, err := mediaactions.GetAIMetadataJob(ctx, job.ID)
	if err != nil || current.Status != models.MediaAIQueued {
		t.Errorf("unauthorized request changed job: status=%s error=%v", current.Status, err)
	}

	writerBrowser.Upload("/dashboard/media/assets", url.Values{"name": {"Writer image"}}, webtest.File{
		Field: "file", Name: "writer.png", Content: tinyPNG(t, 4, 4, color.RGBA{G: 20, A: 255}),
	}).AssertRedirect("/dashboard/media")
	ownAssets, err := mediaactions.ListAssets(ctx, "", "Writer image", "")
	if err != nil || len(ownAssets) != 1 {
		t.Fatalf("writer asset: count=%d error=%v", len(ownAssets), err)
	}
	ownResponse := writerBrowser.PostJSON("/dashboard/media/ai-metadata/backfill", map[string]string{"mode": "auto", "assetIdsCsv": ownAssets[0].ID}).AssertStatus(http.StatusCreated)
	var ownResult struct {
		Jobs []models.MediaAIJob `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(ownResponse.Body), &ownResult); err != nil || len(ownResult.Jobs) != 1 {
		t.Fatalf("writer queue: jobs=%d error=%v", len(ownResult.Jobs), err)
	}
	writerBrowser.Get("/dashboard/media/ai-metadata").AssertStatus(http.StatusOK).AssertSee(ownResult.Jobs[0].ID)
	writerBrowser.PostJSON("/dashboard/media/ai-metadata/"+ownResult.Jobs[0].ID+"/interrupt", map[string]string{}).AssertStatus(http.StatusOK)

	editJobs, err := mediaactions.QueueAIMetadataJobs(ctx, "admin", "auto", []string{asset.ID})
	if err != nil || len(editJobs) != 1 {
		t.Fatalf("queue edit test: jobs=%d error=%v", len(editJobs), err)
	}
	_, err = mediaactions.ProcessAIMetadataJob(ctx, editJobs[0].ID, func(ctx context.Context, _ models.MediaAsset) (string, error) {
		_, err := mediaactions.UpdateMetadata(ctx, asset.ID, mediaactions.UpdateMetadataInput{Name: asset.Name, AltText: "Human edit", Caption: "Edited caption"})
		return "Generated alternative", err
	})
	if err != nil {
		t.Fatal(err)
	}
	after, err := mediaactions.GetAsset(ctx, asset.ID)
	if err != nil || after.AltText != "Human edit" || after.Caption != "Edited caption" {
		t.Errorf("worker overwrote human edits: alt=%q caption=%q error=%v", after.AltText, after.Caption, err)
	}
}
