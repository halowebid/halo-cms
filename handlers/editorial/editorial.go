package editorial

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	edactions "github.com/halowebid/halo-cms/actions/editorial"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/portability"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/rules"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type reviewStageForm struct {
	Stage  string `json:"stage"`
	Note   string `json:"note"`
	Locale string `json:"locale"`
}

func (f *reviewStageForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Stage, rule.Required, rule.Max(64)),
		rule.Field(&f.Note, rule.Max(1000)),
		rule.Field(&f.Locale, rule.Max(64)),
	)
}

type assigneeForm struct {
	Assignee string `json:"assignee"`
	Locale   string `json:"locale"`
}

func (f *assigneeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Assignee, rule.Max(128)),
		rule.Field(&f.Locale, rule.Max(64)),
	)
}

type commentForm struct {
	Body   string `json:"body"`
	Locale string `json:"locale"`
}

func (f *commentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Max(2000)),
		rule.Field(&f.Locale, rule.Max(64)),
	)
}

type resolveCommentForm struct {
	Resolved bool   `json:"resolved"`
	Locale   string `json:"locale"`
}

func (f *resolveCommentForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Locale, rule.Max(64)))
}

type compareQuery struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

func (f *compareQuery) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Left, rule.Required, rule.Max(64)),
		rule.Field(&f.Right, rule.Required, rule.Max(64)),
	)
}

func UpdateReview(r *web.Request) *web.Response {
	form, err := r.Validate[reviewStageForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	entry, err := entries.Get(r, scope, typeID, docID, form.Locale)
	if err != nil {
		return failure(err)
	}
	if _, err := edactions.SetReviewStageForType(r, scope, typeID, docID, entry.Locale, form.Stage, form.Note); err != nil {
		return failure(err)
	}
	return redirectToEdit(typeID, docID, form.Locale)
}

func AssignReviewer(r *web.Request) *web.Response {
	form, err := r.Validate[assigneeForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	entry, err := entries.Get(r, scope, typeID, docID, form.Locale)
	if err != nil {
		return failure(err)
	}
	if _, err := edactions.AssignReviewer(r, scope, typeID, docID, entry.Locale, form.Assignee); err != nil {
		return failure(err)
	}
	return redirectToEdit(typeID, docID, form.Locale)
}

func StoreComment(r *web.Request) *web.Response {
	form, err := r.Validate[commentForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	entry, err := entries.Get(r, scope, typeID, docID, form.Locale)
	if err != nil {
		return failure(err)
	}
	if _, err := edactions.AddComment(r, docID, entry.Locale, accounts.Actor(r), form.Body); err != nil {
		return failure(err)
	}
	return redirectToEdit(typeID, docID, form.Locale)
}

func ResolveComment(r *web.Request) *web.Response {
	form, err := r.Validate[resolveCommentForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	if _, err := entries.Get(r, scope, typeID, docID, form.Locale); err != nil {
		return failure(err)
	}
	if err := edactions.ToggleCommentResolved(r, docID, r.PathValue("comment"), form.Resolved); err != nil {
		return failure(err)
	}
	return redirectToEdit(typeID, docID, form.Locale)
}

func CompareRevisions(r *web.Request) *web.Response {
	query, err := r.Query[compareQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	typeID := r.PathValue("type")
	docID := r.PathValue("document")
	if _, err := entries.Get(r, scope, typeID, docID, ""); err != nil {
		return failure(err)
	}
	diff, err := edactions.CompareRevisions(r, typeID, docID, query.Left, query.Right)
	if err != nil {
		return failure(err)
	}
	return web.JSON(diff)
}

type backupPreviewForm struct {
	BundleJSON string `json:"bundleJson"`
}

func (f *backupPreviewForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.BundleJSON, rule.Required, rule.Max(8<<20)))
}

func PreviewBackup(r *web.Request) *web.Response {
	form, err := r.Validate[backupPreviewForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !rules.ContentFields(r, "bundleJson") {
		return web.Invalid("bundleJson", "Submit one export file.")
	}
	preview, err := edactions.PreviewBackup(r, []byte(form.BundleJSON))
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("bundleJson", "Select a valid version 1.0 export with a media manifest.")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(preview).WithHeader("Cache-Control", "no-store")
}

func ExportBackup(r *web.Request) *web.Response {
	bundle, err := edactions.BuildBackupBundle(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(bundle).
		WithHeader("Cache-Control", "no-store").
		WithHeader("Content-Disposition", "attachment; filename=\"halo-cms-backup.json\"")
}

type restoreBackupForm struct {
	BundleJSON     string `json:"bundleJson"`
	StagesCSV      string `json:"stagesCsv"`
	ConfirmReplace bool   `json:"confirmReplace"`
}

func (f *restoreBackupForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.BundleJSON, rule.Required, rule.Max(8<<20)),
		rule.Field(&f.StagesCSV, rule.Max(255)),
	)
}

func RestoreBackup(r *web.Request) *web.Response {
	form, err := r.Validate[restoreBackupForm]()
	if err != nil {
		return web.Fail(err)
	}
	var bundle portability.ScopedBundle
	if err := json.Unmarshal([]byte(form.BundleJSON), &bundle); err != nil {
		return web.Invalid("bundleJson", "Submit a valid version 1.0 portable backup JSON.")
	}
	var stages []string
	if strings.TrimSpace(form.StagesCSV) != "" {
		for _, part := range strings.Split(form.StagesCSV, ",") {
			if s := strings.TrimSpace(part); s != "" {
				stages = append(stages, s)
			}
		}
	}
	res, err := portability.ApplyRestore(r, bundle, portability.RestoreOptions{
		ConfirmReplace: form.ConfirmReplace,
		Stages:         stages,
	}, accounts.Actor(r))
	if err != nil {
		var ve *models.ValidationError
		if errors.As(err, &ve) {
			return failure(err)
		}
		if errors.Is(err, models.ErrInvalid) {
			return web.Invalid("bundleJson", err.Error())
		}
		return failure(err)
	}
	if r.Header.Get("X-Inertia") == "true" {
		return web.Redirect("/dashboard/integrations").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(res).WithHeader("Cache-Control", "no-store")
}

func redirectToEdit(typeID, docID, locale string) *web.Response {
	path := "/dashboard/content/" + typeID + "/" + docID + "/edit"
	if locale != "" {
		path += "?locale=" + locale
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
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
	return web.Fail(err)
}
