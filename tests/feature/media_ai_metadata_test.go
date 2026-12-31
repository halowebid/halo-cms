package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"net/http"
	"net/url"
	"testing"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestMediaAIMetadataBackfillCaptionPreservationAndTerminalGuard(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"AI Media Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Seed 3 assets:
	// 1. Portrait PNG with an existing caption and empty alt text.
	// 2. Banner PNG with empty alt text and empty caption.
	// 3. Unsupported PDF file.
	auth.Upload("/dashboard/media/assets", url.Values{
		"name":    {"Founder Portrait"},
		"caption": {"Founder portrait shot in Jakarta studio"},
	}, webtest.File{
		Field: "file", Name: "portrait.png", Content: tinyPNG(t, 8, 8, color.RGBA{R: 40, G: 90, B: 180, A: 255}),
	}).AssertRedirect("/dashboard/media")

	auth.Upload("/dashboard/media/assets", url.Values{
		"name": {"Homepage Banner"},
	}, webtest.File{
		Field: "file", Name: "banner.png", Content: tinyPNG(t, 12, 6, color.RGBA{R: 20, G: 140, B: 90, A: 255}),
	}).AssertRedirect("/dashboard/media")

	auth.Upload("/dashboard/media/assets", url.Values{
		"name": {"Annual Report PDF"},
	}, webtest.File{
		Field: "file", Name: "report.pdf", Content: []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"),
	}).AssertRedirect("/dashboard/media")

	assets, err := mediaactions.ListAssets(client.Context(), "", "", "")
	if err != nil || len(assets) != 3 {
		t.Fatalf("expected 3 media assets, got %d (err=%v)", len(assets), err)
	}
	byName := map[string]models.MediaAsset{}
	for _, a := range assets {
		byName[a.Name] = a
	}
	portrait := byName["Founder Portrait"]
	banner := byName["Homepage Banner"]
	pdfAsset := byName["Annual Report PDF"]

	// 1. Background backfill queues supported images and immediately skips the unsupported PDF!
	backfillResp := auth.PostJSON("/dashboard/media/ai-metadata/backfill", map[string]any{
		"mode": "backfill",
	}).AssertStatus(http.StatusCreated)
	var backfillOut struct {
		Jobs []models.MediaAIJob `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(backfillResp.Body), &backfillOut); err != nil {
		t.Fatalf("decode backfill response: %v", err)
	}
	if len(backfillOut.Jobs) != 3 {
		t.Fatalf("expected 3 backfill jobs, got %d", len(backfillOut.Jobs))
	}
	jobsByAsset := map[string]models.MediaAIJob{}
	for _, j := range backfillOut.Jobs {
		jobsByAsset[j.AssetID] = j
	}
	if jobsByAsset[pdfAsset.ID].Status != models.MediaAISkipped {
		t.Fatalf("expected unsupported PDF job to be skipped, got %+v", jobsByAsset[pdfAsset.ID])
	}
	if jobsByAsset[portrait.ID].Status != models.MediaAIQueued || jobsByAsset[banner.ID].Status != models.MediaAIQueued {
		t.Fatalf("expected image backfill jobs to be queued, got portrait=%+v banner=%+v", jobsByAsset[portrait.ID], jobsByAsset[banner.ID])
	}

	// Process portrait job -> fills missing alt text while preserving existing caption untouched!
	completedPortrait, err := mediaactions.ProcessAIMetadataJob(client.Context(), jobsByAsset[portrait.ID].ID, func(_ context.Context, asset models.MediaAsset) (string, error) {
		return "Close-up studio portrait of the founder", nil
	})
	if err != nil {
		t.Fatalf("process portrait job: %v", err)
	}
	if completedPortrait.Status != models.MediaAICompleted {
		t.Fatalf("expected completed status, got %+v", completedPortrait)
	}
	portraitAfter, err := mediaactions.GetAsset(client.Context(), portrait.ID)
	if err != nil {
		t.Fatal(err)
	}
	if portraitAfter.AltText != "Close-up studio portrait of the founder" {
		t.Fatalf("expected generated alt text, got %q", portraitAfter.AltText)
	}
	if portraitAfter.Caption != "Founder portrait shot in Jakarta studio" {
		t.Fatalf("existing caption MUST be preserved untouched, got %q", portraitAfter.Caption)
	}

	// 2. Interrupt a running job and ensure a late worker cannot overwrite the terminal result (M08)!
	bannerJob := jobsByAsset[banner.ID]
	_, err = mediaactions.ProcessAIMetadataJob(client.Context(), bannerJob.ID, func(_ context.Context, _ models.MediaAsset) (string, error) {
		// Operator interrupts the job while the worker is mid-flight!
		auth.PostJSON("/dashboard/media/ai-metadata/"+bannerJob.ID+"/interrupt", map[string]any{}).AssertOK()
		// Second interrupt on already-terminal job returns 409 Conflict.
		auth.PostJSON("/dashboard/media/ai-metadata/"+bannerJob.ID+"/interrupt", map[string]any{}).AssertStatus(http.StatusConflict)
		// Late worker finishes and tries to write its generated alt text.
		return "Late worker alt text that must not overwrite", nil
	})
	if !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected late worker completion after interrupt to fail with ErrConflict, got %v", err)
	}

	// Verify job stayed terminal "interrupted" and asset alt_text was NOT overwritten!
	bannerJobAfter, err := mediaactions.GetAIMetadataJob(client.Context(), bannerJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bannerJobAfter.Status != models.MediaAIInterrupted || bannerJobAfter.GeneratedAlt != "" {
		t.Fatalf("late worker mutated interrupted job: %+v", bannerJobAfter)
	}
	bannerAfter, err := mediaactions.GetAsset(client.Context(), banner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bannerAfter.AltText != "" {
		t.Fatalf("late worker overwrote banner alt_text after interrupt: %q", bannerAfter.AltText)
	}

	// 3. Compare automatic processing & explicit selection modes + unconfigured provider failure.
	autoResp := auth.PostJSON("/dashboard/media/ai-metadata/backfill", map[string]any{
		"mode":        "auto",
		"assetIdsCsv": banner.ID,
	}).AssertStatus(http.StatusCreated)
	var autoOut struct {
		Jobs []models.MediaAIJob `json:"jobs"`
	}
	_ = json.Unmarshal([]byte(autoResp.Body), &autoOut)
	if len(autoOut.Jobs) != 1 || autoOut.Jobs[0].Mode != models.MediaAIModeAuto {
		t.Fatalf("expected 1 auto job, got %+v", autoOut.Jobs)
	}
	// Default provider when HALO_AI_PROVIDER is unset records explicit failed job without mutating asset.
	failedJob, genErr := mediaactions.ProcessAIMetadataJob(client.Context(), autoOut.Jobs[0].ID, nil)
	if genErr == nil || failedJob.Status != models.MediaAIFailed {
		t.Fatalf("expected unconfigured provider failure, got job=%+v err=%v", failedJob, genErr)
	}

	// Explicit selection can refresh an asset that already has alt_text while still preserving caption!
	explicitResp := auth.PostJSON("/dashboard/media/ai-metadata/backfill", map[string]any{
		"mode":        "explicit",
		"assetIdsCsv": portrait.ID,
	}).AssertStatus(http.StatusCreated)
	var explicitOut struct {
		Jobs []models.MediaAIJob `json:"jobs"`
	}
	_ = json.Unmarshal([]byte(explicitResp.Body), &explicitOut)
	if len(explicitOut.Jobs) != 1 || explicitOut.Jobs[0].Status != models.MediaAIQueued {
		t.Fatalf("expected queued explicit job, got %+v", explicitOut.Jobs)
	}
	if _, err := mediaactions.ProcessAIMetadataJob(client.Context(), explicitOut.Jobs[0].ID, func(_ context.Context, _ models.MediaAsset) (string, error) {
		return "Refined explicit founder portrait alt text", nil
	}); err != nil {
		t.Fatalf("process explicit job: %v", err)
	}
	portraitExplicit, err := mediaactions.GetAsset(client.Context(), portrait.ID)
	if err != nil {
		t.Fatal(err)
	}
	if portraitExplicit.AltText != "Refined explicit founder portrait alt text" || portraitExplicit.Caption != "Founder portrait shot in Jakarta studio" {
		t.Fatalf("explicit update should refine alt text and preserve caption, got alt=%q caption=%q", portraitExplicit.AltText, portraitExplicit.Caption)
	}

	// Listing endpoint returns job history for the portrait asset.
	listResp := auth.Get("/dashboard/media/ai-metadata?assetId=" + portrait.ID).AssertOK()
	var listOut struct {
		Jobs []models.MediaAIJob `json:"jobs"`
	}
	_ = json.Unmarshal([]byte(listResp.Body), &listOut)
	if len(listOut.Jobs) != 2 {
		t.Fatalf("expected 2 AI jobs for portrait asset, got %d", len(listOut.Jobs))
	}
}
