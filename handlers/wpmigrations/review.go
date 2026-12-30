package wpmigrations

import (
	"net/http"
	"strings"

	wp "github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type reviewerInput struct {
	ReviewID   string `json:"reviewId"`
	Editorial  string `json:"editorial"`
	Operations string `json:"operations"`
	DataOwner  string `json:"dataOwner"`
}

func (f *reviewerInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ReviewID, rule.Required, rule.Max(64)), rule.Field(&f.Editorial, rule.Required, rule.Max(128)), rule.Field(&f.Operations, rule.Required, rule.Max(128)), rule.Field(&f.DataOwner, rule.Required, rule.Max(128)))
}
func OpenReview(r *web.Request) *web.Response {
	f, err := r.Validate[reviewerInput]()
	if err != nil {
		return web.Fail(err)
	}
	review := wp.CutoverReview{Editorial: strings.TrimSpace(f.Editorial), Operations: strings.TrimSpace(f.Operations), DataOwner: strings.TrimSpace(f.DataOwner)}
	if review.Editorial == "" || review.Operations == "" || review.DataOwner == "" || review.Editorial == review.Operations || review.Editorial == review.DataOwner || review.Operations == review.DataOwner {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	report, err := wp.ReconcileSite(r, r.PathValue("site"))
	if err != nil {
		return failure(err)
	}
	if !report.ReadyForCutover || report.ReviewID != f.ReviewID {
		return web.Abort(http.StatusConflict)
	}
	roundID, err := wp.OpenReview(r, report, accounts.Actor(r), review)
	if err != nil {
		return failure(err)
	}
	return web.Created(decisionInput{ReviewID: report.ReviewID, RoundID: roundID})
}

type decisionInput struct {
	ReviewID string `json:"reviewId"`
	RoundID  string `json:"roundId"`
}

func (f *decisionInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ReviewID, rule.Required, rule.Max(64)), rule.Field(&f.RoundID, rule.Required, rule.Max(21)))
}

func ShowReview(r *web.Request) *web.Response { return assignedReview(r, nil) }
func ApproveReview(r *web.Request) *web.Response {
	f, err := r.Validate[decisionInput]()
	if err != nil {
		return web.Fail(err)
	}
	return assignedReview(r, &f)
}
func assignedReview(r *web.Request, decision *decisionInput) *web.Response {
	site := r.PathValue("site")
	review, err := wp.CurrentReview(r, site)
	if err != nil {
		return failure(err)
	}
	subject := strings.TrimPrefix(accounts.Actor(r), "staff:")
	role := review.Responsibility(subject)
	if role == "" {
		return web.Abort(http.StatusForbidden)
	}
	report, err := wp.ReconcileSite(r, site)
	if err != nil {
		return failure(err)
	}
	if !report.ReadyForCutover || review.ReviewID != report.ReviewID {
		return web.Abort(http.StatusConflict)
	}
	if decision == nil {
		return web.JSON(struct {
			Responsibility string                  `json:"responsibility"`
			RoundID        string                  `json:"roundId"`
			Report         wp.ReconciliationReport `json:"report"`
		}{role, review.ID, report})
	}
	if decision.ReviewID != review.ReviewID || decision.RoundID != review.ID {
		return web.Abort(http.StatusConflict)
	}
	ok, err := review.Approve(r, subject)
	if err != nil {
		return failure(err)
	}
	if !ok {
		return web.Abort(http.StatusConflict)
	}
	return web.NoContent()
}
