package wpmigrations

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var ErrRehearsalConflict = errors.New("review or rehearsal changed")

type Rehearsal struct {
	SiteID      string    `db:"site_id" json:"siteId"`
	RoundID     string    `db:"round_id" json:"roundId"`
	ReviewID    string    `db:"review_id" json:"reviewId"`
	State       string    `db:"state" json:"state"`
	FallbackRef string    `db:"fallback_ref" json:"fallbackRef"`
	CaptureRef  string    `db:"capture_ref" json:"captureRef"`
	RecoveryRef string    `db:"recovery_ref" json:"recoveryRef"`
	Operator    string    `db:"operator" json:"operator"`
	CreatedAt   time.Time `db:"created_at" json:"createdAt"`
	Baseline    string    `db:"baseline_json" json:"-"`
}

func LoadRehearsal(ctx context.Context, siteID, roundID string) (Rehearsal, error) {
	row, err := db.Table("wp_cutover_rehearsals").WhereEq("site_id", siteID).WhereEq("round_id", roundID).First[Rehearsal](ctx)
	if db.IsNotFound(err) {
		return Rehearsal{}, models.ErrNotFound
	}
	return row, err
}

type RehearsalStart struct {
	Rehearsal Rehearsal
	Created   bool
}

func StartRehearsal(ctx context.Context, input Rehearsal) (RehearsalStart, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (RehearsalStart, error) {
		site, err := db.Table("wp_migration_sites").WhereEq("id", input.SiteID).LockForUpdate().First[siteRow](ctx)
		if db.IsNotFound(err) {
			return RehearsalStart{}, models.ErrNotFound
		}
		if err != nil {
			return RehearsalStart{}, err
		}
		if site.ReviewRoundID != input.RoundID {
			return RehearsalStart{}, ErrRehearsalConflict
		}
		current, err := ReconcileSite(ctx, site.ID)
		if err != nil {
			return RehearsalStart{}, err
		}
		if !current.ReviewApproved || current.ReviewID != input.ReviewID {
			return RehearsalStart{}, ErrRehearsalConflict
		}
		existing, err := LoadRehearsal(ctx, site.ID, input.RoundID)
		if err == nil {
			if existing.Operator != input.Operator || existing.FallbackRef != input.FallbackRef || existing.CaptureRef != input.CaptureRef || existing.RecoveryRef != input.RecoveryRef {
				return RehearsalStart{}, ErrRehearsalConflict
			}
			return RehearsalStart{Rehearsal: existing}, nil
		}
		if !errors.Is(err, models.ErrNotFound) {
			return RehearsalStart{}, err
		}
		active, err := db.Table("wp_cutover_rehearsals").WhereEq("site_id", site.ID).WhereNe("state", "closed").Exists(ctx)
		if err != nil {
			return RehearsalStart{}, err
		}
		if active {
			return RehearsalStart{}, ErrRehearsalConflict
		}
		inventory, err := captureWrites(ctx)
		if err != nil {
			return RehearsalStart{}, err
		}
		baseline, err := json.Marshal(inventory)
		if err != nil {
			return RehearsalStart{}, err
		}
		input.State = "observing"
		input.CreatedAt = date.Now(ctx).UTC()
		err = db.Table("wp_cutover_rehearsals").Insert(ctx, db.Values{
			"round_id": input.RoundID, "site_id": site.ID, "review_id": input.ReviewID, "state": input.State,
			"fallback_ref": input.FallbackRef, "capture_ref": input.CaptureRef, "recovery_ref": input.RecoveryRef, "operator": input.Operator,
			"baseline_json": string(baseline), "created_at": input.CreatedAt, "updated_at": input.CreatedAt,
		})
		return RehearsalStart{Rehearsal: input, Created: true}, err
	})
}

// A WordPress source is not a tenant. New drafts and inquiries belong to the destination installation.
type writeInventory struct {
	Revisions []string `json:"revisions"`
	Inquiries []string `json:"inquiries"`
}

func captureWrites(ctx context.Context) (writeInventory, error) {
	var result writeInventory
	for _, source := range []struct {
		table string
		ids   *[]string
	}{{"content_revisions", &result.Revisions}, {"contact_inquiries", &result.Inquiries}} {
		rows, err := db.Table(source.table).Select("id").OrderBy("id").Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return writeInventory{}, err
		}
		for _, row := range rows {
			*source.ids = append(*source.ids, row.ID)
		}
	}
	return result, nil
}
