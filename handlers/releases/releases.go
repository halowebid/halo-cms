package releases

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	relactions "github.com/halowebid/halo-cms/actions/releases"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type releaseForm struct {
	Name               string `json:"name"`
	Mode               string `json:"mode"`
	ScheduledAt        string `json:"scheduledAt"`
	Timezone           string `json:"timezone"`
	GroupNotifications bool   `json:"groupNotifications"`
}

func (f *releaseForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Mode, rule.In("", "all_required", "allow_partial")),
		rule.Field(&f.ScheduledAt, rule.Max(64)),
		rule.Field(&f.Timezone, rule.Max(64)),
	)
}

type addItemsForm struct {
	ItemsJSON         string `json:"itemsJson"`
	TypeID            string `json:"typeId"`
	DocumentID        string `json:"documentId"`
	Locale            string `json:"locale"`
	Action            string `json:"action"`
	UnpublishMode     string `json:"unpublishMode"`
	SchemaRevision    string `json:"schemaRevision"`
	ExpectedDraft     string `json:"expectedDraft"`
	ExpectedPublished string `json:"expectedPublished"`
	ReturnTo          string `json:"returnTo"`
}

func (f *addItemsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ItemsJSON, rule.Max(262144)),
		rule.Field(&f.TypeID, rule.Max(64)),
		rule.Field(&f.DocumentID, rule.Max(64)),
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.Action, rule.In("", "publish", "unpublish")),
		rule.Field(&f.UnpublishMode, rule.In("", "keep_draft", "replace_with_published")),
		rule.Field(&f.SchemaRevision, rule.Max(64)),
		rule.Field(&f.ExpectedDraft, rule.Max(64)),
		rule.Field(&f.ExpectedPublished, rule.Max(64)),
		rule.Field(&f.ReturnTo, rule.Max(255)),
	)
}

type updateItemForm struct {
	Action        string `json:"action"`
	UnpublishMode string `json:"unpublishMode"`
}

func (f *updateItemForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Action, rule.Required, rule.In("publish", "unpublish")),
		rule.Field(&f.UnpublishMode, rule.In("", "keep_draft", "replace_with_published")),
	)
}

func Index(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	list, err := relactions.List(r, scope)
	if err != nil {
		return failure(err)
	}
	return inertia.Render("releases/index", inertia.Props{
		"releases":   list,
		"canPublish": scope.CanPublishContent || scope.FullAdmin,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[releaseForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := relactions.Create(r, scope, relactions.ReleaseInput{
		Name:               form.Name,
		Mode:               form.Mode,
		ScheduledAt:        form.ScheduledAt,
		Timezone:           form.Timezone,
		GroupNotifications: form.GroupNotifications,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/releases").WithStatus(http.StatusSeeOther)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[releaseForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := relactions.Update(r, scope, r.PathValue("release"), relactions.ReleaseInput{
		Name:               form.Name,
		Mode:               form.Mode,
		ScheduledAt:        form.ScheduledAt,
		Timezone:           form.Timezone,
		GroupNotifications: form.GroupNotifications,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/releases").WithStatus(http.StatusSeeOther)
}

func Destroy(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := relactions.Delete(r, scope, r.PathValue("release")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/releases").WithStatus(http.StatusSeeOther)
}

func StoreItems(r *web.Request) *web.Response {
	form, err := r.Validate[addItemsForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	var items []relactions.ItemInput
	if form.ItemsJSON != "" {
		if err := json.Unmarshal([]byte(form.ItemsJSON), &items); err != nil {
			return web.Invalid("itemsJson", "Submit a valid JSON array of release items.")
		}
	} else if form.TypeID != "" && form.DocumentID != "" {
		items = []relactions.ItemInput{{
			TypeID:            form.TypeID,
			DocumentID:        form.DocumentID,
			Locale:            form.Locale,
			Action:            form.Action,
			UnpublishMode:     form.UnpublishMode,
			SchemaRevision:    form.SchemaRevision,
			ExpectedDraft:     form.ExpectedDraft,
			ExpectedPublished: form.ExpectedPublished,
		}}
	}
	result, err := relactions.AddItems(r, scope, r.PathValue("release"), items)
	if err != nil {
		return failure(err)
	}
	if r.IsJSON() {
		return web.JSON(result).WithHeader("Cache-Control", "no-store")
	}
	r.Session().Flash("status", fmt.Sprintf("Added %d item(s) to release (%d duplicate skipped).", result.AddedCount, result.DuplicateCount))
	dest := "/dashboard/releases"
	if len(form.ReturnTo) > 0 && form.ReturnTo[0] == '/' && (len(form.ReturnTo) == 1 || form.ReturnTo[1] != '/') {
		dest = form.ReturnTo
	}
	return web.Redirect(dest).WithStatus(http.StatusSeeOther)
}

func UpdateItem(r *web.Request) *web.Response {
	form, err := r.Validate[updateItemForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := relactions.UpdateItem(r, scope, r.PathValue("release"), r.PathValue("item"), form.Action, form.UnpublishMode); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/releases").WithStatus(http.StatusSeeOther)
}

func DestroyItem(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := relactions.RemoveItem(r, scope, r.PathValue("release"), r.PathValue("item")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/releases").WithStatus(http.StatusSeeOther)
}

func Execute(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	rel, err := relactions.Execute(r, scope, r.PathValue("release"), nil)
	if err != nil {
		return failure(err)
	}
	if r.IsJSON() {
		return web.JSON(rel).WithHeader("Cache-Control", "no-store")
	}
	r.Session().Flash("status", fmt.Sprintf("Release %q finished with status %s.", rel.Name, rel.Status))
	return web.Redirect("/dashboard/releases").WithStatus(http.StatusSeeOther)
}

type retrySkippedForm struct {
	RefreshExpected bool `json:"refreshExpected"`
}

func (f *retrySkippedForm) Rules() validation.Rules {
	return validation.For(f)
}

func RetrySkipped(r *web.Request) *web.Response {
	form, err := r.Validate[retrySkippedForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	rel, err := relactions.RetrySkipped(r, scope, r.PathValue("release"), form.RefreshExpected, nil)
	if err != nil {
		return failure(err)
	}
	if r.IsJSON() {
		return web.JSON(rel).WithHeader("Cache-Control", "no-store")
	}
	r.Session().Flash("status", fmt.Sprintf("Retried skipped items for %q (status: %s).", rel.Name, rel.Status))
	return web.Redirect("/dashboard/releases").WithStatus(http.StatusSeeOther)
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
	if errors.Is(err, models.ErrConflict) || errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
