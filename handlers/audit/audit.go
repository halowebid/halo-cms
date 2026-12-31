package audit

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type auditQuery struct {
	Actor  string `json:"actor"`
	Event  string `json:"event"`
	From   string `json:"from"`
	To     string `json:"to"`
	Cutoff string `json:"cutoff"`
	Cursor string `json:"cursor"`
	Limit  int    `json:"limit"`
}

func (q *auditQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Actor, rule.Max(128)),
		rule.Field(&q.Event, rule.Max(80)),
		rule.Field(&q.From, rule.Max(64)),
		rule.Field(&q.To, rule.Max(64)),
		rule.Field(&q.Cutoff, rule.Max(64)),
		rule.Field(&q.Cursor, rule.Max(256)),
	)
}

type pruneForm struct {
	RetentionDays int `json:"retentionDays"`
}

func (f *pruneForm) Rules() validation.Rules {
	return validation.For(f)
}

func Index(r *web.Request) *web.Response {
	query, err := r.Query[auditQuery]()
	if err != nil {
		return web.Fail(err)
	}
	page, err := auditactions.Search(r, auditactions.Filter{
		Actor:  query.Actor,
		Event:  query.Event,
		From:   query.From,
		To:     query.To,
		Cutoff: query.Cutoff,
		Cursor: query.Cursor,
		Limit:  query.Limit,
	})
	if err != nil {
		return failure(err)
	}
	if r.IsJSON() || (r.Header.Get("X-Inertia") == "" && strings.Contains(r.Header.Get("Accept"), "application/json")) {
		return web.JSON(page).WithHeader("Cache-Control", "no-store")
	}
	return inertia.Render("audit/index", inertia.Props{
		"page":    page,
		"filters": query,
	})
}

func ExportCSV(r *web.Request) *web.Response {
	query, err := r.Query[auditQuery]()
	if err != nil {
		return web.Fail(err)
	}
	raw, page, err := auditactions.ExportCSVPart(r, auditactions.Filter{
		Actor:  query.Actor,
		Event:  query.Event,
		From:   query.From,
		To:     query.To,
		Cutoff: query.Cutoff,
		Cursor: query.Cursor,
		Limit:  query.Limit,
	})
	if err != nil {
		return failure(err)
	}
	return web.Text(string(raw)).
		WithHeader("Content-Type", "text/csv; charset=utf-8").
		WithHeader("Content-Disposition", `attachment; filename="halo-audit-part.csv"`).
		WithHeader("Cache-Control", "no-store").
		WithHeader("X-Audit-Cutoff", page.Cutoff).
		WithHeader("X-Audit-Next-Cursor", page.NextCursor).
		WithHeader("X-Audit-Done", strconv.FormatBool(page.Done))
}

func Prune(r *web.Request) *web.Response {
	form, err := r.Validate[pruneForm]()
	if err != nil {
		return web.Fail(err)
	}
	deleted, err := auditactions.PruneOlderThan(r, form.RetentionDays)
	if err != nil {
		return failure(err)
	}
	if r.Header.Get("X-Inertia") == "true" {
		return web.Redirect("/dashboard/audit").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(map[string]any{"deleted": deleted}).WithHeader("Cache-Control", "no-store")
}

func failure(err error) *web.Response {
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		var invalid validation.Errors
		invalid.Add("form", ve.Message)
		for field, messages := range ve.Fields {
			for _, message := range messages {
				invalid.Add(field, message)
			}
		}
		return web.InvalidErrors(invalid)
	}
	return web.Fail(err)
}
