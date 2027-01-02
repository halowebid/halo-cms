package aiassist

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type translationJobRow struct {
	ID                string    `db:"id"`
	TypeID            string    `db:"type_id"`
	DocumentID        string    `db:"document_id"`
	SourceLocale      string    `db:"source_locale"`
	TargetLocalesJSON string    `db:"target_locales_json"`
	Status            string    `db:"status"`
	ProgressJSON      string    `db:"progress_json"`
	Actor             string    `db:"actor"`
	CreatedAt         time.Time `db:"created_at"`
	UpdatedAt         time.Time `db:"updated_at"`
}

func decodeTranslationJob(r translationJobRow) models.TranslationJob {
	var targets []string
	var progress []models.TranslationLocaleProgress
	_ = json.Unmarshal([]byte(r.TargetLocalesJSON), &targets)
	_ = json.Unmarshal([]byte(r.ProgressJSON), &progress)
	if targets == nil {
		targets = []string{}
	}
	if progress == nil {
		progress = []models.TranslationLocaleProgress{}
	}
	return models.TranslationJob{
		ID:            r.ID,
		TypeID:        r.TypeID,
		DocumentID:    r.DocumentID,
		SourceLocale:  r.SourceLocale,
		TargetLocales: targets,
		Status:        r.Status,
		Progress:      progress,
		Actor:         r.Actor,
		CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:     r.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// ListTranslationJobs returns translation jobs for a document newest first.
func ListTranslationJobs(ctx context.Context, scope models.AccessScope, typeID, documentID string) ([]models.TranslationJob, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return nil, models.ErrForbidden
	}
	if _, err := entries.Get(ctx, scope, typeID, documentID, ""); err != nil {
		return nil, err
	}
	rows, err := db.Table("cms_translation_jobs").
		Select("id", "type_id", "document_id", "source_locale", "target_locales_json", "status", "progress_json", "actor", "created_at", "updated_at").
		WhereEq("type_id", typeID).
		WhereEq("document_id", documentID).
		OrderByDesc("created_at").OrderByDesc("id").
		Get[translationJobRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.TranslationJob, 0, len(rows))
	for _, r := range rows {
		out = append(out, decodeTranslationJob(r))
	}
	return out, nil
}

// GetTranslationJob loads a single translation job by ID.
func GetTranslationJob(ctx context.Context, jobID string) (models.TranslationJob, error) {
	row, err := db.Table("cms_translation_jobs").
		Select("id", "type_id", "document_id", "source_locale", "target_locales_json", "status", "progress_json", "actor", "created_at", "updated_at").
		WhereEq("id", jobID).
		First[translationJobRow](ctx)
	if db.IsNotFound(err) {
		return models.TranslationJob{}, models.ErrNotFound
	}
	if err != nil {
		return models.TranslationJob{}, err
	}
	return decodeTranslationJob(row), nil
}

// SubmitTranslationJob enqueues a tracked multi-locale translation job for a document
// and rejects duplicate active (queued/running) jobs for the same document (X07).
func SubmitTranslationJob(ctx context.Context, scope models.AccessScope, typeID, docID string, targetLocales []string) (models.TranslationJob, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.TranslationJob{}, models.ErrForbidden
	}
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return models.TranslationJob{}, err
	}
	if !scope.CanAccessType(pt.Key) {
		return models.TranslationJob{}, models.ErrForbidden
	}
	if len(pt.Locales) == 0 {
		return models.TranslationJob{}, &models.ValidationError{
			Message: "This post type does not support locales.",
			Fields:  map[string][]string{"targetLocales": {"Enable localization on this post type first."}},
		}
	}
	if _, err := entries.Get(ctx, scope, typeID, docID, pt.DefaultLocale); err != nil {
		return models.TranslationJob{}, err
	}

	cleanTargets := make([]string, 0, len(targetLocales))
	for _, raw := range targetLocales {
		loc := strings.TrimSpace(raw)
		if loc == "" || slices.Contains(cleanTargets, loc) {
			continue
		}
		if loc == pt.DefaultLocale || !slices.Contains(pt.Locales, loc) {
			return models.TranslationJob{}, &models.ValidationError{
				Message: "Invalid target locale: " + loc,
				Fields:  map[string][]string{"targetLocales": {"Choose valid non-default target locales."}},
			}
		}
		cleanTargets = append(cleanTargets, loc)
	}
	if len(cleanTargets) == 0 {
		return models.TranslationJob{}, &models.ValidationError{
			Message: "Select at least one target locale.",
			Fields:  map[string][]string{"targetLocales": {"Provide at least one target locale."}},
		}
	}

	progress := make([]models.TranslationLocaleProgress, 0, len(cleanTargets))
	for _, loc := range cleanTargets {
		target, err := entries.Get(ctx, scope, typeID, docID, loc)
		if err != nil {
			return models.TranslationJob{}, err
		}
		progress = append(progress, models.TranslationLocaleProgress{
			Locale:  loc,
			Status:  models.TranslationJobQueued,
			DraftID: target.DraftID,
		})
	}
	targetsJSON, _ := json.Marshal(cleanTargets)
	progressJSON, _ := json.Marshal(progress)

	id, err := nanoid.New()
	if err != nil {
		return models.TranslationJob{}, err
	}
	now := date.Now(ctx).UTC()

	err = db.Transaction(ctx, func(ctx context.Context) error {
		activeExists, err := db.Table("cms_translation_jobs").
			WhereEq("document_id", docID).
			WhereIn("status", []string{models.TranslationJobQueued, models.TranslationJobRunning}).
			Exists(ctx)
		if err != nil {
			return err
		}
		if activeExists {
			return models.ErrConflict
		}
		return db.Table("cms_translation_jobs").Insert(ctx, db.Values{
			"id":                  id,
			"type_id":             typeID,
			"document_id":         docID,
			"source_locale":       pt.DefaultLocale,
			"target_locales_json": string(targetsJSON),
			"status":              models.TranslationJobQueued,
			"progress_json":       string(progressJSON),
			"actor":               scope.Actor,
			"created_at":          now,
			"updated_at":          now,
		})
	})
	if err != nil {
		return models.TranslationJob{}, err
	}
	return GetTranslationJob(ctx, id)
}

// ExecuteTranslationJob processes each target locale of a queued job in draft-only mode,
// tracking per-locale progress and failures without ever publishing incomplete translations (X07).
func ExecuteTranslationJob(ctx context.Context, provider Provider, scope models.AccessScope, jobID string) (models.TranslationJob, error) {
	now := date.Now(ctx).UTC()
	claimed, err := db.Table("cms_translation_jobs").
		WhereEq("id", jobID).
		WhereEq("status", models.TranslationJobQueued).
		Update(ctx, db.Values{
			"status":     models.TranslationJobRunning,
			"updated_at": now,
		})
	if err != nil {
		return models.TranslationJob{}, err
	}
	if claimed == 0 {
		exists, existsErr := db.Table("cms_translation_jobs").WhereEq("id", jobID).Exists(ctx)
		if existsErr != nil {
			return models.TranslationJob{}, existsErr
		}
		if !exists {
			return models.TranslationJob{}, models.ErrNotFound
		}
		return models.TranslationJob{}, models.ErrConflict
	}

	job, err := GetTranslationJob(ctx, jobID)
	if err != nil {
		return models.TranslationJob{}, err
	}

	succeeded := 0
	failed := 0
	for i := range job.Progress {
		loc := job.Progress[i].Locale
		job.Progress[i].Status = models.TranslationJobRunning
		persistProgress(ctx, jobID, job.Progress)

		if _, trErr := TranslateDraft(ctx, provider, scope, job.TypeID, job.DocumentID, loc, job.Progress[i].DraftID); trErr != nil {
			job.Progress[i].Status = models.TranslationJobFailed
			job.Progress[i].Error = trErr.Error()
			failed++
			persistProgress(ctx, jobID, job.Progress)
			continue
		}

		updatedTarget, _ := entries.Get(ctx, scope, job.TypeID, job.DocumentID, loc)
		job.Progress[i].Status = models.TranslationJobCompleted
		job.Progress[i].DraftID = updatedTarget.DraftID
		job.Progress[i].Error = ""
		succeeded++
		persistProgress(ctx, jobID, job.Progress)
	}

	finalStatus := models.TranslationJobCompleted
	if failed > 0 && succeeded > 0 {
		finalStatus = models.TranslationJobPartialFailed
	} else if failed > 0 {
		finalStatus = models.TranslationJobFailed
	}
	progressJSON, _ := json.Marshal(job.Progress)
	if _, err := db.Table("cms_translation_jobs").WhereEq("id", jobID).Update(ctx, db.Values{
		"status":        finalStatus,
		"progress_json": string(progressJSON),
		"updated_at":    date.Now(ctx).UTC(),
	}); err != nil {
		return models.TranslationJob{}, err
	}

	if strings.TrimSpace(scope.Actor) != "" {
		_, _ = auditactions.Record(ctx, "ai.translation_job.finished", scope.Actor, "translation_job", jobID, map[string]any{
			"documentId": job.DocumentID,
			"status":     finalStatus,
			"succeeded":  succeeded,
			"failed":     failed,
		})
	}
	return GetTranslationJob(ctx, jobID)
}

func persistProgress(ctx context.Context, jobID string, progress []models.TranslationLocaleProgress) {
	raw, _ := json.Marshal(progress)
	_, _ = db.Table("cms_translation_jobs").WhereEq("id", jobID).Update(ctx, db.Values{
		"progress_json": string(raw),
		"updated_at":    date.Now(ctx).UTC(),
	})
}
