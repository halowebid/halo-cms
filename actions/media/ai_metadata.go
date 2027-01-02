package media

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

// AltTextGenerator produces descriptive alternative text for a supported image asset.
type AltTextGenerator func(ctx context.Context, asset models.MediaAsset) (string, error)

type aiJobRow struct {
	ID           string    `db:"id"`
	AssetID      string    `db:"asset_id"`
	Mode         string    `db:"mode"`
	Status       string    `db:"status"`
	GeneratedAlt string    `db:"generated_alt"`
	ErrorMessage string    `db:"error_message"`
	Actor        string    `db:"actor"`
	CreatedAt    time.Time `db:"created_at"`
	UpdatedAt    time.Time `db:"updated_at"`
}

func aiJobToModel(r aiJobRow) models.MediaAIJob {
	return models.MediaAIJob{
		ID:           r.ID,
		AssetID:      r.AssetID,
		Mode:         r.Mode,
		Status:       r.Status,
		GeneratedAlt: r.GeneratedAlt,
		ErrorMessage: r.ErrorMessage,
		Actor:        r.Actor,
		CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:    r.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// IsSupportedAIMetadataMime reports whether the MIME type is a supported raster image for AI alt text.
func IsSupportedAIMetadataMime(mimeType string) bool {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/png", "image/jpeg", "image/jpg", "image/webp", "image/gif", "image/avif":
		return true
	default:
		return false
	}
}

// DefaultAltTextGenerator requires an explicitly configured AI provider (P22).
func DefaultAltTextGenerator(_ context.Context, _ models.MediaAsset) (string, error) {
	if strings.TrimSpace(os.Getenv("HALO_AI_PROVIDER")) == "" {
		return "", errors.New("AI metadata provider is not configured (set HALO_AI_PROVIDER)")
	}
	return "", errors.New("AI metadata provider transport is unavailable")
}

// QueueAIMetadataJobs enqueues AI alt-text generation jobs in auto, backfill, or explicit mode (M08).
// Unsupported files (for example PDFs) are immediately recorded with terminal status "skipped".
func QueueAIMetadataJobs(ctx context.Context, actor, mode string, assetIDs []string) ([]models.MediaAIJob, error) {
	return queueAIMetadataJobs(ctx, actor, mode, assetIDs, nil)
}

func QueueVisibleAIMetadataJobs(ctx context.Context, scope models.AccessScope, mode string, assetIDs []string) ([]models.MediaAIJob, error) {
	return queueAIMetadataJobs(ctx, scope.Actor, mode, assetIDs, &scope)
}

func queueAIMetadataJobs(ctx context.Context, actor, mode string, assetIDs []string, scope *models.AccessScope) ([]models.MediaAIJob, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = models.MediaAIModeBackfill
	}
	switch mode {
	case models.MediaAIModeAuto, models.MediaAIModeBackfill, models.MediaAIModeExplicit:
	default:
		return nil, &models.ValidationError{
			Message: "Invalid AI metadata mode.",
			Fields:  map[string][]string{"mode": {"Choose auto, backfill, or explicit."}},
		}
	}

	var targets []models.MediaAsset
	if len(assetIDs) > 0 {
		seen := map[string]bool{}
		for _, rawID := range assetIDs {
			id := strings.TrimSpace(rawID)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			asset, err := GetAsset(ctx, id)
			if err != nil {
				return nil, err
			}
			if scope != nil && scope.OwnContentOnly && (scope.Actor == "" || asset.Creator != scope.Actor) {
				return nil, models.ErrForbidden
			}
			targets = append(targets, asset)
		}
	} else if mode == models.MediaAIModeBackfill {
		var allAssets []models.MediaAsset
		var err error
		if scope == nil {
			allAssets, err = ListAssets(ctx, "", "", "")
		} else {
			allAssets, err = ListVisibleAssets(ctx, *scope, "", "", "")
		}
		if err != nil {
			return nil, err
		}
		for _, a := range allAssets {
			if strings.TrimSpace(a.AltText) == "" {
				targets = append(targets, a)
			}
		}
	} else {
		return nil, &models.ValidationError{
			Message: "Select at least one media asset.",
			Fields:  map[string][]string{"assetIdsCsv": {"Provide one or more asset IDs for auto or explicit mode."}},
		}
	}

	now := date.Now(ctx).UTC()
	jobs := make([]models.MediaAIJob, 0, len(targets))
	err := db.Transaction(ctx, func(ctx context.Context) error {
		for _, asset := range targets {
			id, err := nanoid.New()
			if err != nil {
				return err
			}
			status := models.MediaAIQueued
			errMsg := ""
			if !IsSupportedAIMetadataMime(asset.MimeType) {
				status = models.MediaAISkipped
				errMsg = "Unsupported file type for AI alternative text."
			} else if mode == models.MediaAIModeBackfill && strings.TrimSpace(asset.AltText) != "" {
				status = models.MediaAISkipped
				errMsg = "Asset already has alternative text."
			}
			if err := db.Table("cms_media_ai_jobs").Insert(ctx, db.Values{
				"id":            id,
				"asset_id":      asset.ID,
				"mode":          mode,
				"status":        status,
				"generated_alt": "",
				"error_message": errMsg,
				"actor":         strings.TrimSpace(actor),
				"created_at":    now,
				"updated_at":    now,
			}); err != nil {
				return err
			}
			jobs = append(jobs, models.MediaAIJob{
				ID:           id,
				AssetID:      asset.ID,
				Mode:         mode,
				Status:       status,
				ErrorMessage: errMsg,
				Actor:        strings.TrimSpace(actor),
				CreatedAt:    now.Format(time.RFC3339Nano),
				UpdatedAt:    now.Format(time.RFC3339Nano),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return jobs, nil
}

// ListAIMetadataJobs lists AI metadata jobs, optionally filtered by asset ID.
func ListAIMetadataJobs(ctx context.Context, assetID string) ([]models.MediaAIJob, error) {
	q := db.Table("cms_media_ai_jobs").
		Select("id", "asset_id", "mode", "status", "generated_alt", "error_message", "actor", "created_at", "updated_at").
		OrderByDesc("created_at").OrderBy("id")
	if id := strings.TrimSpace(assetID); id != "" {
		q = q.WhereEq("asset_id", id)
	}
	rows, err := q.Get[aiJobRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.MediaAIJob, 0, len(rows))
	for _, r := range rows {
		out = append(out, aiJobToModel(r))
	}
	return out, nil
}

// GetAIMetadataJob retrieves a single AI metadata job by ID.
func GetAIMetadataJob(ctx context.Context, jobID string) (models.MediaAIJob, error) {
	row, err := db.Table("cms_media_ai_jobs").
		Select("id", "asset_id", "mode", "status", "generated_alt", "error_message", "actor", "created_at", "updated_at").
		WhereEq("id", jobID).
		First[aiJobRow](ctx)
	if db.IsNotFound(err) {
		return models.MediaAIJob{}, models.ErrNotFound
	}
	if err != nil {
		return models.MediaAIJob{}, err
	}
	return aiJobToModel(row), nil
}

// StartAIMetadataJob atomically transitions a queued job to running.
func StartAIMetadataJob(ctx context.Context, jobID string) (models.MediaAIJob, error) {
	now := date.Now(ctx).UTC()
	affected, err := db.Table("cms_media_ai_jobs").
		WhereEq("id", jobID).
		WhereEq("status", models.MediaAIQueued).
		Update(ctx, db.Values{
			"status":     models.MediaAIRunning,
			"updated_at": now,
		})
	if err != nil {
		return models.MediaAIJob{}, err
	}
	if affected == 0 {
		exists, existsErr := db.Table("cms_media_ai_jobs").WhereEq("id", jobID).Exists(ctx)
		if existsErr != nil {
			return models.MediaAIJob{}, existsErr
		}
		if !exists {
			return models.MediaAIJob{}, models.ErrNotFound
		}
		return models.MediaAIJob{}, models.ErrConflict
	}
	return GetAIMetadataJob(ctx, jobID)
}

// InterruptAIMetadataJob atomically transitions a queued or running job into the terminal "interrupted" state (M08).
func InterruptAIMetadataJob(ctx context.Context, actor, jobID string) (models.MediaAIJob, error) {
	now := date.Now(ctx).UTC()
	affected, err := db.Table("cms_media_ai_jobs").
		WhereEq("id", jobID).
		WhereIn("status", []string{models.MediaAIQueued, models.MediaAIRunning}).
		Update(ctx, db.Values{
			"status":        models.MediaAIInterrupted,
			"error_message": "Interrupted by operator.",
			"updated_at":    now,
		})
	if err != nil {
		return models.MediaAIJob{}, err
	}
	if affected == 0 {
		exists, existsErr := db.Table("cms_media_ai_jobs").WhereEq("id", jobID).Exists(ctx)
		if existsErr != nil {
			return models.MediaAIJob{}, existsErr
		}
		if !exists {
			return models.MediaAIJob{}, models.ErrNotFound
		}
		return models.MediaAIJob{}, models.ErrConflict
	}
	job, err := GetAIMetadataJob(ctx, jobID)
	if err != nil {
		return models.MediaAIJob{}, err
	}
	if strings.TrimSpace(actor) != "" {
		_, _ = auditactions.Record(ctx, "media.ai_metadata.interrupted", actor, "media_ai_job", jobID, map[string]any{
			"assetId": job.AssetID,
		})
	}
	return job, nil
}

// CompleteAIMetadataJob uses a terminal-state compare-and-swap guard so a late worker after
// interruption cannot overwrite job status or asset metadata, and strictly preserves existing captions (M08).
func CompleteAIMetadataJob(ctx context.Context, jobID, generatedAlt string) (models.MediaAIJob, error) {
	cleanAlt := strings.TrimSpace(generatedAlt)
	if len(cleanAlt) > 500 {
		cleanAlt = cleanAlt[:500]
	}
	if cleanAlt == "" {
		return models.MediaAIJob{}, &models.ValidationError{
			Message: "Generated alternative text must not be empty.",
			Fields:  map[string][]string{"generatedAlt": {"Generated alternative text is required."}},
		}
	}

	now := date.Now(ctx).UTC()
	err := db.Transaction(ctx, func(ctx context.Context) error {
		// Compare-and-swap: only non-terminal jobs (queued or running) may complete.
		affected, err := db.Table("cms_media_ai_jobs").
			WhereEq("id", jobID).
			WhereIn("status", []string{models.MediaAIQueued, models.MediaAIRunning}).
			Update(ctx, db.Values{
				"status":        models.MediaAICompleted,
				"generated_alt": cleanAlt,
				"error_message": "",
				"updated_at":    now,
			})
		if err != nil {
			return err
		}
		if affected == 0 {
			exists, existsErr := db.Table("cms_media_ai_jobs").WhereEq("id", jobID).Exists(ctx)
			if existsErr != nil {
				return existsErr
			}
			if !exists {
				return models.ErrNotFound
			}
			return models.ErrConflict
		}

		jobRow, err := db.Table("cms_media_ai_jobs").
			Select("asset_id", "mode").
			WhereEq("id", jobID).
			First[struct {
			AssetID string `db:"asset_id"`
			Mode    string `db:"mode"`
		}](ctx)
		if err != nil {
			return err
		}

		assetRow, err := db.Table("media_assets").
			Select("id", "alt_text").
			WhereEq("id", jobRow.AssetID).
			First[struct {
			ID      string `db:"id"`
			AltText string `db:"alt_text"`
		}](ctx)
		if err != nil {
			return err
		}

		// Fill missing alt_text (or update on explicit request); NEVER overwrite caption!
		if strings.TrimSpace(assetRow.AltText) == "" || jobRow.Mode == models.MediaAIModeExplicit {
			if _, err := db.Table("media_assets").WhereEq("id", assetRow.ID).Update(ctx, db.Values{
				"alt_text":   cleanAlt,
				"updated_at": now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return models.MediaAIJob{}, err
	}
	return GetAIMetadataJob(ctx, jobID)
}

// FailAIMetadataJob atomically marks a non-terminal job as failed without overwriting an interrupted job.
func FailAIMetadataJob(ctx context.Context, jobID, reason string) (models.MediaAIJob, error) {
	now := date.Now(ctx).UTC()
	affected, err := db.Table("cms_media_ai_jobs").
		WhereEq("id", jobID).
		WhereIn("status", []string{models.MediaAIQueued, models.MediaAIRunning}).
		Update(ctx, db.Values{
			"status":        models.MediaAIFailed,
			"error_message": strings.TrimSpace(reason),
			"updated_at":    now,
		})
	if err != nil {
		return models.MediaAIJob{}, err
	}
	if affected == 0 {
		exists, existsErr := db.Table("cms_media_ai_jobs").WhereEq("id", jobID).Exists(ctx)
		if existsErr != nil {
			return models.MediaAIJob{}, existsErr
		}
		if !exists {
			return models.MediaAIJob{}, models.ErrNotFound
		}
		return models.MediaAIJob{}, models.ErrConflict
	}
	return GetAIMetadataJob(ctx, jobID)
}

// ProcessAIMetadataJob executes a single queued AI metadata job using the provided generator
// (or DefaultAltTextGenerator when nil), enforcing terminal-state CAS protection.
func ProcessAIMetadataJob(ctx context.Context, jobID string, gen AltTextGenerator) (models.MediaAIJob, error) {
	if gen == nil {
		gen = DefaultAltTextGenerator
	}
	job, err := StartAIMetadataJob(ctx, jobID)
	if err != nil {
		return models.MediaAIJob{}, err
	}
	asset, err := GetAsset(ctx, job.AssetID)
	if err != nil {
		_, _ = FailAIMetadataJob(ctx, jobID, "Media asset no longer exists.")
		return models.MediaAIJob{}, err
	}
	altText, genErr := gen(ctx, asset)
	if genErr != nil {
		failed, failErr := FailAIMetadataJob(ctx, jobID, genErr.Error())
		if errors.Is(failErr, models.ErrConflict) {
			return models.MediaAIJob{}, models.ErrConflict
		}
		return failed, genErr
	}
	return CompleteAIMetadataJob(ctx, jobID, altText)
}
