package releases

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

const MissedScheduleWindow = 5 * time.Minute

type ReleaseInput struct {
	Name               string `json:"name"`
	Mode               string `json:"mode"`
	ScheduledAt        string `json:"scheduledAt"`
	Timezone           string `json:"timezone"`
	GroupNotifications bool   `json:"groupNotifications"`
}

type ItemInput struct {
	TypeID            string `json:"typeId"`
	DocumentID        string `json:"documentId"`
	Locale            string `json:"locale"`
	Action            string `json:"action"`
	UnpublishMode     string `json:"unpublishMode"`
	SchemaRevision    string `json:"schemaRevision"`
	ExpectedDraft     string `json:"expectedDraft"`
	ExpectedPublished string `json:"expectedPublished"`
}

type releaseRow struct {
	ID                 string     `db:"id"`
	Name               string     `db:"name"`
	Mode               string     `db:"mode"`
	Status             string     `db:"status"`
	ScheduledAt        *time.Time `db:"scheduled_at"`
	Timezone           string     `db:"timezone"`
	GroupNotifications bool       `db:"group_notifications"`
	FailureReason      string     `db:"failure_reason"`
	PublishedCount     int        `db:"published_count"`
	UnpublishedCount   int        `db:"unpublished_count"`
	SkippedCount       int        `db:"skipped_count"`
	Creator            string     `db:"creator"`
	ExecutedBy         string     `db:"executed_by"`
	ExecutedAt         *time.Time `db:"executed_at"`
	UpdatedAt          time.Time  `db:"updated_at"`
}

type itemRow struct {
	ID                string `db:"id"`
	ReleaseID         string `db:"release_id"`
	TypeID            string `db:"type_id"`
	DocumentID        string `db:"document_id"`
	Locale            string `db:"locale"`
	Action            string `db:"action"`
	UnpublishMode     string `db:"unpublish_mode"`
	SchemaRevision    string `db:"schema_revision"`
	ExpectedDraft     string `db:"expected_draft"`
	ExpectedPublished string `db:"expected_published"`
	Outcome           string `db:"outcome"`
	OutcomeDetail     string `db:"outcome_detail"`
}

type docLookupRow struct {
	ID      string `db:"id"`
	TypeID  string `db:"type_id"`
	Title   string `db:"title"`
	Status  string `db:"status"`
	Creator string `db:"creator"`
}

type variantLookupRow struct {
	ID          string `db:"id"`
	DocumentID  string `db:"document_id"`
	Locale      string `db:"locale"`
	DraftID     string `db:"draft_id"`
	PublishedID string `db:"published_id"`
}

func parseSchedule(rawTime, rawTZ string) (*time.Time, string, error) {
	tzName := strings.TrimSpace(rawTZ)
	if tzName == "" {
		tzName = "UTC"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return nil, "", &models.ValidationError{
			Message: "Choose a valid IANA timezone.",
			Fields:  map[string][]string{"timezone": {"Enter a valid timezone such as UTC, Asia/Jakarta, or America/New_York."}},
		}
	}
	trimmed := strings.TrimSpace(rawTime)
	if trimmed == "" {
		return nil, tzName, nil
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		utc := t.UTC()
		return &utc, tzName, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, trimmed, loc); err == nil {
			utc := t.UTC()
			return &utc, tzName, nil
		}
	}
	return nil, "", &models.ValidationError{
		Message: "Enter a valid scheduled date and time.",
		Fields:  map[string][]string{"scheduledAt": {"Use RFC3339 or YYYY-MM-DDTHH:MM format."}},
	}
}

func validateReleaseInput(input ReleaseInput) (string, string, *time.Time, string, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 120 {
		return "", "", nil, "", &models.ValidationError{
			Message: "Release name is required.",
			Fields:  map[string][]string{"name": {"Enter a release name up to 120 characters."}},
		}
	}
	mode := strings.TrimSpace(input.Mode)
	if mode == "" {
		mode = models.ReleaseModeAllRequired
	}
	if mode != models.ReleaseModeAllRequired && mode != models.ReleaseModeAllowPartial {
		return "", "", nil, "", &models.ValidationError{
			Message: "Invalid release mode.",
			Fields:  map[string][]string{"mode": {"Choose all_required or allow_partial."}},
		}
	}
	scheduledAt, tz, err := parseSchedule(input.ScheduledAt, input.Timezone)
	if err != nil {
		return "", "", nil, "", err
	}
	return name, mode, scheduledAt, tz, nil
}

func Create(ctx context.Context, scope models.AccessScope, input ReleaseInput) (models.Release, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.Release{}, models.ErrForbidden
	}
	name, mode, scheduledAt, tz, err := validateReleaseInput(input)
	if err != nil {
		return models.Release{}, err
	}
	id, err := nanoid.New()
	if err != nil {
		return models.Release{}, err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("editorial_releases").Insert(ctx, db.Values{
		"id":                  id,
		"name":                name,
		"mode":                mode,
		"status":              models.ReleaseStatusPending,
		"scheduled_at":        scheduledAt,
		"timezone":            tz,
		"group_notifications": input.GroupNotifications,
		"failure_reason":      "",
		"published_count":     0,
		"unpublished_count":   0,
		"skipped_count":       0,
		"creator":             scope.Actor,
		"executed_by":         "",
		"executed_at":         nil,
		"created_at":          now,
		"updated_at":          now,
	}); err != nil {
		return models.Release{}, err
	}
	return Get(ctx, scope, id)
}

func Update(ctx context.Context, scope models.AccessScope, releaseID string, input ReleaseInput) (models.Release, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.Release{}, models.ErrForbidden
	}
	row, err := findReleaseRow(ctx, releaseID)
	if err != nil {
		return models.Release{}, err
	}
	if row.Status != models.ReleaseStatusPending {
		return models.Release{}, fmt.Errorf("%w: only pending releases can be modified", models.ErrConflict)
	}
	name, mode, scheduledAt, tz, err := validateReleaseInput(input)
	if err != nil {
		return models.Release{}, err
	}
	if scope.HasContentMatrix() && scheduledAt != nil {
		items, err := db.Table("editorial_release_items").Select("type_id", "document_id", "locale").WhereEq("release_id", releaseID).Get[itemRow](ctx)
		if err != nil {
			return models.Release{}, err
		}
		for _, item := range items {
			if err := authorizeItemPublish(ctx, scope, item); err != nil {
				return models.Release{}, err
			}
		}
	}
	if _, err := db.Table("editorial_releases").WhereEq("id", releaseID).Update(ctx, db.Values{
		"name":                name,
		"mode":                mode,
		"scheduled_at":        scheduledAt,
		"timezone":            tz,
		"group_notifications": input.GroupNotifications,
		"updated_at":          date.Now(ctx).UTC(),
	}); err != nil {
		return models.Release{}, err
	}
	return Get(ctx, scope, releaseID)
}

func Delete(ctx context.Context, scope models.AccessScope, releaseID string) error {
	if !scope.CanPublishContent && !scope.FullAdmin {
		return models.ErrForbidden
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := findReleaseRow(ctx, releaseID)
		if err != nil {
			return err
		}
		if row.Status != models.ReleaseStatusPending && row.Status != models.ReleaseStatusFailed {
			return fmt.Errorf("%w: completed or partial releases cannot be deleted", models.ErrConflict)
		}
		if _, err := db.Table("editorial_release_items").WhereEq("release_id", releaseID).Delete(ctx); err != nil {
			return err
		}
		_, err = db.Table("editorial_releases").WhereEq("id", releaseID).Delete(ctx)
		return err
	})
}

func List(ctx context.Context, scope models.AccessScope) ([]models.Release, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return nil, models.ErrForbidden
	}
	rows, err := db.Table("editorial_releases").
		Select(
			"id", "name", "mode", "status", "scheduled_at", "timezone",
			"group_notifications", "failure_reason", "published_count",
			"unpublished_count", "skipped_count", "creator", "executed_by",
			"executed_at", "updated_at",
		).
		OrderByDesc("created_at").OrderByDesc("id").
		Get[releaseRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.Release, 0, len(rows))
	for _, r := range rows {
		rel, err := hydrateRelease(ctx, scope, r)
		if err != nil {
			return nil, err
		}
		out = append(out, rel)
	}
	return out, nil
}

func Get(ctx context.Context, scope models.AccessScope, releaseID string) (models.Release, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.Release{}, models.ErrForbidden
	}
	row, err := findReleaseRow(ctx, releaseID)
	if err != nil {
		return models.Release{}, err
	}
	return hydrateRelease(ctx, scope, row)
}

func findReleaseRow(ctx context.Context, releaseID string) (releaseRow, error) {
	row, err := db.Table("editorial_releases").
		Select(
			"id", "name", "mode", "status", "scheduled_at", "timezone",
			"group_notifications", "failure_reason", "published_count",
			"unpublished_count", "skipped_count", "creator", "executed_by",
			"executed_at", "updated_at",
		).
		WhereEq("id", releaseID).
		First[releaseRow](ctx)
	if db.IsNotFound(err) {
		return releaseRow{}, models.ErrNotFound
	}
	return row, err
}

func AddItems(ctx context.Context, scope models.AccessScope, releaseID string, inputs []ItemInput) (models.ReleaseAddResult, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.ReleaseAddResult{}, models.ErrForbidden
	}
	if len(inputs) == 0 {
		return models.ReleaseAddResult{}, &models.ValidationError{
			Message: "Select at least one entry to add to this release.",
			Fields:  map[string][]string{"items": {"Provide at least one release item."}},
		}
	}
	var added, duplicates int
	err := db.Transaction(ctx, func(ctx context.Context) error {
		row, err := findReleaseRow(ctx, releaseID)
		if err != nil {
			return err
		}
		if row.Status != models.ReleaseStatusPending {
			return fmt.Errorf("%w: items can only be added to pending releases", models.ErrConflict)
		}
		existingRows, err := db.Table("editorial_release_items").
			Select("type_id", "document_id", "locale").
			WhereEq("release_id", releaseID).
			Get[struct {
			TypeID     string `db:"type_id"`
			DocumentID string `db:"document_id"`
			Locale     string `db:"locale"`
		}](ctx)
		if err != nil {
			return err
		}
		type memberKey struct {
			typeID     string
			documentID string
			locale     string
		}
		seen := make(map[memberKey]bool, len(existingRows))
		for _, er := range existingRows {
			seen[memberKey{er.TypeID, er.DocumentID, er.Locale}] = true
		}

		now := date.Now(ctx).UTC()
		for _, item := range inputs {
			action := strings.TrimSpace(item.Action)
			if action == "" {
				action = models.ReleaseActionPublish
			}
			if action != models.ReleaseActionPublish && action != models.ReleaseActionUnpublish {
				return &models.ValidationError{
					Message: "Invalid release action.",
					Fields:  map[string][]string{"action": {"Action must be publish or unpublish."}},
				}
			}
			unpublishMode := strings.TrimSpace(item.UnpublishMode)
			if unpublishMode == "" {
				unpublishMode = "keep_draft"
			}
			if unpublishMode != "keep_draft" && unpublishMode != "replace_with_published" {
				return &models.ValidationError{
					Message: "Invalid unpublish mode.",
					Fields:  map[string][]string{"unpublishMode": {"Mode must be keep_draft or replace_with_published."}},
				}
			}
			pt, err := posttypes.Get(ctx, item.TypeID, true)
			if err != nil {
				return err
			}
			if !scope.CanAccessType(pt.Key) {
				return models.ErrForbidden
			}
			entry, err := entries.Get(ctx, scope, item.TypeID, item.DocumentID, item.Locale)
			if err != nil {
				return err
			}
			if scope.HasContentMatrix() {
				if err := authorizeItemPublish(ctx, scope, itemRow{TypeID: pt.ID, DocumentID: entry.ID, Locale: entry.Locale}); err != nil {
					return err
				}
			}
			key := memberKey{pt.ID, entry.ID, entry.Locale}
			if seen[key] {
				duplicates++
				continue
			}
			seen[key] = true

			schemaRev := strings.TrimSpace(item.SchemaRevision)
			if schemaRev == "" {
				schemaRev = pt.ActiveID
			}
			expectedDraft := strings.TrimSpace(item.ExpectedDraft)
			if expectedDraft == "" {
				expectedDraft = entry.DraftID
			}
			expectedPublished := strings.TrimSpace(item.ExpectedPublished)
			if expectedPublished == "" && item.ExpectedDraft == "" {
				expectedPublished = entry.PublishedID
			}
			itemID, err := nanoid.New()
			if err != nil {
				return err
			}
			if err := db.Table("editorial_release_items").Insert(ctx, db.Values{
				"id":                 itemID,
				"release_id":         releaseID,
				"type_id":            pt.ID,
				"document_id":        entry.ID,
				"locale":             entry.Locale,
				"action":             action,
				"unpublish_mode":     unpublishMode,
				"schema_revision":    schemaRev,
				"expected_draft":     expectedDraft,
				"expected_published": expectedPublished,
				"outcome":            models.ReleaseOutcomePending,
				"outcome_detail":     "",
				"created_at":         now,
				"updated_at":         now,
			}); err != nil {
				if db.IsUniqueViolation(err) {
					duplicates++
					continue
				}
				return err
			}
			added++
		}
		if added > 0 {
			_, err = db.Table("editorial_releases").WhereEq("id", releaseID).Update(ctx, db.Values{"updated_at": now})
			return err
		}
		return nil
	})
	if err != nil {
		return models.ReleaseAddResult{}, err
	}
	rel, err := Get(ctx, scope, releaseID)
	if err != nil {
		return models.ReleaseAddResult{}, err
	}
	return models.ReleaseAddResult{
		AddedCount:     added,
		DuplicateCount: duplicates,
		Items:          rel.Items,
	}, nil
}

func UpdateItem(ctx context.Context, scope models.AccessScope, releaseID, itemID, action, unpublishMode string) error {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.ErrForbidden
	}
	action = strings.TrimSpace(action)
	if action != models.ReleaseActionPublish && action != models.ReleaseActionUnpublish {
		return &models.ValidationError{
			Message: "Invalid release action.",
			Fields:  map[string][]string{"action": {"Action must be publish or unpublish."}},
		}
	}
	unpublishMode = strings.TrimSpace(unpublishMode)
	if unpublishMode == "" {
		unpublishMode = "keep_draft"
	}
	if unpublishMode != "keep_draft" && unpublishMode != "replace_with_published" {
		return &models.ValidationError{
			Message: "Invalid unpublish mode.",
			Fields:  map[string][]string{"unpublishMode": {"Mode must be keep_draft or replace_with_published."}},
		}
	}
	row, err := findReleaseRow(ctx, releaseID)
	if err != nil {
		return err
	}
	if row.Status != models.ReleaseStatusPending {
		return fmt.Errorf("%w: items can only be edited on pending releases", models.ErrConflict)
	}
	if scope.HasContentMatrix() {
		item, err := db.Table("editorial_release_items").Select("type_id", "document_id", "locale").WhereEq("id", itemID).WhereEq("release_id", releaseID).First[itemRow](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := authorizeItemPublish(ctx, scope, item); err != nil {
			return err
		}
	}
	count, err := db.Table("editorial_release_items").
		WhereEq("id", itemID).
		WhereEq("release_id", releaseID).
		Update(ctx, db.Values{
			"action":         action,
			"unpublish_mode": unpublishMode,
			"updated_at":     date.Now(ctx).UTC(),
		})
	if err != nil {
		return err
	}
	if count == 0 {
		return models.ErrNotFound
	}
	return nil
}

func RemoveItem(ctx context.Context, scope models.AccessScope, releaseID, itemID string) error {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.ErrForbidden
	}
	row, err := findReleaseRow(ctx, releaseID)
	if err != nil {
		return err
	}
	if row.Status != models.ReleaseStatusPending {
		return fmt.Errorf("%w: items can only be removed from pending releases", models.ErrConflict)
	}
	count, err := db.Table("editorial_release_items").
		WhereEq("id", itemID).
		WhereEq("release_id", releaseID).
		Delete(ctx)
	if err != nil {
		return err
	}
	if count == 0 {
		return models.ErrNotFound
	}
	return nil
}

func authorizeItemPublish(ctx context.Context, scope models.AccessScope, item itemRow) error {
	if scope.FullAdmin {
		return nil
	}
	pt, err := posttypes.Get(ctx, item.TypeID, true)
	if err != nil {
		return err
	}
	doc, err := db.Table("documents").Select("creator").WhereEq("id", item.DocumentID).WhereEq("type_id", item.TypeID).First[docLookupRow](ctx)
	if db.IsNotFound(err) {
		return models.ErrNotFound
	}
	if err != nil {
		return err
	}
	for _, role := range scope.ContentRoles {
		roleScope := scope
		roleScope.ContentRoles = []models.Role{role}
		publishScope, allowed := roleScope.ForContentAction(pt.Key, "publish")
		if allowed && publishScope.CanAccessLocale(pt.Key, item.Locale) && (!publishScope.OwnContentOnly || doc.Creator == scope.Actor) {
			return nil
		}
	}
	return models.ErrForbidden
}

func evaluateItem(ctx context.Context, scope models.AccessScope, item itemRow) (models.ReleaseItem, bool) {
	out := models.ReleaseItem{
		ID:                item.ID,
		ReleaseID:         item.ReleaseID,
		TypeID:            item.TypeID,
		DocumentID:        item.DocumentID,
		Locale:            item.Locale,
		Action:            item.Action,
		UnpublishMode:     item.UnpublishMode,
		SchemaRevision:    item.SchemaRevision,
		ExpectedDraft:     item.ExpectedDraft,
		ExpectedPublished: item.ExpectedPublished,
		Outcome:           item.Outcome,
		OutcomeDetail:     item.OutcomeDetail,
	}
	pt, err := posttypes.Get(ctx, item.TypeID, true)
	if err != nil {
		out.ReadinessReason = "type_unavailable"
		return out, false
	}
	out.TypeKey = pt.Key
	out.TypeLabel = pt.Label
	if !scope.CanAccessType(pt.Key) {
		out.ReadinessReason = "forbidden"
		return out, false
	}
	doc, err := db.Table("documents").
		Select("id", "type_id", "title", "status", "creator").
		WhereEq("id", item.DocumentID).
		WhereEq("type_id", item.TypeID).
		First[docLookupRow](ctx)
	if db.IsNotFound(err) {
		out.ReadinessReason = "entry_missing"
		return out, false
	}
	if err != nil {
		out.ReadinessReason = "lookup_failed"
		return out, false
	}
	out.DocumentTitle = doc.Title
	if scope.OwnContentOnly && doc.Creator != scope.Actor {
		out.ReadinessReason = "forbidden"
		return out, false
	}
	if doc.Status != "draft" {
		out.ReadinessReason = "entry_in_trash"
		return out, false
	}
	v, err := db.Table("document_variants").
		Select("id", "document_id", "locale", "draft_id", "published_id").
		WhereEq("document_id", item.DocumentID).
		WhereEq("locale", item.Locale).
		First[variantLookupRow](ctx)
	if db.IsNotFound(err) {
		out.ReadinessReason = "variant_missing"
		return out, false
	}
	if err != nil {
		out.ReadinessReason = "lookup_failed"
		return out, false
	}
	if item.SchemaRevision == "" || item.SchemaRevision != pt.ActiveID {
		out.ReadinessReason = "schema_changed"
		return out, false
	}

	if item.Action == models.ReleaseActionUnpublish {
		if v.PublishedID == "" {
			// An existing, already unpublished entry satisfies an unpublish action.
			out.Ready = true
			out.ReadinessReason = "already_unpublished"
			return out, true
		}
		if item.ExpectedDraft != "" && item.ExpectedDraft != v.DraftID {
			out.ReadinessReason = "draft_changed"
			return out, false
		}
		if item.ExpectedPublished != "" && item.ExpectedPublished != v.PublishedID {
			out.ReadinessReason = "published_changed"
			return out, false
		}
		out.Ready = true
		return out, false
	}

	if v.DraftID == "" {
		out.ReadinessReason = "no_draft"
		return out, false
	}
	if item.ExpectedDraft == "" || item.ExpectedDraft != v.DraftID {
		out.ReadinessReason = "draft_changed"
		return out, false
	}
	if item.ExpectedPublished != v.PublishedID {
		out.ReadinessReason = "published_changed"
		return out, false
	}
	if err := entries.CheckPublishGate(ctx, item.TypeID, item.DocumentID, item.Locale); err != nil {
		out.ReadinessReason = "review_stage_required"
		return out, false
	}
	out.Ready = true
	return out, false
}

func hydrateRelease(ctx context.Context, scope models.AccessScope, row releaseRow) (models.Release, error) {
	itemRows, err := db.Table("editorial_release_items").
		Select(
			"id", "release_id", "type_id", "document_id", "locale", "action",
			"unpublish_mode", "schema_revision", "expected_draft", "expected_published",
			"outcome", "outcome_detail",
		).
		WhereEq("release_id", row.ID).
		OrderBy("created_at").OrderBy("id").
		Get[itemRow](ctx)
	if err != nil {
		return models.Release{}, err
	}
	items := make([]models.ReleaseItem, 0, len(itemRows))
	readyCount := 0
	for _, ir := range itemRows {
		evaluated, _ := evaluateItem(ctx, scope, ir)
		if evaluated.Ready {
			readyCount++
		}
		items = append(items, evaluated)
	}
	readiness := "empty"
	if len(items) > 0 {
		if row.Mode == models.ReleaseModeAllowPartial {
			if readyCount > 0 {
				readiness = "ready"
			} else {
				readiness = "blocked"
			}
		} else {
			if readyCount == len(items) {
				readiness = "ready"
			} else {
				readiness = "blocked"
			}
		}
	}
	rel := models.Release{
		ID:                 row.ID,
		Name:               row.Name,
		Mode:               row.Mode,
		Status:             row.Status,
		Readiness:          readiness,
		Timezone:           row.Timezone,
		GroupNotifications: row.GroupNotifications,
		FailureReason:      row.FailureReason,
		PublishedCount:     row.PublishedCount,
		UnpublishedCount:   row.UnpublishedCount,
		SkippedCount:       row.SkippedCount,
		Creator:            row.Creator,
		ExecutedBy:         row.ExecutedBy,
		UpdatedAt:          row.UpdatedAt.UTC().Format(time.RFC3339),
		Items:              items,
	}
	if row.ScheduledAt != nil {
		rel.ScheduledAt = row.ScheduledAt.UTC().Format(time.RFC3339)
	}
	if row.ExecutedAt != nil {
		rel.ExecutedAt = row.ExecutedAt.UTC().Format(time.RFC3339)
	}
	return rel, nil
}

type executedEntryEvent struct {
	itemID     string
	typeID     string
	documentID string
	locale     string
	action     string
}

func Execute(ctx context.Context, scope models.AccessScope, releaseID string, httpClient *http.Client) (models.Release, error) {
	return executeRelease(ctx, scope, releaseID, false, httpClient)
}

// RetrySkipped re-attempts only skipped or failed items in a partial or failed release (D17).
// Already published/unpublished items are never re-executed or re-dispatched.
func RetrySkipped(ctx context.Context, scope models.AccessScope, releaseID string, refreshExpected bool, httpClient *http.Client) (models.Release, error) {
	if !scope.CanPublishContent && !scope.FullAdmin {
		return models.Release{}, models.ErrForbidden
	}
	rel, err := Get(ctx, scope, releaseID)
	if err != nil {
		return models.Release{}, err
	}
	if rel.Status != models.ReleaseStatusPartial && rel.Status != models.ReleaseStatusFailed {
		return models.Release{}, fmt.Errorf("%w: only partial or failed releases can retry skipped items", models.ErrConflict)
	}

	now := date.Now(ctx).UTC()
	claimed, err := db.Table("editorial_releases").
		WhereEq("id", releaseID).
		WhereIn("status", []string{models.ReleaseStatusPartial, models.ReleaseStatusFailed}).
		Update(ctx, db.Values{
			"status":     models.ReleaseStatusRunning,
			"updated_at": now,
		})
	if err != nil {
		return models.Release{}, err
	}
	if claimed != 1 {
		return models.Release{}, fmt.Errorf("%w: this release is already running or completed", models.ErrConflict)
	}

	itemRows, err := db.Table("editorial_release_items").
		Select(
			"id", "release_id", "type_id", "document_id", "locale", "action",
			"unpublish_mode", "schema_revision", "expected_draft", "expected_published",
			"outcome", "outcome_detail",
		).
		WhereEq("release_id", releaseID).
		OrderBy("created_at").OrderBy("id").
		Get[itemRow](ctx)
	if err != nil {
		return models.Release{}, err
	}

	publishedCount := 0
	unpublishedCount := 0
	skippedCount := 0
	var events []executedEntryEvent

	for _, item := range itemRows {
		if item.Outcome == models.ReleaseOutcomePublished {
			publishedCount++
			continue
		}
		if item.Outcome == models.ReleaseOutcomeUnpublished {
			unpublishedCount++
			continue
		}

		if refreshExpected {
			if pt, ptErr := posttypes.Get(ctx, item.TypeID, true); ptErr == nil {
				item.SchemaRevision = pt.ActiveID
			}
			if v, vErr := db.Table("document_variants").
				Select("id", "document_id", "locale", "draft_id", "published_id").
				WhereEq("document_id", item.DocumentID).
				WhereEq("locale", item.Locale).
				First[variantLookupRow](ctx); vErr == nil {
				item.ExpectedDraft = v.DraftID
				item.ExpectedPublished = v.PublishedID
				_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
					"schema_revision":    item.SchemaRevision,
					"expected_draft":     item.ExpectedDraft,
					"expected_published": item.ExpectedPublished,
					"updated_at":         now,
				})
			}
		}

		ev, alreadyUnpublished := evaluateItem(ctx, scope, item)
		if !ev.Ready {
			skippedCount++
			_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
				"outcome":        models.ReleaseOutcomeSkipped,
				"outcome_detail": ev.ReadinessReason,
				"updated_at":     now,
			})
			continue
		}

		if item.Action == models.ReleaseActionUnpublish {
			if alreadyUnpublished {
				unpublishedCount++
				_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
					"outcome":        models.ReleaseOutcomeUnpublished,
					"outcome_detail": "already_unpublished",
					"updated_at":     now,
				})
				continue
			}
			if err := entries.Unpublish(ctx, scope, item.TypeID, item.DocumentID, item.UnpublishMode, entries.PublicationInput{
				ExpectedPublished: item.ExpectedPublished,
				Input: entries.Input{
					SchemaRevision: item.SchemaRevision,
					ExpectedDraft:  item.ExpectedDraft,
					Locale:         item.Locale,
				},
			}); err != nil {
				skippedCount++
				_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
					"outcome":        models.ReleaseOutcomeFailed,
					"outcome_detail": err.Error(),
					"updated_at":     now,
				})
				continue
			}
			unpublishedCount++
			_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
				"outcome":        models.ReleaseOutcomeUnpublished,
				"outcome_detail": "",
				"updated_at":     now,
			})
			events = append(events, executedEntryEvent{
				itemID: item.ID, typeID: item.TypeID, documentID: item.DocumentID,
				locale: item.Locale, action: models.ReleaseActionUnpublish,
			})
			continue
		}

		if err := entries.Publish(ctx, scope, item.TypeID, item.DocumentID, entries.PublicationInput{
			ExpectedPublished: item.ExpectedPublished,
			Input: entries.Input{
				SchemaRevision: item.SchemaRevision,
				ExpectedDraft:  item.ExpectedDraft,
				Locale:         item.Locale,
			},
		}); err != nil {
			skippedCount++
			_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
				"outcome":        models.ReleaseOutcomeFailed,
				"outcome_detail": err.Error(),
				"updated_at":     now,
			})
			continue
		}
		publishedCount++
		_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
			"outcome":        models.ReleaseOutcomePublished,
			"outcome_detail": "",
			"updated_at":     now,
		})
		events = append(events, executedEntryEvent{
			itemID: item.ID, typeID: item.TypeID, documentID: item.DocumentID,
			locale: item.Locale, action: models.ReleaseActionPublish,
		})
	}

	status := models.ReleaseStatusDone
	failureReason := ""
	succeeded := publishedCount + unpublishedCount
	if succeeded == 0 {
		status = models.ReleaseStatusFailed
		failureReason = "no_items_completed"
	} else if skippedCount > 0 {
		status = models.ReleaseStatusPartial
	}
	if err := finalizeRelease(ctx, rel.ID, status, failureReason, publishedCount, unpublishedCount, skippedCount, scope.Actor, now); err != nil {
		return models.Release{}, err
	}
	finalRel, err := Get(ctx, scope, rel.ID)
	if err == nil {
		dispatchReleaseWebhooksWithSuffix(ctx, finalRel, events, fmt.Sprintf(":retry:%d", now.UnixNano()), httpClient)
	}
	return finalRel, err
}

func executeRelease(ctx context.Context, scope models.AccessScope, releaseID string, scheduled bool, httpClient *http.Client) (models.Release, error) {
	if !scope.CanPublishContent && !scope.FullAdmin {
		return models.Release{}, models.ErrForbidden
	}
	rel, err := Get(ctx, scope, releaseID)
	if err != nil {
		return models.Release{}, err
	}
	if rel.Status != models.ReleaseStatusPending {
		return models.Release{}, fmt.Errorf("%w: this release has already been executed", models.ErrConflict)
	}
	if !scheduled {
		if rel.Readiness == "empty" {
			return models.Release{}, fmt.Errorf("%w: add at least one item before running a release", models.ErrInvalid)
		}
		if rel.Readiness == "blocked" {
			return models.Release{}, fmt.Errorf("%w: resolve blocked items before running this release", models.ErrInvalid)
		}
	}

	now := date.Now(ctx).UTC()
	// Claim the release atomically so concurrent manual or scheduled runs cannot execute twice.
	claimed, err := db.Table("editorial_releases").
		WhereEq("id", releaseID).
		WhereEq("status", models.ReleaseStatusPending).
		Update(ctx, db.Values{
			"status":     models.ReleaseStatusRunning,
			"updated_at": now,
		})
	if err != nil {
		return models.Release{}, err
	}
	if claimed != 1 {
		return models.Release{}, fmt.Errorf("%w: this release is already running or completed", models.ErrConflict)
	}

	itemRows, err := db.Table("editorial_release_items").
		Select(
			"id", "release_id", "type_id", "document_id", "locale", "action",
			"unpublish_mode", "schema_revision", "expected_draft", "expected_published",
			"outcome", "outcome_detail",
		).
		WhereEq("release_id", releaseID).
		OrderBy("created_at").OrderBy("id").
		Get[itemRow](ctx)
	if err != nil {
		return models.Release{}, err
	}

	if len(itemRows) == 0 {
		if err := finalizeRelease(ctx, releaseID, models.ReleaseStatusDone, "", 0, 0, 0, scope.Actor, now); err != nil {
			return models.Release{}, err
		}
		finalRel, err := Get(ctx, scope, releaseID)
		if err == nil {
			dispatchReleaseWebhooks(ctx, finalRel, nil, httpClient)
		}
		return finalRel, err
	}

	if rel.Mode == models.ReleaseModeAllRequired {
		return executeAllRequired(ctx, scope, rel, itemRows, now, httpClient)
	}
	return executeAllowPartial(ctx, scope, rel, itemRows, now, httpClient)
}

func executeAllRequired(ctx context.Context, scope models.AccessScope, rel models.Release, items []itemRow, now time.Time, httpClient *http.Client) (models.Release, error) {
	var events []executedEntryEvent
	publishedCount := 0
	unpublishedCount := 0
	failedItemID := ""
	failureDetail := ""

	txErr := db.Transaction(ctx, func(ctx context.Context) error {
		for _, item := range items {
			ev, alreadyUnpublished := evaluateItem(ctx, scope, item)
			if !ev.Ready {
				failedItemID = item.ID
				failureDetail = ev.ReadinessReason
				return errors.New(ev.ReadinessReason)
			}
			if item.Action == models.ReleaseActionUnpublish {
				if alreadyUnpublished {
					if _, err := db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
						"outcome":        models.ReleaseOutcomeUnpublished,
						"outcome_detail": "already_unpublished",
						"updated_at":     now,
					}); err != nil {
						return err
					}
					unpublishedCount++
					continue
				}
				if err := entries.UnpublishInTx(ctx, scope, item.TypeID, item.DocumentID, item.UnpublishMode, entries.PublicationInput{
					ExpectedPublished: item.ExpectedPublished,
					Input: entries.Input{
						SchemaRevision: item.SchemaRevision,
						ExpectedDraft:  item.ExpectedDraft,
						Locale:         item.Locale,
					},
				}); err != nil {
					failedItemID = item.ID
					failureDetail = err.Error()
					return err
				}
				if _, err := db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
					"outcome":        models.ReleaseOutcomeUnpublished,
					"outcome_detail": "",
					"updated_at":     now,
				}); err != nil {
					return err
				}
				unpublishedCount++
				events = append(events, executedEntryEvent{
					itemID: item.ID, typeID: item.TypeID, documentID: item.DocumentID,
					locale: item.Locale, action: models.ReleaseActionUnpublish,
				})
				continue
			}

			if err := entries.PublishInTx(ctx, scope, item.TypeID, item.DocumentID, entries.PublicationInput{
				ExpectedPublished: item.ExpectedPublished,
				Input: entries.Input{
					SchemaRevision: item.SchemaRevision,
					ExpectedDraft:  item.ExpectedDraft,
					Locale:         item.Locale,
				},
			}); err != nil {
				failedItemID = item.ID
				failureDetail = err.Error()
				return err
			}
			if _, err := db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
				"outcome":        models.ReleaseOutcomePublished,
				"outcome_detail": "",
				"updated_at":     now,
			}); err != nil {
				return err
			}
			publishedCount++
			events = append(events, executedEntryEvent{
				itemID: item.ID, typeID: item.TypeID, documentID: item.DocumentID,
				locale: item.Locale, action: models.ReleaseActionPublish,
			})
		}
		return finalizeRelease(ctx, rel.ID, models.ReleaseStatusDone, "", publishedCount, unpublishedCount, 0, scope.Actor, now)
	})

	if txErr != nil {
		if failureDetail == "" {
			failureDetail = txErr.Error()
		}
		_ = db.Transaction(ctx, func(ctx context.Context) error {
			for _, item := range items {
				outcome := models.ReleaseOutcomeSkipped
				detail := "rolled_back"
				if item.ID == failedItemID {
					outcome = models.ReleaseOutcomeFailed
					detail = failureDetail
				}
				_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
					"outcome":        outcome,
					"outcome_detail": detail,
					"updated_at":     now,
				})
			}
			return finalizeRelease(ctx, rel.ID, models.ReleaseStatusFailed, failureDetail, 0, 0, len(items), scope.Actor, now)
		})
		finalRel, err := Get(ctx, scope, rel.ID)
		if err == nil {
			dispatchReleaseWebhooks(ctx, finalRel, nil, httpClient)
		}
		return finalRel, err
	}

	finalRel, err := Get(ctx, scope, rel.ID)
	if err == nil {
		dispatchReleaseWebhooks(ctx, finalRel, events, httpClient)
	}
	return finalRel, err
}

func executeAllowPartial(ctx context.Context, scope models.AccessScope, rel models.Release, items []itemRow, now time.Time, httpClient *http.Client) (models.Release, error) {
	var events []executedEntryEvent
	publishedCount := 0
	unpublishedCount := 0
	skippedCount := 0

	for _, item := range items {
		ev, alreadyUnpublished := evaluateItem(ctx, scope, item)
		if !ev.Ready {
			skippedCount++
			_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
				"outcome":        models.ReleaseOutcomeSkipped,
				"outcome_detail": ev.ReadinessReason,
				"updated_at":     now,
			})
			continue
		}
		if item.Action == models.ReleaseActionUnpublish {
			if alreadyUnpublished {
				unpublishedCount++
				_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
					"outcome":        models.ReleaseOutcomeUnpublished,
					"outcome_detail": "already_unpublished",
					"updated_at":     now,
				})
				continue
			}
			err := entries.Unpublish(ctx, scope, item.TypeID, item.DocumentID, item.UnpublishMode, entries.PublicationInput{
				ExpectedPublished: item.ExpectedPublished,
				Input: entries.Input{
					SchemaRevision: item.SchemaRevision,
					ExpectedDraft:  item.ExpectedDraft,
					Locale:         item.Locale,
				},
			})
			if err != nil {
				skippedCount++
				_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
					"outcome":        models.ReleaseOutcomeFailed,
					"outcome_detail": err.Error(),
					"updated_at":     now,
				})
				continue
			}
			unpublishedCount++
			_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
				"outcome":        models.ReleaseOutcomeUnpublished,
				"outcome_detail": "",
				"updated_at":     now,
			})
			events = append(events, executedEntryEvent{
				itemID: item.ID, typeID: item.TypeID, documentID: item.DocumentID,
				locale: item.Locale, action: models.ReleaseActionUnpublish,
			})
			continue
		}

		err := entries.Publish(ctx, scope, item.TypeID, item.DocumentID, entries.PublicationInput{
			ExpectedPublished: item.ExpectedPublished,
			Input: entries.Input{
				SchemaRevision: item.SchemaRevision,
				ExpectedDraft:  item.ExpectedDraft,
				Locale:         item.Locale,
			},
		})
		if err != nil {
			skippedCount++
			_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
				"outcome":        models.ReleaseOutcomeFailed,
				"outcome_detail": err.Error(),
				"updated_at":     now,
			})
			continue
		}
		publishedCount++
		_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
			"outcome":        models.ReleaseOutcomePublished,
			"outcome_detail": "",
			"updated_at":     now,
		})
		events = append(events, executedEntryEvent{
			itemID: item.ID, typeID: item.TypeID, documentID: item.DocumentID,
			locale: item.Locale, action: models.ReleaseActionPublish,
		})
	}

	status := models.ReleaseStatusDone
	failureReason := ""
	succeeded := publishedCount + unpublishedCount
	if succeeded == 0 {
		status = models.ReleaseStatusFailed
		failureReason = "no_items_completed"
	} else if skippedCount > 0 {
		status = models.ReleaseStatusPartial
	}
	if err := finalizeRelease(ctx, rel.ID, status, failureReason, publishedCount, unpublishedCount, skippedCount, scope.Actor, now); err != nil {
		return models.Release{}, err
	}
	finalRel, err := Get(ctx, scope, rel.ID)
	if err == nil {
		dispatchReleaseWebhooks(ctx, finalRel, events, httpClient)
	}
	return finalRel, err
}

func finalizeRelease(ctx context.Context, releaseID, status, failureReason string, published, unpublished, skipped int, actor string, now time.Time) error {
	_, err := db.Table("editorial_releases").WhereEq("id", releaseID).Update(ctx, db.Values{
		"status":            status,
		"failure_reason":    failureReason,
		"published_count":   published,
		"unpublished_count": unpublished,
		"skipped_count":     skipped,
		"executed_by":       actor,
		"executed_at":       now,
		"updated_at":        now,
	})
	return err
}

func dispatchReleaseWebhooks(ctx context.Context, rel models.Release, events []executedEntryEvent, httpClient *http.Client) {
	dispatchReleaseWebhooksWithSuffix(ctx, rel, events, "", httpClient)
}

func dispatchReleaseWebhooksWithSuffix(ctx context.Context, rel models.Release, events []executedEntryEvent, keySuffix string, httpClient *http.Client) {
	integrations.DispatchEventWithOptions(ctx, "release.completed", map[string]any{
		"releaseId":        rel.ID,
		"name":             rel.Name,
		"mode":             rel.Mode,
		"status":           rel.Status,
		"failureReason":    rel.FailureReason,
		"publishedCount":   rel.PublishedCount,
		"unpublishedCount": rel.UnpublishedCount,
		"skippedCount":     rel.SkippedCount,
		"items":            rel.Items,
	}, integrations.DispatchOptions{
		DeliveryKey: "release:" + rel.ID + ":completed" + keySuffix,
		HTTPClient:  httpClient,
	})

	exclude := ""
	if rel.GroupNotifications {
		exclude = "release.completed"
	}
	for _, ev := range events {
		payload := map[string]any{
			"releaseId":  rel.ID,
			"typeId":     ev.typeID,
			"documentId": ev.documentID,
			"locale":     ev.locale,
		}
		if ev.action == models.ReleaseActionPublish {
			integrations.DispatchEventWithOptions(ctx, "entry.publish", payload, integrations.DispatchOptions{
				DeliveryKey:           "release:" + rel.ID + ":item:" + ev.itemID + ":entry.publish",
				ExcludeIfSubscribedTo: exclude,
				HTTPClient:            httpClient,
			})
			integrations.DispatchEventWithOptions(ctx, "content.published", payload, integrations.DispatchOptions{
				DeliveryKey:           "release:" + rel.ID + ":item:" + ev.itemID + ":content.published",
				ExcludeIfSubscribedTo: exclude,
				HTTPClient:            httpClient,
			})
			continue
		}
		integrations.DispatchEventWithOptions(ctx, "entry.unpublish", payload, integrations.DispatchOptions{
			DeliveryKey:           "release:" + rel.ID + ":item:" + ev.itemID + ":entry.unpublish",
			ExcludeIfSubscribedTo: exclude,
			HTTPClient:            httpClient,
		})
		integrations.DispatchEventWithOptions(ctx, "content.unpublished", payload, integrations.DispatchOptions{
			DeliveryKey:           "release:" + rel.ID + ":item:" + ev.itemID + ":content.unpublished",
			ExcludeIfSubscribedTo: exclude,
			HTTPClient:            httpClient,
		})
	}
}

func resolveCreatorScope(ctx context.Context, creator string) (models.AccessScope, error) {
	installed, err := models.InstalledCMS(ctx)
	if err != nil {
		return models.AccessScope{}, err
	}
	if installed.AuthMode == models.AuthOff {
		return models.FullAccess(creator), nil
	}
	if !strings.HasPrefix(creator, "staff:") {
		return models.AccessScope{Actor: creator}, nil
	}
	subject := strings.TrimPrefix(creator, "staff:")
	if installed.AuthMode == models.AuthLaravel {
		isAdmin := installed.AdminUserID != nil && *installed.AdminUserID == subject
		if !isAdmin {
			member, mErr := models.FindPasswordMember(ctx, subject)
			if mErr != nil || member.Status != models.MemberActive {
				return models.AccessScope{Actor: creator}, nil
			}
		}
		return models.ResolveAccessScope(ctx, subject, creator, isAdmin)
	}
	isAdmin := installed.OIDCSubject != nil && *installed.OIDCSubject == subject
	if !isAdmin {
		member, mErr := models.FindOIDCMember(ctx, subject)
		if mErr != nil || member.Status != models.MemberActive {
			return models.AccessScope{Actor: creator}, nil
		}
	}
	return models.ResolveAccessScope(ctx, subject, creator, isAdmin)
}

func ProcessDue(ctx context.Context, httpClient *http.Client) (int, error) {
	now := date.Now(ctx).UTC()
	rows, err := db.Table("editorial_releases").
		Select(
			"id", "name", "mode", "status", "scheduled_at", "timezone",
			"group_notifications", "failure_reason", "published_count",
			"unpublished_count", "skipped_count", "creator", "executed_by",
			"executed_at", "updated_at",
		).
		WhereEq("status", models.ReleaseStatusPending).
		WhereNotNull("scheduled_at").
		Where("scheduled_at", "<=", now).
		OrderBy("scheduled_at").OrderBy("id").
		Get[releaseRow](ctx)
	if err != nil {
		return 0, err
	}

	processed := 0
	for _, row := range rows {
		if row.ScheduledAt == nil {
			continue
		}
		overdue := now.Sub(row.ScheduledAt.UTC())
		itemRows, err := db.Table("editorial_release_items").
			Select("id").
			WhereEq("release_id", row.ID).
			Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return processed, err
		}

		// Releases past the 5-minute recovery window never publish; empty ones close as Done, nonempty fail as missed_schedule.
		if overdue > MissedScheduleWindow {
			claimed, claimErr := db.Table("editorial_releases").
				WhereEq("id", row.ID).
				WhereEq("status", models.ReleaseStatusPending).
				Update(ctx, db.Values{"status": models.ReleaseStatusRunning, "updated_at": now})
			if claimErr != nil || claimed != 1 {
				continue
			}
			if len(itemRows) == 0 {
				if err := finalizeRelease(ctx, row.ID, models.ReleaseStatusDone, "", 0, 0, 0, "scheduler", now); err != nil {
					return processed, err
				}
			} else {
				_ = db.Transaction(ctx, func(ctx context.Context) error {
					for _, item := range itemRows {
						_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
							"outcome":        models.ReleaseOutcomeSkipped,
							"outcome_detail": "missed_schedule",
							"updated_at":     now,
						})
					}
					return finalizeRelease(ctx, row.ID, models.ReleaseStatusFailed, "missed_schedule", 0, 0, len(itemRows), "scheduler", now)
				})
			}
			if finalRel, getErr := Get(ctx, models.FullAccess("scheduler"), row.ID); getErr == nil {
				dispatchReleaseWebhooks(ctx, finalRel, nil, httpClient)
			}
			processed++
			continue
		}

		scope, err := resolveCreatorScope(ctx, row.Creator)
		if err != nil {
			return processed, err
		}
		if !scope.CanPublishContent && !scope.FullAdmin {
			claimed, claimErr := db.Table("editorial_releases").
				WhereEq("id", row.ID).
				WhereEq("status", models.ReleaseStatusPending).
				Update(ctx, db.Values{"status": models.ReleaseStatusRunning, "updated_at": now})
			if claimErr != nil || claimed != 1 {
				continue
			}
			_ = db.Transaction(ctx, func(ctx context.Context) error {
				for _, item := range itemRows {
					_, _ = db.Table("editorial_release_items").WhereEq("id", item.ID).Update(ctx, db.Values{
						"outcome":        models.ReleaseOutcomeSkipped,
						"outcome_detail": "creator_unauthorized",
						"updated_at":     now,
					})
				}
				return finalizeRelease(ctx, row.ID, models.ReleaseStatusFailed, "creator_unauthorized", 0, 0, len(itemRows), "scheduler", now)
			})
			if finalRel, getErr := Get(ctx, models.FullAccess("scheduler"), row.ID); getErr == nil {
				dispatchReleaseWebhooks(ctx, finalRel, nil, httpClient)
			}
			processed++
			continue
		}

		if _, err := executeRelease(ctx, scope, row.ID, true, httpClient); err != nil && !errors.Is(err, models.ErrConflict) {
			return processed, err
		}
		processed++
	}
	return processed, nil
}
