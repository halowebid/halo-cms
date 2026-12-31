package tasks

import (
	"errors"
	"net/http"

	taskactions "github.com/halowebid/halo-cms/actions/tasks"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type taskForm struct {
	Name     string `json:"name"`
	TaskKind string `json:"taskKind"`
	CronExpr string `json:"cronExpr"`
	Timezone string `json:"timezone"`
	StartsAt string `json:"startsAt"`
	EndsAt   string `json:"endsAt"`
	Enabled  bool   `json:"enabled"`
}

func (f *taskForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.TaskKind, rule.Required, rule.Max(64)),
		rule.Field(&f.CronExpr, rule.Required, rule.Max(64)),
		rule.Field(&f.Timezone, rule.Max(64)),
		rule.Field(&f.StartsAt, rule.Max(64)),
		rule.Field(&f.EndsAt, rule.Max(64)),
	)
}

func Index(r *web.Request) *web.Response {
	items, err := taskactions.List(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"tasks": items}).WithHeader("Cache-Control", "no-store")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[taskForm]()
	if err != nil {
		return web.Fail(err)
	}
	task, err := taskactions.Create(r, taskactions.Input{
		Name:     form.Name,
		TaskKind: form.TaskKind,
		CronExpr: form.CronExpr,
		Timezone: form.Timezone,
		StartsAt: form.StartsAt,
		EndsAt:   form.EndsAt,
		Enabled:  form.Enabled,
		Creator:  accounts.Actor(r),
	})
	if err != nil {
		return failure(err)
	}
	return web.JSON(task).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[taskForm]()
	if err != nil {
		return web.Fail(err)
	}
	task, err := taskactions.Update(r, r.PathValue("task"), taskactions.Input{
		Name:     form.Name,
		TaskKind: form.TaskKind,
		CronExpr: form.CronExpr,
		Timezone: form.Timezone,
		StartsAt: form.StartsAt,
		EndsAt:   form.EndsAt,
		Enabled:  form.Enabled,
	})
	if err != nil {
		return failure(err)
	}
	return web.JSON(task).WithHeader("Cache-Control", "no-store")
}

func Destroy(r *web.Request) *web.Response {
	if err := taskactions.Delete(r, r.PathValue("task")); err != nil {
		return failure(err)
	}
	return web.NoContent().WithHeader("Cache-Control", "no-store")
}

func RunDue(r *web.Request) *web.Response {
	count, err := taskactions.RunDue(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"executed": count}).WithHeader("Cache-Control", "no-store")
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
	return web.Fail(err)
}
