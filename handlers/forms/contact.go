package forms

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/forms"
	"github.com/halowebid/halo-cms/actions/site"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type labels forms.Revision

func (f *labels) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.EmailLabel, rule.Required, rule.Max(100)),
		rule.Field(&f.MessageLabel, rule.Required, rule.Max(100)),
	)
}

func Show(r *web.Request) *web.Response {
	revision, err := forms.Current(r)
	if err != nil {
		return web.Abort(http.StatusInternalServerError)
	}
	if revision.Version == 0 {
		return web.Abort(http.StatusNotFound)
	}
	return web.JSON(revision).WithHeader("Cache-Control", "no-store")
}

func Publish(r *web.Request) *web.Response {
	f, err := r.Validate[labels]()
	if err != nil {
		return web.Fail(err)
	}
	revision, err := forms.Publish(r, forms.Revision(f))
	if err != nil {
		return failure(err)
	}
	if r.Header.Get("X-Inertia") != "" || !r.IsJSON() {
		return web.Redirect("/dashboard/forms/contact").WithStatus(http.StatusSeeOther)
	}
	return web.Created(revision)
}

type inquiry forms.Inquiry

func (f *inquiry) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Version, rule.Required, rule.Min(1)),
		rule.Field(&f.Key, rule.Required, rule.Regex(`^[a-f0-9]{32}$`)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Message, rule.Required, rule.Max(4000)),
	)
}

func Store(r *web.Request) *web.Response { return submit(r).WithHeader("Cache-Control", "no-store") }

func submit(r *web.Request) *web.Response {
	fields, err := r.JSON[map[string]json.RawMessage]()
	if err != nil || !r.IsJSON() {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	for key := range fields {
		switch key {
		case "version", "key", "email", "message":
		default:
			return web.Abort(http.StatusUnprocessableEntity)
		}
	}
	f, err := r.Validate[inquiry]()
	if err != nil || strings.TrimSpace(f.Message) == "" {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	if err := forms.Submit(r, forms.Inquiry(f)); err != nil {
		return failure(err)
	}
	return web.NoContent()
}

func failure(err error) *web.Response {
	if errors.Is(err, forms.ErrConflict) {
		return web.Abort(http.StatusConflict)
	}
	return web.Abort(http.StatusInternalServerError)
}

func Contact(r *web.Request) *web.Response {
	revision, err := forms.Current(r)
	if err != nil {
		return failure(err)
	}
	if revision.Version == 0 {
		return web.Abort(http.StatusNotFound)
	}
	header, err := site.GetMenuByLocation(r, "header")
	if err != nil {
		return failure(err)
	}
	footer, err := site.GetMenuByLocation(r, "footer")
	if err != nil {
		return failure(err)
	}
	return inertia.Render("public/contact", inertia.Props{
		"revision": revision, "headerMenu": header, "footerMenu": footer,
		"canonicalUrl": strings.TrimRight(config.From(r).App.URL, "/") + "/contact",
	}).WithHeader("Cache-Control", "no-store")
}

type inboxQuery struct {
	Page int `json:"page"`
}

func (q *inboxQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Page, rule.Min(1), rule.Max(1000000)))
}

func Inbox(r *web.Request) *web.Response {
	query, err := r.Query[inboxQuery]()
	if err != nil {
		return web.Fail(err)
	}
	page := max(1, query.Page)
	revision, err := forms.Current(r)
	if err != nil {
		return failure(err)
	}
	rows, more, err := forms.Inbox(r, page)
	if err != nil {
		return failure(err)
	}
	inertia.EncryptHistory(r)
	return inertia.Render("forms/contact", inertia.Props{"revision": revision, "inquiries": rows, "page": page, "hasMore": more})
}
