package wpmigrations

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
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
