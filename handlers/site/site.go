package site

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/halowebid/halo-cms/actions/entries"
	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type menuForm struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Location  string `json:"location"`
	ItemsJSON string `json:"itemsJson"`
}

func (f *menuForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Max(64)),
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Location, rule.In("header", "footer", "custom")),
		rule.Field(&f.ItemsJSON, rule.Max(32768)),
	)
}

type redirectForm struct {
	SourcePath string `json:"sourcePath"`
	TargetURL  string `json:"targetUrl"`
	StatusCode int    `json:"statusCode"`
	Notes      string `json:"notes"`
}

func (f *redirectForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SourcePath, rule.Required, rule.Max(255)),
		rule.Field(&f.TargetURL, rule.When(f.StatusCode != http.StatusGone, rule.Required), rule.Max(512)),
		rule.Field(&f.Notes, rule.Max(500)),
	)
}

type toggleRedirectForm struct {
	Enabled bool `json:"enabled"`
}

func (f *toggleRedirectForm) Rules() validation.Rules {
	return validation.For(f)
}

type publicQuery struct {
	Locale string `json:"locale"`
}

func (f *publicQuery) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Locale, rule.Max(64)))
}

func MenusIndex(r *web.Request) *web.Response {
	menus, err := siteactions.ListMenus(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("menus/index", inertia.Props{"menus": menus})
}

func SaveMenu(r *web.Request) *web.Response {
	form, err := r.Validate[menuForm]()
	if err != nil {
		return web.Fail(err)
	}
	var items []models.MenuItem
	if strings.TrimSpace(form.ItemsJSON) != "" {
		if err := json.Unmarshal([]byte(form.ItemsJSON), &items); err != nil {
			return web.Invalid("itemsJson", "Menu items must be valid JSON.")
		}
	}
	if _, err := siteactions.SaveMenu(r, siteactions.SaveMenuInput{
		Key:      form.Key,
		Name:     form.Name,
		Location: form.Location,
		Items:    items,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/menus").WithStatus(http.StatusSeeOther)
}

func DestroyMenu(r *web.Request) *web.Response {
	if err := siteactions.DeleteMenu(r, r.PathValue("menu")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/menus").WithStatus(http.StatusSeeOther)
}

func RedirectsIndex(r *web.Request) *web.Response {
	redirects, err := siteactions.ListRedirects(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("redirects/index", inertia.Props{"redirects": redirects})
}

func StoreRedirect(r *web.Request) *web.Response {
	form, err := r.Validate[redirectForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := siteactions.CreateRedirect(r, siteactions.CreateRedirectInput{
		SourcePath: form.SourcePath,
		TargetURL:  form.TargetURL,
		StatusCode: form.StatusCode,
		Notes:      form.Notes,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/redirects").WithStatus(http.StatusSeeOther)
}

func UpdateRedirect(r *web.Request) *web.Response {
	form, err := r.Validate[toggleRedirectForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := siteactions.ToggleRedirect(r, r.PathValue("redirect"), form.Enabled); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/redirects").WithStatus(http.StatusSeeOther)
}

func DestroyRedirect(r *web.Request) *web.Response {
	if err := siteactions.DeleteRedirect(r, r.PathValue("redirect")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/redirects").WithStatus(http.StatusSeeOther)
}

func PublicCollection(r *web.Request) *web.Response {
	query, err := r.Query[publicQuery]()
	if err != nil {
		return web.Fail(err)
	}
	typeKey := r.PathValue("type")
	pt, items, err := entries.ListPublishedByType(r, typeKey, query.Locale)
	if err != nil {
		return failure(err)
	}
	headerMenu, _ := siteactions.PublishedMenu(r, "header", query.Locale)
	footerMenu, _ := siteactions.PublishedMenu(r, "footer", query.Locale)
	base := strings.TrimRight(config.From(r).App.URL, "/")
	alternates, err := siteactions.PublishedAlternates(r, pt, "", base)
	if err != nil {
		return failure(err)
	}
	return inertia.Render("public/collection", inertia.Props{
		"postType":     pt,
		"items":        items,
		"headerMenu":   headerMenu,
		"footerMenu":   footerMenu,
		"canonicalUrl": base + siteactions.LocalizedPath("/content/"+url.PathEscape(pt.Key), query.Locale, pt.DefaultLocale),
		"alternates":   alternates,
		"locale":       query.Locale,
	})
}

func PublicEntry(r *web.Request) *web.Response {
	query, err := r.Query[publicQuery]()
	if err != nil {
		return web.Fail(err)
	}
	typeKey := r.PathValue("type")
	slug := r.PathValue("slug")
	doc, err := entries.GetPublishedBySlug(r, typeKey, slug, query.Locale)
	if errors.Is(err, models.ErrNotFound) {
		return Fallback(r)
	}
	if err != nil {
		return failure(err)
	}
	headerMenu, _ := siteactions.PublishedMenu(r, "header", query.Locale)
	footerMenu, _ := siteactions.PublishedMenu(r, "footer", query.Locale)
	base := strings.TrimRight(config.From(r).App.URL, "/")
	pt, _, err := entries.ListPublishedByType(r, typeKey, doc.Locale)
	if err != nil {
		return failure(err)
	}
	alternates, err := siteactions.PublishedAlternates(r, pt, doc.DocumentID, base)
	if err != nil {
		return failure(err)
	}
	return inertia.Render("public/entry", inertia.Props{
		"document":     doc,
		"headerMenu":   headerMenu,
		"footerMenu":   footerMenu,
		"canonicalUrl": base + siteactions.LocalizedPath("/content/"+url.PathEscape(doc.TypeKey)+"/"+url.PathEscape(doc.Slug), doc.Locale, pt.DefaultLocale),
		"alternates":   alternates,
	})
}

func Fallback(r *web.Request) *web.Response {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if target, status, ok, err := siteactions.MatchRedirect(r, r.URL.Path); err == nil && ok {
			if status == http.StatusGone {
				return web.Abort(http.StatusGone)
			}
			return web.Redirect(target).WithStatus(status)
		}
	}
	return web.Abort(http.StatusNotFound)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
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
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
