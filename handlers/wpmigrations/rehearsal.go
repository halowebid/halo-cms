package wpmigrations

import (
	"errors"
	"net/http"
	"strings"

	wp "github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type rehearsalInput struct {
	ReviewID    string `json:"reviewId"`
	FallbackRef string `json:"fallbackRef"`
	CaptureRef  string `json:"captureRef"`
	RecoveryRef string `json:"recoveryRef"`
}

func (f *rehearsalInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ReviewID, rule.Required, rule.Max(64)),
		rule.Field(&f.FallbackRef, rule.Required, rule.Max(128)),
		rule.Field(&f.CaptureRef, rule.Required, rule.Max(128)),
		rule.Field(&f.RecoveryRef, rule.Required, rule.Max(128)))
}
func StartRehearsal(r *web.Request) *web.Response {
	f, err := r.Validate[rehearsalInput]()
	if err != nil {
		return web.Fail(err)
	}
	input := wp.Rehearsal{SiteID: r.PathValue("site"), RoundID: r.PathValue("round"), Operator: accounts.Actor(r), ReviewID: f.ReviewID,
		FallbackRef: strings.TrimSpace(f.FallbackRef), CaptureRef: strings.TrimSpace(f.CaptureRef), RecoveryRef: strings.TrimSpace(f.RecoveryRef)}
	if input.FallbackRef == "" || input.CaptureRef == "" || input.RecoveryRef == "" {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	result, err := wp.StartRehearsal(r, input)
	if errors.Is(err, wp.ErrRehearsalConflict) {
		return web.Abort(http.StatusConflict)
	}
	if err != nil {
		return failure(err)
	}
	if result.Created {
		return web.Created(result.Rehearsal)
	}
	return web.JSON(result.Rehearsal)
}
func ShowRehearsal(r *web.Request) *web.Response {
	row, err := wp.LoadRehearsal(r, r.PathValue("site"), r.PathValue("round"))
	if err != nil {
		return failure(err)
	}
	return web.JSON(row)
}

func ShowLedger(r *web.Request) *web.Response {
	row, err := wp.LoadRehearsal(r, r.PathValue("site"), r.PathValue("round"))
	if err != nil {
		return failure(err)
	}
	ledger, err := row.Ledger(r)
	if err != nil {
		return failure(err)
	}
	return web.JSON(ledger)
}

type pauseInput struct {
	LedgerID string `json:"ledgerId"`
}

func (f *pauseInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.LedgerID, rule.Required, rule.Max(64)))
}
func PauseRehearsal(r *web.Request) *web.Response {
	f, err := r.Validate[pauseInput]()
	if err != nil {
		return web.Fail(err)
	}
	row, err := wp.PauseRehearsal(r, wp.LedgerDecision{SiteID: r.PathValue("site"), RoundID: r.PathValue("round"), LedgerID: f.LedgerID, Operator: accounts.Actor(r)})
	if errors.Is(err, wp.ErrRehearsalConflict) {
		return web.Abort(http.StatusConflict)
	}
	if err != nil {
		return failure(err)
	}
	return web.JSON(row)
}

type closeInput struct {
	LedgerID          string `json:"ledgerId"`
	FallbackCheck     string `json:"fallbackCheck"`
	ReconciliationRef string `json:"reconciliationRef"`
}

func (f *closeInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.LedgerID, rule.Required, rule.Max(64)), rule.Field(&f.FallbackCheck, rule.Required, rule.Max(128)), rule.Field(&f.ReconciliationRef, rule.Required, rule.Max(128)))
}
func CloseRehearsal(r *web.Request) *web.Response {
	f, err := r.Validate[closeInput]()
	if err != nil {
		return web.Fail(err)
	}
	row, err := wp.CloseRehearsal(r, wp.LedgerDecision{SiteID: r.PathValue("site"), RoundID: r.PathValue("round"), LedgerID: f.LedgerID, Operator: accounts.Actor(r), FallbackCheck: strings.TrimSpace(f.FallbackCheck), ReconciliationRef: strings.TrimSpace(f.ReconciliationRef)})
	if errors.Is(err, wp.ErrRehearsalConflict) {
		return web.Abort(http.StatusConflict)
	}
	if err != nil {
		return failure(err)
	}
	return web.JSON(row)
}

func CompareProfile(r *web.Request) *web.Response {
	preview, err := wp.CompareProfile(r, r.PathValue("pilot"), r.PathValue("site"))
	if errors.Is(err, wp.ErrRehearsalConflict) {
		return web.Abort(http.StatusConflict)
	}
	if err != nil {
		return failure(err)
	}
	return web.JSON(preview)
}
