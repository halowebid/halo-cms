package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func TestTimedScheduledTasksTimezoneBoundsRescheduleAndRemoval(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Ops Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Invalid cron, invalid timezone, and inverted bounds rejected with explicit field diagnostics (X06).
	auth.PostJSON("/dashboard/tasks", map[string]any{
		"name": "Bad Cron", "taskKind": "cache.warm", "cronExpr": "99 * * * *", "timezone": "UTC", "enabled": true,
	}).AssertInvalid("cronExpr")
	auth.PostJSON("/dashboard/tasks", map[string]any{
		"name": "Bad TZ", "taskKind": "cache.warm", "cronExpr": "0 9 * * *", "timezone": "Mars/Olympus", "enabled": true,
	}).AssertInvalid("timezone")
	auth.PostJSON("/dashboard/tasks", map[string]any{
		"name": "Bad Bounds", "taskKind": "cache.warm", "cronExpr": "0 9 * * *", "timezone": "UTC",
		"startsAt": "2026-07-10T00:00:00Z", "endsAt": "2026-07-01T00:00:00Z", "enabled": true,
	}).AssertInvalid("endsAt")

	// Schedule in Asia/Jakarta (UTC+7) at 09:00 local (= 02:00 UTC) bounded between July 1 and July 5.
	createResp := auth.PostJSON("/dashboard/tasks", map[string]any{
		"name":     "Morning Cache Warm",
		"taskKind": "cache.warm",
		"cronExpr": "0 9 * * *",
		"timezone": "Asia/Jakarta",
		"startsAt": "2026-07-01T00:00:00Z",
		"endsAt":   "2026-07-05T23:59:59Z",
		"enabled":  true,
	}).AssertStatus(http.StatusCreated)
	var task models.ScheduledTask
	if err := json.Unmarshal([]byte(createResp.Body), &task); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	if task.Category != "operational_task" {
		t.Fatalf("expected operational_task category distinct from editorial releases, got %+v", task)
	}
	client.AssertDatabaseCount("editorial_releases", 0)

	// Before startsAt (June 30 02:00 UTC = 09:00 WIB) -> 0 executed.
	client.TravelTo(time.Date(2026, 6, 30, 2, 0, 0, 0, time.UTC))
	auth.Post("/dashboard/tasks/run-due", url.Values{}).AssertOK().AssertSee(`"executed":0`)

	// Inside window at 02:00 UTC (09:00 Asia/Jakarta) -> executes once; immediate second tick in same minute deduplicates!
	client.TravelTo(time.Date(2026, 7, 2, 2, 0, 10, 0, time.UTC))
	auth.Post("/dashboard/tasks/run-due", url.Values{}).AssertOK().AssertSee(`"executed":1`)
	auth.Post("/dashboard/tasks/run-due", url.Values{}).AssertOK().AssertSee(`"executed":0`)

	// After endsAt (July 6 02:00 UTC) -> 0 executed.
	client.TravelTo(time.Date(2026, 7, 6, 2, 0, 0, 0, time.UTC))
	auth.Post("/dashboard/tasks/run-due", url.Values{}).AssertOK().AssertSee(`"executed":0`)

	// Reschedule to 10:30 Asia/Jakarta (03:30 UTC) and extend end bound -> fires at new time!
	auth.PatchJSON("/dashboard/tasks/"+task.ID, map[string]any{
		"name":     "Morning Cache Warm",
		"taskKind": "cache.warm",
		"cronExpr": "30 10 * * *",
		"timezone": "Asia/Jakarta",
		"startsAt": "2026-07-01T00:00:00Z",
		"endsAt":   "2026-07-10T23:59:59Z",
		"enabled":  true,
	}).AssertOK()
	client.TravelTo(time.Date(2026, 7, 7, 3, 30, 0, 0, time.UTC))
	auth.Post("/dashboard/tasks/run-due", url.Values{}).AssertOK().AssertSee(`"executed":1`)

	// Remove task -> 204 and no further execution.
	auth.Delete("/dashboard/tasks/" + task.ID).AssertStatus(http.StatusNoContent)
	client.AssertDatabaseCount("cms_scheduled_tasks", 0)
}
