package wpmigrations

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	wpactions "github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type createSiteInput struct {
	Name       string      `json:"name"`
	File       *web.Upload `json:"file"`
	SourceText string      `json:"sourceText"`
}

func (f *createSiteInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.SourceText, rule.Max(2097152)),
	)
}

type mappingInput struct {
	MappingJSON string `json:"mappingJson"`
}

func (f *mappingInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MappingJSON, rule.Required, rule.Max(262144)),
	)
}

func Index(r *web.Request) *web.Response {
	sites, err := wpactions.ListSites(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("migrations/index", inertia.Props{
		"sites": sites,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[createSiteInput]()
	if err != nil {
		return web.Fail(err)
	}
	var raw []byte
	if form.File != nil {
		f, err := form.File.Open()
		if err != nil {
			return web.Fail(err)
		}
		defer f.Close()
		raw, err = io.ReadAll(io.LimitReader(f, wpactions.MaxSourceBytes+1))
		if err != nil {
			return web.Fail(err)
		}
	} else if strings.TrimSpace(form.SourceText) != "" {
		raw = []byte(form.SourceText)
	} else {
		return web.Invalid("form", "Upload a WordPress WXR XML/JSON file or paste snapshot content.")
	}
	site, err := wpactions.CreateSite(r, form.Name, accounts.Actor(r), raw)
	if err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/migrations/wordpress/" + site.ID).WithStatus(http.StatusSeeOther)
}

func Show(r *web.Request) *web.Response {
	detail, err := wpactions.GetSiteDetail(r, r.PathValue("site"))
	if err != nil {
		return failure(err)
	}
	reconciliation, err := wpactions.ReconcileSite(r, r.PathValue("site"))
	if err != nil {
		return failure(err)
	}
	allTypes, err := posttypes.List(r)
	if err != nil {
		return web.Fail(err)
	}
	activeTypes := make([]models.PostType, 0, len(allTypes))
	for _, pt := range allTypes {
		if pt.ActiveID != "" {
			full, err := posttypes.Get(r, pt.ID, true)
			if err != nil {
				return web.Fail(err)
			}
			activeTypes = append(activeTypes, full)
		}
	}
	return inertia.Render("migrations/show", inertia.Props{
		"detail":         detail,
		"postTypes":      activeTypes,
		"reconciliation": reconciliation,
	})
}

func UpdateMapping(r *web.Request) *web.Response {
	form, err := r.Validate[mappingInput]()
	if err != nil {
		return web.Fail(err)
	}
	var mapping wpactions.MigrationMapping
	if err := json.Unmarshal([]byte(form.MappingJSON), &mapping); err != nil {
		return web.Invalid("form", "Migration mapping JSON is invalid.")
	}
	siteID := r.PathValue("site")
	if err := wpactions.SaveMapping(r, siteID, mapping); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/migrations/wordpress/" + siteID).WithStatus(http.StatusSeeOther)
}

func Preview(r *web.Request) *web.Response {
	siteID := r.PathValue("site")
	if _, err := wpactions.RunDryPreview(r, siteID, accounts.Actor(r)); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/migrations/wordpress/" + siteID).WithStatus(http.StatusSeeOther)
}

type approvalInput struct {
	PlanID    string `json:"planId"`
	Operation string `json:"operation"`
}

func (f *approvalInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.PlanID, rule.Required, rule.Max(64)), rule.Field(&f.Operation, rule.In("batch", "cancel")))
}

func Run(r *web.Request) *web.Response {
	form, err := r.Validate[approvalInput]()
	if err != nil {
		return web.Fail(err)
	}
	siteID := r.PathValue("site")
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := wpactions.ExecuteMigration(r, scope, wpactions.ImportRequest{SiteID: siteID, PlanID: form.PlanID, Operation: form.Operation}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/migrations/wordpress/" + siteID).WithStatus(http.StatusSeeOther)
}

type syncSourceInput struct {
	File       *web.Upload `json:"file"`
	SourceText string      `json:"sourceText"`
}

func (f *syncSourceInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SourceText, rule.Max(2097152)),
	)
}

func Sync(r *web.Request) *web.Response {
	form, err := r.Validate[syncSourceInput]()
	if err != nil {
		return web.Fail(err)
	}
	var raw []byte
	if form.File != nil {
		f, err := form.File.Open()
		if err != nil {
			return web.Fail(err)
		}
		defer f.Close()
		raw, err = io.ReadAll(io.LimitReader(f, wpactions.MaxSourceBytes+1))
		if err != nil {
			return web.Fail(err)
		}
	} else if strings.TrimSpace(form.SourceText) != "" {
		raw = []byte(form.SourceText)
	} else {
		return web.Invalid("form", "Upload or paste an updated WordPress snapshot to sync.")
	}
	siteID := r.PathValue("site")
	if _, err := wpactions.SyncSnapshot(r, siteID, raw); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/migrations/wordpress/" + siteID).WithStatus(http.StatusSeeOther)
}

func GenerateRedirects(r *web.Request) *web.Response {
	siteID := r.PathValue("site")
	if _, err := wpactions.GenerateLegacyRedirects(r, siteID); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/migrations/wordpress/" + siteID).WithStatus(http.StatusSeeOther)
}

func ReconciliationJSON(r *web.Request) *web.Response {
	report, err := wpactions.ReconcileSite(r, r.PathValue("site"))
	if err != nil {
		return failure(err)
	}
	return web.JSON(report).WithHeader("Content-Disposition", "attachment; filename=\"reconciliation-"+report.SiteID+".json\"")
}

func ReportCSV(r *web.Request) *web.Response {
	detail, err := wpactions.GetSiteDetail(r, r.PathValue("site"))
	if err != nil {
		return failure(err)
	}
	var report wpactions.MigrationReport
	if detail.LastReport != nil {
		report = *detail.LastReport
	}
	raw, err := wpactions.ExportReportCSV(report)
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(string(raw)).
		WithHeader("Content-Type", "text/csv; charset=utf-8").
		WithHeader("Content-Disposition", "attachment; filename=\"migration-report-"+detail.Site.ID+".csv\"")
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
