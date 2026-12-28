package migrations

import (
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/queue"
)

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: cache.CreateTables},
	{Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables},
	{Name: "2026_12_01_000000_create_cms_installation_table", Run: createCMSInstallationTable},
	{Name: "2026_12_02_000000_add_site_settings", Run: addSiteSettings},
	{Name: "2026_12_03_000000_create_cms_password_members", Run: createCMSPasswordMembers},
	{Name: "2026_12_04_000000_create_cms_oidc_members", Run: createCMSOIDCMembers},
}
