package taxonomies

import (
	"net/http"
	"strconv"
	"strings"

	siteactions "github.com/halowebid/halo-cms/actions/site"
	taxonomyactions "github.com/halowebid/halo-cms/actions/taxonomies"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type assignmentForm struct {
	Locale        string    `json:"locale"`
	RevisionID    string    `json:"revisionId"`
	TermIDs       *[]string `json:"termIds"`
	PrimaryTermID string    `json:"primaryTermId"`
}

func (f *assignmentForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.RevisionID, rule.Required, rule.Max(21)), rule.Field(&f.Locale, rule.Max(64)), rule.Field(&f.PrimaryTermID, rule.Max(21)))
}

func UpdateAssignments(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if !scope.CanPublishContent {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[assignmentForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !r.IsJSON() || !rules.ContentFields(r, "locale", "revisionId", "termIds", "primaryTermId") || form.TermIDs == nil {
		return web.Invalid("form", "Submit the ordered term list and published revision.")
	}
	err = taxonomyactions.AssignTerms(r, scope, r.PathValue("type"), r.PathValue("document"), taxonomyactions.AssignmentInput{Locale: form.Locale, RevisionID: form.RevisionID, TermIDs: *form.TermIDs, PrimaryTermID: form.PrimaryTermID})
	if err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/content/" + r.PathValue("type") + "/" + r.PathValue("document") + "/edit").WithStatus(http.StatusSeeOther)
}

type archiveQuery struct {
	Locale string `json:"locale"`
	Page   string `json:"page"`
}

func PublicArchive(r *web.Request) *web.Response {
	query, err := r.Query[archiveQuery]()
	if err != nil {
		return web.Fail(err)
	}
	page := 1
	if query.Page != "" {
		page, err = strconv.Atoi(query.Page)
		if err != nil || page < 1 || page > 100000 {
			return web.Abort(http.StatusBadRequest)
		}
	}
	archive, err := taxonomyactions.PublicArchive(r, r.PathValue("vocabulary"), r.PathValue("term"), query.Locale, page)
	if err != nil {
		return failure(err)
	}
	header, _ := siteactions.PublishedMenu(r, "header", query.Locale)
	footer, _ := siteactions.PublishedMenu(r, "footer", query.Locale)
	return inertia.Render("public/archive", inertia.Props{"term": archive.Term, "items": archive.Items, "count": archive.Count, "page": archive.Page, "hasMore": archive.HasMore, "locale": query.Locale, "headerMenu": header, "footerMenu": footer, "canonicalUrl": strings.TrimRight(config.From(r).App.URL, "/") + r.URL.Path})
}
