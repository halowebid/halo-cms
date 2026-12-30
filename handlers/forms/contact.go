package forms

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/forms"
	"github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type labels forms.Publication

func (f *labels) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Attachments, rule.In("png", "off")),
		rule.Field(&f.WordPressPreview, rule.Max(8192)),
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
	revision, err := forms.Publish(r, forms.Publication(f))
	if errors.Is(err, forms.ErrUnsupportedForm) {
		return web.Invalid("wordpressPreview", err.Error())
	}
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
		rule.Field(&f.Attachment, rule.Max(174764)),
		rule.Field(&f.Version, rule.Required, rule.Min(1)),
		rule.Field(&f.Key, rule.Required, rule.Regex(`^[a-f0-9]{32}$`)),
		rule.Field(&f.Email, rule.When(f.Email != "", rule.Email), rule.Max(254)),
		rule.Field(&f.Message, rule.Max(4000)),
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
		case "version", "key", "email", "message", "attachment":
		default:
			return web.Abort(http.StatusUnprocessableEntity)
		}
	}
	f, err := r.Validate[inquiry]()
	if err != nil {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	_, f.EmailProvided = fields["email"]
	if err := forms.Submit(r, forms.Inquiry(f)); err != nil {
		if errors.Is(err, forms.ErrInvalidAnswers) {
			return web.Abort(http.StatusUnprocessableEntity)
		}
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

type reviewInput struct {
	Status string `json:"status"`
}

func (f *reviewInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, rule.Required, rule.In("new", "assigned", "resolved", "spam", "in_trash")))
}

func UpdateStatus(r *web.Request) *web.Response {
	input, err := r.Validate[reviewInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := forms.SetStatus(r, forms.Review{ID: r.PathValue("inquiry"), Status: input.Status}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/forms/contact").WithStatus(http.StatusSeeOther)
}

type expiryInput struct {
	Confirm string `json:"confirm"`
}

func (f *expiryInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Confirm, rule.Required, rule.In("delete")))
}

func Expire(r *web.Request) *web.Response {
	if _, err := r.Validate[expiryInput](); err != nil {
		return web.Fail(err)
	}
	if err := forms.Expire(r, r.PathValue("inquiry")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/forms/contact").WithStatus(http.StatusSeeOther)
}

func Export(r *web.Request) *web.Response {
	row, err := forms.Export(r, forms.ExportRequest{ID: r.PathValue("inquiry"), Actor: accounts.Actor(r)})
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return failure(err)
	}
	return web.JSON(row).WithHeader("Content-Disposition", `attachment; filename="contact-inquiry.json"`)
}

func Download(r *web.Request) *web.Response {
	data, err := forms.Attachment(r, r.PathValue("inquiry"))
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return failure(err)
	}
	return web.Attachment("inquiry.png", bytes.NewReader(data)).WithHeader("Content-Type", "image/png").WithHeader("X-Content-Type-Options", "nosniff")
}
