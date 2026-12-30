package wpmigrations

import (
	"context"
	"time"

	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type CutoverReview struct {
	ID           string `db:"id"`
	ReviewID     string `db:"review_id"`
	Editorial    string `db:"editorial"`
	Operations   string `db:"operations"`
	DataOwner    string `db:"data_owner"`
	EditorialAt  string `db:"editorial_approved_at"`
	OperationsAt string `db:"operations_approved_at"`
	DataOwnerAt  string `db:"data_owner_approved_at"`
}

func (review CutoverReview) Responsibility(subject string) string {
	if subject == "" {
		return ""
	}
	switch subject {
	case review.Editorial:
		return "editorial"
	case review.Operations:
		return "operations"
	case review.DataOwner:
		return "dataOwner"
	}
	return ""
}

func CurrentReview(ctx context.Context, siteID string) (CutoverReview, error) {
	site, err := db.Table("wp_migration_sites").Select("review_round_id").WhereEq("id", siteID).First[siteRow](ctx)
	if err != nil {
		return CutoverReview{}, err
	}
	if site.ReviewRoundID == "" {
		return CutoverReview{}, nil
	}
	review, err := db.Table("wp_cutover_reviews").WhereEq("site_id", siteID).WhereEq("id", site.ReviewRoundID).First[CutoverReview](ctx)
	if db.IsNotFound(err) {
		return CutoverReview{}, nil
	}
	return review, err
}

func OpenReview(ctx context.Context, report ReconciliationReport, actor string, review CutoverReview) error {
	id, err := nanoid.New()
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	_, err = db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		site, err := db.Table("wp_migration_sites").WhereEq("id", report.SiteID).LockForUpdate().First[siteRow](ctx)
		if err != nil {
			return false, err
		}
		current, err := ReconcileSite(ctx, site.ID)
		if err != nil {
			return false, err
		}
		if !current.ReadyForCutover || current.ReviewID != report.ReviewID {
			return false, invalid("Refresh the reconciliation report.")
		}
		if err := db.Table("wp_cutover_reviews").Insert(ctx, db.Values{
			"id": id, "site_id": report.SiteID, "review_id": report.ReviewID,
			"opened_by": actor, "editorial": review.Editorial, "operations": review.Operations, "data_owner": review.DataOwner,
			"created_at": now, "updated_at": now,
		}); err != nil {
			return false, err
		}
		_, err = db.Table("wp_migration_sites").WhereEq("id", site.ID).Update(ctx, db.Values{"review_round_id": id})
		return err == nil, err
	})
	return err
}

func (review CutoverReview) Approve(ctx context.Context, subject string) (bool, error) {
	var column string
	switch review.Responsibility(subject) {
	case "editorial":
		column = "editorial_approved_at"
	case "operations":
		column = "operations_approved_at"
	case "dataOwner":
		column = "data_owner_approved_at"
	default:
		return false, nil
	}
	now := date.Now(ctx).UTC()
	current := db.Table("wp_cutover_reviews").WhereEq("id", review.ID)
	n, err := current.WhereEq(column, "").Update(ctx, db.Values{column: now.Format(time.RFC3339Nano), "updated_at": now})
	if err != nil || n > 0 {
		return n > 0, err
	}
	return db.Table("wp_cutover_reviews").WhereEq("id", review.ID).Exists(ctx)
}
