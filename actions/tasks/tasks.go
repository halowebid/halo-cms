package tasks

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var allowedTaskKinds = []string{"audit.prune", "webhook.ping", "cache.warm"}

type taskRow struct {
	ID         string     `db:"id"`
	Name       string     `db:"name"`
	TaskKind   string     `db:"task_kind"`
	CronExpr   string     `db:"cron_expr"`
	Timezone   string     `db:"timezone"`
	StartsAt   *time.Time `db:"starts_at"`
	EndsAt     *time.Time `db:"ends_at"`
	Enabled    bool       `db:"enabled"`
	LastRunAt  *time.Time `db:"last_run_at"`
	LastStatus string     `db:"last_status"`
	LastError  string     `db:"last_error"`
	RunCount   int        `db:"run_count"`
	Creator    string     `db:"creator"`
	UpdatedAt  time.Time  `db:"updated_at"`
}

type Input struct {
	Name     string
	TaskKind string
	CronExpr string
	Timezone string
	StartsAt string
	EndsAt   string
	Enabled  bool
	Creator  string
}

func toModel(r taskRow) models.ScheduledTask {
	t := models.ScheduledTask{
		ID:         r.ID,
		Category:   "operational_task",
		Name:       r.Name,
		TaskKind:   r.TaskKind,
		CronExpr:   r.CronExpr,
		Timezone:   r.Timezone,
		Enabled:    r.Enabled,
		LastStatus: r.LastStatus,
		LastError:  r.LastError,
		RunCount:   r.RunCount,
		Creator:    r.Creator,
		UpdatedAt:  r.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if r.StartsAt != nil {
		t.StartsAt = r.StartsAt.UTC().Format(time.RFC3339)
	}
	if r.EndsAt != nil {
		t.EndsAt = r.EndsAt.UTC().Format(time.RFC3339)
	}
	if r.LastRunAt != nil {
		t.LastRunAt = r.LastRunAt.UTC().Format(time.RFC3339)
	}
	return t
}

func ValidateCronExpr(expr string) error {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return fmt.Errorf("cron expression must have 5 fields (minute hour dom month dow)")
	}
	bounds := [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 6}}
	for i, part := range fields {
		if err := validateCronField(part, bounds[i][0], bounds[i][1]); err != nil {
			return fmt.Errorf("field %d: %w", i+1, err)
		}
	}
	return nil
}

func validateCronField(field string, minVal, maxVal int) error {
	for _, token := range strings.Split(field, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			return fmt.Errorf("empty cron segment")
		}
		base := token
		step := 1
		if strings.Contains(token, "/") {
			parts := strings.Split(token, "/")
			if len(parts) != 2 {
				return fmt.Errorf("invalid step %q", token)
			}
			base = parts[0]
			n, err := strconv.Atoi(parts[1])
			if err != nil || n < 1 || n > maxVal {
				return fmt.Errorf("invalid step value %q", parts[1])
			}
			step = n
		}
		_ = step
		if base == "*" {
			continue
		}
		if strings.Contains(base, "-") {
			parts := strings.Split(base, "-")
			if len(parts) != 2 {
				return fmt.Errorf("invalid range %q", base)
			}
			a, err1 := strconv.Atoi(parts[0])
			b, err2 := strconv.Atoi(parts[1])
			if err1 != nil || err2 != nil || a < minVal || b > maxVal || a > b {
				return fmt.Errorf("range %q out of bounds (%d-%d)", base, minVal, maxVal)
			}
			continue
		}
		v, err := strconv.Atoi(base)
		if err != nil || v < minVal || v > maxVal {
			return fmt.Errorf("value %q out of bounds (%d-%d)", base, minVal, maxVal)
		}
	}
	return nil
}

func MatchesCron(expr string, local time.Time) bool {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return false
	}
	vals := [5]int{local.Minute(), local.Hour(), local.Day(), int(local.Month()), int(local.Weekday())}
	bounds := [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 6}}
	for i := 0; i < 5; i++ {
		if !matchCronField(fields[i], vals[i], bounds[i][0], bounds[i][1]) {
			return false
		}
	}
	return true
}

func matchCronField(field string, val, minVal, maxVal int) bool {
	for _, token := range strings.Split(field, ",") {
		base := strings.TrimSpace(token)
		step := 1
		if strings.Contains(base, "/") {
			parts := strings.Split(base, "/")
			base = parts[0]
			step, _ = strconv.Atoi(parts[1])
			if step < 1 {
				return false
			}
		}
		if base == "*" {
			if (val-minVal)%step == 0 {
				return true
			}
			continue
		}
		if strings.Contains(base, "-") {
			parts := strings.Split(base, "-")
			a, _ := strconv.Atoi(parts[0])
			b, _ := strconv.Atoi(parts[1])
			if val >= a && val <= b && (val-a)%step == 0 {
				return true
			}
			continue
		}
		v, err := strconv.Atoi(base)
		if err == nil && val == v {
			return true
		}
	}
	return false
}

func validateInput(in Input) (time.Location, *time.Time, *time.Time, error) {
	fields := models.FieldErrors{}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		fields.Add("name", "Task name is required (max 120 characters).")
	}
	if !slices.Contains(allowedTaskKinds, strings.TrimSpace(in.TaskKind)) {
		fields.Add("taskKind", "Task kind must be audit.prune, webhook.ping, or cache.warm.")
	}
	if err := ValidateCronExpr(in.CronExpr); err != nil {
		fields.Add("cronExpr", err.Error())
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		fields.Add("timezone", "Provide a valid IANA timezone (for example, UTC or Asia/Jakarta).")
	}
	var startsAt, endsAt *time.Time
	if s := strings.TrimSpace(in.StartsAt); s != "" {
		parsed, parseErr := time.Parse(time.RFC3339, s)
		if parseErr != nil {
			fields.Add("startsAt", "Start bound must use RFC3339 format.")
		} else {
			u := parsed.UTC()
			startsAt = &u
		}
	}
	if e := strings.TrimSpace(in.EndsAt); e != "" {
		parsed, parseErr := time.Parse(time.RFC3339, e)
		if parseErr != nil {
			fields.Add("endsAt", "End bound must use RFC3339 format.")
		} else {
			u := parsed.UTC()
			endsAt = &u
		}
	}
	if startsAt != nil && endsAt != nil && !endsAt.After(*startsAt) {
		fields.Add("endsAt", "End bound must be after start bound.")
	}
	if len(fields) > 0 {
		return time.Location{}, nil, nil, &models.ValidationError{
			Message: "Fix the scheduled task fields and try again.",
			Fields:  fields,
		}
	}
	return *loc, startsAt, endsAt, nil
}

func List(ctx context.Context) ([]models.ScheduledTask, error) {
	rows, err := db.Table("cms_scheduled_tasks").
		Select("id", "name", "task_kind", "cron_expr", "timezone", "starts_at", "ends_at", "enabled", "last_run_at", "last_status", "last_error", "run_count", "creator", "updated_at").
		OrderBy("name").OrderBy("id").
		Get[taskRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.ScheduledTask, 0, len(rows))
	for _, r := range rows {
		out = append(out, toModel(r))
	}
	return out, nil
}

func Create(ctx context.Context, in Input) (models.ScheduledTask, error) {
	_, startsAt, endsAt, err := validateInput(in)
	if err != nil {
		return models.ScheduledTask{}, err
	}
	id, err := nanoid.New()
	if err != nil {
		return models.ScheduledTask{}, err
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	now := date.Now(ctx).UTC()
	var startVal, endVal any
	if startsAt != nil {
		startVal = *startsAt
	}
	if endsAt != nil {
		endVal = *endsAt
	}
	if err := db.Table("cms_scheduled_tasks").Insert(ctx, db.Values{
		"id":          id,
		"name":        strings.TrimSpace(in.Name),
		"task_kind":   strings.TrimSpace(in.TaskKind),
		"cron_expr":   strings.TrimSpace(in.CronExpr),
		"timezone":    tz,
		"starts_at":   startVal,
		"ends_at":     endVal,
		"enabled":     in.Enabled,
		"last_run_at": nil,
		"last_status": "",
		"last_error":  "",
		"run_count":   0,
		"creator":     in.Creator,
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		return models.ScheduledTask{}, err
	}
	return getByID(ctx, id)
}

func Update(ctx context.Context, id string, in Input) (models.ScheduledTask, error) {
	if _, err := getByID(ctx, id); err != nil {
		return models.ScheduledTask{}, err
	}
	_, startsAt, endsAt, err := validateInput(in)
	if err != nil {
		return models.ScheduledTask{}, err
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	var startVal, endVal any
	if startsAt != nil {
		startVal = *startsAt
	}
	if endsAt != nil {
		endVal = *endsAt
	}
	if _, err := db.Table("cms_scheduled_tasks").WhereEq("id", id).Update(ctx, db.Values{
		"name":       strings.TrimSpace(in.Name),
		"task_kind":  strings.TrimSpace(in.TaskKind),
		"cron_expr":  strings.TrimSpace(in.CronExpr),
		"timezone":   tz,
		"starts_at":  startVal,
		"ends_at":    endVal,
		"enabled":    in.Enabled,
		"updated_at": date.Now(ctx).UTC(),
	}); err != nil {
		return models.ScheduledTask{}, err
	}
	return getByID(ctx, id)
}

func Delete(ctx context.Context, id string) error {
	count, err := db.Table("cms_scheduled_tasks").WhereEq("id", id).Delete(ctx)
	if err != nil {
		return err
	}
	if count == 0 {
		return models.ErrNotFound
	}
	return nil
}

func getByID(ctx context.Context, id string) (models.ScheduledTask, error) {
	row, err := db.Table("cms_scheduled_tasks").
		Select("id", "name", "task_kind", "cron_expr", "timezone", "starts_at", "ends_at", "enabled", "last_run_at", "last_status", "last_error", "run_count", "creator", "updated_at").
		WhereEq("id", id).
		First[taskRow](ctx)
	if db.IsNotFound(err) {
		return models.ScheduledTask{}, models.ErrNotFound
	}
	if err != nil {
		return models.ScheduledTask{}, err
	}
	return toModel(row), nil
}

// RunDue executes enabled operational scheduled tasks whose cron matches the current instant in their named timezone
// and falls within their optional start/end bounds (X06). Distinct from persisted editorial releases.
func RunDue(ctx context.Context) (int, error) {
	rows, err := db.Table("cms_scheduled_tasks").
		Select("id", "name", "task_kind", "cron_expr", "timezone", "starts_at", "ends_at", "enabled", "last_run_at", "last_status", "last_error", "run_count", "creator", "updated_at").
		WhereEq("enabled", true).
		OrderBy("id").
		Get[taskRow](ctx)
	if err != nil {
		return 0, err
	}
	nowUTC := date.Now(ctx).UTC()
	executed := 0
	for _, r := range rows {
		if r.StartsAt != nil && nowUTC.Before(r.StartsAt.UTC()) {
			continue
		}
		if r.EndsAt != nil && nowUTC.After(r.EndsAt.UTC()) {
			continue
		}
		loc, locErr := time.LoadLocation(r.Timezone)
		if locErr != nil {
			loc = time.UTC
		}
		localNow := nowUTC.In(loc)
		if !MatchesCron(r.CronExpr, localNow) {
			continue
		}
		if r.LastRunAt != nil && r.LastRunAt.UTC().Truncate(time.Minute).Equal(nowUTC.Truncate(time.Minute)) {
			continue
		}
		var runErr error
		switch r.TaskKind {
		case "audit.prune":
			_, runErr = auditactions.PruneOlderThan(ctx, 90)
		case "webhook.ping", "cache.warm":
			_, runErr = auditactions.Record(ctx, "task.executed", "scheduler", "scheduled_task", r.ID, map[string]any{
				"taskKind": r.TaskKind,
				"timezone": r.Timezone,
			})
		}
		status := "ok"
		errMsg := ""
		if runErr != nil {
			status = "failed"
			errMsg = runErr.Error()
		}
		if _, err := db.Table("cms_scheduled_tasks").WhereEq("id", r.ID).Update(ctx, db.Values{
			"last_run_at": nowUTC,
			"last_status": status,
			"last_error":  errMsg,
			"run_count":   r.RunCount + 1,
			"updated_at":  nowUTC,
		}); err != nil {
			return executed, err
		}
		executed++
	}
	return executed, nil
}
