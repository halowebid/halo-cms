package wpmigrations

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type WriteLedger struct {
	RoundID   string   `json:"roundId"`
	LedgerID  string   `json:"ledgerId,omitempty"`
	Revisions []string `json:"revisions"`
	Inquiries []string `json:"inquiries"`
}

func newWriteIDs(before, after []string) []string {
	known := make(map[string]bool, len(before))
	for _, id := range before {
		known[id] = true
	}
	added := []string{}
	for _, id := range after {
		if !known[id] {
			added = append(added, id)
		}
	}
	return added
}

func (drill Rehearsal) Ledger(ctx context.Context) (WriteLedger, error) {
	if drill.State == "closed" {
		saved, err := savedLedger(ctx, drill)
		if err != nil {
			return WriteLedger{}, err
		}
		var frozen WriteLedger
		if err := json.Unmarshal([]byte(saved.JSON), &frozen); err != nil {
			return WriteLedger{}, err
		}
		return frozen, nil
	}
	var before writeInventory
	if err := json.Unmarshal([]byte(drill.Baseline), &before); err != nil {
		return WriteLedger{}, err
	}
	after, err := captureWrites(ctx)
	if err != nil {
		return WriteLedger{}, err
	}
	ledger := WriteLedger{RoundID: drill.RoundID, Revisions: newWriteIDs(before.Revisions, after.Revisions), Inquiries: newWriteIDs(before.Inquiries, after.Inquiries)}
	raw, err := json.Marshal(ledger)
	if err != nil {
		return WriteLedger{}, err
	}
	ledger.LedgerID = fmt.Sprintf("%x", sha256.Sum256(raw))
	return ledger, nil
}

func lockRehearsalSite(ctx context.Context, siteID string) error {
	_, err := db.Table("wp_migration_sites").WhereEq("id", siteID).LockForUpdate().First[siteRow](ctx)
	if db.IsNotFound(err) {
		return models.ErrNotFound
	}
	return err
}
func checkMigrationPause(ctx context.Context, siteID string) error {
	if err := lockRehearsalSite(ctx, siteID); err != nil {
		return err
	}
	paused, err := db.Table("wp_cutover_rehearsals").WhereEq("site_id", siteID).WhereEq("state", "paused").Exists(ctx)
	if err != nil {
		return err
	}
	if paused {
		return invalid("Reconcile the paused rehearsal before importing.")
	}
	return nil
}

type ledgerAudit struct {
	JSON              string `db:"ledger_json"`
	FallbackCheck     string `db:"fallback_check"`
	ReconciliationRef string `db:"reconciliation_ref"`
	Operator          string `db:"operator"`
}

func savedLedger(ctx context.Context, drill Rehearsal) (ledgerAudit, error) {
	return db.Table("wp_cutover_ledgers").WhereEq("round_id", drill.RoundID).WhereEq("state", drill.State).First[ledgerAudit](ctx)
}

type LedgerDecision struct {
	FallbackCheck, ReconciliationRef    string
	SiteID, RoundID, LedgerID, Operator string
}

func PauseRehearsal(ctx context.Context, input LedgerDecision) (Rehearsal, error) {
	return decideLedger(ctx, input, "observing", "paused")
}
func CloseRehearsal(ctx context.Context, input LedgerDecision) (Rehearsal, error) {
	if input.FallbackCheck == "" || input.ReconciliationRef == "" {
		return Rehearsal{}, ErrRehearsalConflict
	}
	return decideLedger(ctx, input, "paused", "closed")
}
func decideLedger(ctx context.Context, input LedgerDecision, prior, next string) (Rehearsal, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (Rehearsal, error) {
		if err := lockRehearsalSite(ctx, input.SiteID); err != nil {
			return Rehearsal{}, err
		}
		drill, err := LoadRehearsal(ctx, input.SiteID, input.RoundID)
		if err != nil {
			return Rehearsal{}, err
		}
		ledger, err := drill.Ledger(ctx)
		if err != nil {
			return Rehearsal{}, err
		}
		if input.LedgerID != ledger.LedgerID {
			return Rehearsal{}, ErrRehearsalConflict
		}
		if drill.State == next {
			saved, err := savedLedger(ctx, drill)
			if err != nil {
				return Rehearsal{}, err
			}
			if saved.Operator != input.Operator || saved.FallbackCheck != input.FallbackCheck || saved.ReconciliationRef != input.ReconciliationRef {
				return Rehearsal{}, ErrRehearsalConflict
			}
			return drill, nil
		}
		if drill.State != prior {
			return Rehearsal{}, ErrRehearsalConflict
		}
		drill.State = next
		if err := recordLedger(ctx, drill, ledger, input); err != nil {
			return Rehearsal{}, err
		}
		return drill, nil
	})
}
func recordLedger(ctx context.Context, drill Rehearsal, ledger WriteLedger, input LedgerDecision) error {
	raw, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	id, err := nanoid.New()
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("wp_cutover_ledgers").Insert(ctx, db.Values{
		"id": id, "round_id": drill.RoundID, "state": drill.State, "operator": input.Operator,
		"fallback_check": input.FallbackCheck, "reconciliation_ref": input.ReconciliationRef, "ledger_json": string(raw), "created_at": now, "updated_at": now,
	}); err != nil {
		return err
	}
	_, err = db.Table("wp_cutover_rehearsals").WhereEq("round_id", drill.RoundID).Update(ctx, db.Values{"state": drill.State, "updated_at": now})
	return err
}
