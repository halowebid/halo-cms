package routes

import (
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/handlers/acfimports"
	"github.com/halowebid/halo-cms/handlers/activations"
	"github.com/halowebid/halo-cms/handlers/analytics"
	"github.com/halowebid/halo-cms/handlers/audit"
	"github.com/halowebid/halo-cms/handlers/authoring"
	"github.com/halowebid/halo-cms/handlers/dashboard"
	"github.com/halowebid/halo-cms/handlers/editorial"
	"github.com/halowebid/halo-cms/handlers/entries"
	"github.com/halowebid/halo-cms/handlers/forms"
	"github.com/halowebid/halo-cms/handlers/integrations"
	"github.com/halowebid/halo-cms/handlers/media"
	"github.com/halowebid/halo-cms/handlers/plugins"
	"github.com/halowebid/halo-cms/handlers/posttypeexports"
	"github.com/halowebid/halo-cms/handlers/posttypes"
	"github.com/halowebid/halo-cms/handlers/readiness"
	"github.com/halowebid/halo-cms/handlers/releases"
	"github.com/halowebid/halo-cms/handlers/roles"
	"github.com/halowebid/halo-cms/handlers/schemaimports"
	"github.com/halowebid/halo-cms/handlers/serviceworker"
	"github.com/halowebid/halo-cms/handlers/site"
	"github.com/halowebid/halo-cms/handlers/siteindex"
	"github.com/halowebid/halo-cms/handlers/tasks"
	"github.com/halowebid/halo-cms/handlers/taxonomies"
	"github.com/halowebid/halo-cms/handlers/welcome"
	"github.com/halowebid/halo-cms/handlers/workflows"
	"github.com/halowebid/halo-cms/handlers/wpmigrations"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Web(route *routing.Router, _ *config.Config) {
	route.Get("/", welcome.Show).Middleware(
		middleware.ThrottlePerMinute(60).WithBucket("welcome"), web.MiddlewareFunc(accounts.Check),
	)
	route.Get("/account", accounts.Show).Middleware(web.MiddlewareFunc(accounts.Require))
	route.Get("/dashboard", dashboard.Show).Middleware(web.MiddlewareFunc(accounts.RequireDashboard))
	route.Get("/dashboard/post-types", posttypes.Index).Middleware(web.MiddlewareFunc(accounts.RequireDesignTypes))
	route.Get("/dashboard/post-types/create", posttypes.Create).Middleware(web.MiddlewareFunc(accounts.RequireDesignTypes))
	route.Post("/dashboard/post-types/imports/acf", acfimports.Store).Middleware(web.MiddlewareFunc(accounts.RequireDesignTypes))
	route.Post("/dashboard/post-types/imports/schema", schemaimports.Store).Middleware(web.MiddlewareFunc(accounts.RequireDesignTypes))
	route.Post("/dashboard/post-types", posttypes.Store).Middleware(web.MiddlewareFunc(accounts.RequireDesignTypes))
	route.Get("/dashboard/post-types/{type}/edit", posttypes.Edit).Middleware(web.MiddlewareFunc(accounts.RequireDesignTypes))
	route.Get("/dashboard/post-types/{type}/export", posttypeexports.Show).Middleware(web.MiddlewareFunc(accounts.RequireDesignTypes))
	route.Patch("/dashboard/post-types/{type}", posttypes.Update).Middleware(web.MiddlewareFunc(accounts.RequireDesignTypes))
	route.Post("/dashboard/post-types/{type}/activations", activations.Store).Middleware(web.MiddlewareFunc(accounts.RequireActivateTypes))
	route.Get("/dashboard/content/{type}", entries.Index).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/bulk", entries.Bulk).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/content/{type}/create", entries.Create).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}", entries.Store).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/content/{type}/{document}/edit", entries.Edit).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/content/{type}/{document}/fill-locale", entries.FillFromLocale).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Patch("/dashboard/content/{type}/{document}", entries.Update).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/autosave", entries.Autosave).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/duplicates", entries.Duplicate).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/trash", entries.Trash).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/restore", entries.Restore).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/revisions/{revision}/restore", entries.RestoreRevision).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/publish", entries.Publish).Middleware(web.MiddlewareFunc(accounts.RequirePublishContent))
	route.Post("/dashboard/content/{type}/{document}/unpublish", entries.Unpublish).Middleware(web.MiddlewareFunc(accounts.RequirePublishContent))
	route.Post("/dashboard/content/{type}/{document}/discard", entries.Discard).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/content/{type}/{document}/preview/live", entries.LivePreview).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/content/{type}/{document}/preview", entries.Preview).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/inverse-relations", entries.UpdateInverse).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/review", editorial.UpdateReview).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/assignee", editorial.AssignReviewer).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/comments", editorial.StoreComment).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/anchored-comments", authoring.StoreAnchoredComment).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Patch("/dashboard/content/{type}/{document}/comments/{comment}", editorial.ResolveComment).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/content/{type}/{document}/suggestions", authoring.IndexSuggestions).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/suggestions", authoring.StoreSuggestion).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Patch("/dashboard/content/{type}/{document}/suggestions/{suggestion}", authoring.ResolveSuggestion).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/collab/join", authoring.JoinCollab).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/content/{type}/{document}/collab/presence", authoring.Presence).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/collab/heartbeat", authoring.Heartbeat).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/collab/revoke", authoring.RevokeCollab).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/content/{type}/{document}/collab/merge", authoring.MergeCollab).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/synced-blocks", authoring.IndexSyncedBlocks).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/synced-blocks", authoring.StoreSyncedBlock).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Patch("/dashboard/synced-blocks/{block}", authoring.UpdateSyncedBlock).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/synced-blocks/{block}/publish", authoring.PublishSyncedBlock).Middleware(web.MiddlewareFunc(accounts.RequirePublishContent))
	route.Post("/dashboard/synced-blocks/{block}/detach", authoring.DetachSyncedBlock).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/content/{type}/{document}/revisions/compare", editorial.CompareRevisions).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/releases", releases.Index).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/releases", releases.Store).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Patch("/dashboard/releases/{release}", releases.Update).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Delete("/dashboard/releases/{release}", releases.Destroy).Middleware(web.MiddlewareFunc(accounts.RequirePublishContent))
	route.Post("/dashboard/releases/{release}/items", releases.StoreItems).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Patch("/dashboard/releases/{release}/items/{item}", releases.UpdateItem).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Delete("/dashboard/releases/{release}/items/{item}", releases.DestroyItem).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/releases/{release}/execute", releases.Execute).Middleware(web.MiddlewareFunc(accounts.RequirePublishContent))
	route.Get("/dashboard/workflows", workflows.Index).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/workflows", workflows.Store).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Patch("/dashboard/workflows/{workflow}", workflows.Update).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Delete("/dashboard/workflows/{workflow}", workflows.Destroy).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/audit", audit.Index).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/audit/export.csv", audit.ExportCSV).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/audit/prune", audit.Prune).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/tasks", tasks.Index).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/tasks", tasks.Store).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Patch("/dashboard/tasks/{task}", tasks.Update).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Delete("/dashboard/tasks/{task}", tasks.Destroy).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/tasks/run-due", tasks.RunDue).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/backups/export.json", editorial.ExportBackup).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/backups/preview", editorial.PreviewBackup).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/backups/restore", editorial.RestoreBackup).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/taxonomies", taxonomies.Index).Middleware(web.MiddlewareFunc(accounts.RequireContentAdmin))
	route.Post("/dashboard/taxonomies", taxonomies.Store).Middleware(web.MiddlewareFunc(accounts.RequireContentAdmin))
	route.Post("/dashboard/taxonomies/{vocabulary}/terms", taxonomies.StoreTerm).Middleware(web.MiddlewareFunc(accounts.RequireContentAdmin))
	route.Post("/dashboard/content/{type}/{document}/term-assignments", taxonomies.UpdateAssignments).Middleware(web.MiddlewareFunc(accounts.RequirePublishContent))
	route.Get("/archive/{vocabulary}/{term}", taxonomies.PublicArchive)
	route.Post("/dashboard/taxonomies/{vocabulary}/terms/{term}/move-preview", taxonomies.PreviewMove).Middleware(web.MiddlewareFunc(accounts.RequireContentAdmin))
	route.Post("/dashboard/taxonomies/{vocabulary}/terms/{term}/move", taxonomies.MoveTerm).Middleware(web.MiddlewareFunc(accounts.RequireContentAdmin))
	route.Post("/dashboard/taxonomies/{vocabulary}/terms/{term}/merge-preview", taxonomies.PreviewMerge).Middleware(web.MiddlewareFunc(accounts.RequireContentAdmin))
	route.Get("/dashboard/menus", site.MenusIndex).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/menus", site.SaveMenu).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/menus/{menu}/publish", site.PublishMenu).Middleware(web.MiddlewareFunc(accounts.RequireContentAdmin))
	route.Delete("/dashboard/menus/{menu}", site.DestroyMenu).Middleware(web.MiddlewareFunc(accounts.RequireContentAdmin))
	route.Get("/dashboard/redirects", site.RedirectsIndex).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/redirects", site.StoreRedirect).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Patch("/dashboard/redirects/{redirect}", site.UpdateRedirect).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Delete("/dashboard/redirects/{redirect}", site.DestroyRedirect).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/content/{type}", site.PublicCollection)
	route.Get("/content/{type}/{slug}", site.PublicEntry)
	route.Get("/dashboard/media", media.Index).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/media/folders", media.StoreFolder).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Delete("/dashboard/media/folders/{folder}", media.DestroyFolder).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/media/assets", media.StoreAsset).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Patch("/dashboard/media/assets/{asset}", media.UpdateAsset).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/media/assets/{asset}/replace", media.ReplaceAsset).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Delete("/dashboard/media/assets/{asset}", media.DestroyAsset).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Get("/dashboard/media/assets/{asset}/file", media.File).Middleware(web.MiddlewareFunc(accounts.RequireManageContent))
	route.Post("/dashboard/roles", roles.Store).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/roles/assignments", roles.Assign).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Delete("/dashboard/roles/assignments/{assignment}", roles.Revoke).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/migrations/wordpress", wpmigrations.Index).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress", wpmigrations.Store).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/migrations/wordpress/{site}", wpmigrations.Show).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Patch("/dashboard/migrations/wordpress/{site}/mapping", wpmigrations.UpdateMapping).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/preview", wpmigrations.Preview).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/run", wpmigrations.Run).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/sync", wpmigrations.Sync).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/navigation", wpmigrations.ImportNavigation).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/redirects", wpmigrations.GenerateRedirects).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/rehearsals/{round}/close", wpmigrations.CloseRehearsal).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/rehearsals/{round}/pause", wpmigrations.PauseRehearsal).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/migrations/wordpress/{site}/profiles/{pilot}", wpmigrations.CompareProfile).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/migrations/wordpress/{site}/rehearsals/{round}/ledger", wpmigrations.ShowLedger).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/rehearsals/{round}", wpmigrations.StartRehearsal).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/migrations/wordpress/{site}/rehearsals/{round}", wpmigrations.ShowRehearsal).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/migrations/wordpress/{site}/review", wpmigrations.OpenReview).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/migrations/wordpress/{site}/review", wpmigrations.ShowReview).Middleware(web.MiddlewareFunc(accounts.Require))
	route.Post("/dashboard/migrations/wordpress/{site}/review/approvals", wpmigrations.ApproveReview).Middleware(web.MiddlewareFunc(accounts.Require))
	route.Get("/dashboard/migrations/wordpress/{site}/reconciliation.json", wpmigrations.ReconciliationJSON).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/integrations", integrations.Index).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/integrations/tokens", integrations.StoreToken).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Patch("/dashboard/integrations/tokens/{token}", integrations.UpdateToken).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/integrations/tokens/{token}/regenerate", integrations.RegenerateToken).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/integrations/tokens/{token}/revoke", integrations.RevokeToken).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/integrations/delivery-policies", integrations.SaveDeliveryPolicy).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/integrations/delivery-settings", integrations.SaveDeliverySettings).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/integrations/webhooks", integrations.StoreWebhook).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Patch("/dashboard/integrations/webhooks/{webhook}", integrations.UpdateWebhook).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/integrations/webhooks/{webhook}/test", integrations.TestWebhook).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Delete("/dashboard/integrations/webhooks/{webhook}", integrations.DestroyWebhook).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/integrations/email-templates", integrations.SaveEmailTemplate).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/plugins", plugins.Index).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/plugins", plugins.Store).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/plugins/{plugin}/capabilities", plugins.Approve).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Patch("/dashboard/plugins/{plugin}", plugins.Update).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Delete("/dashboard/plugins/{plugin}", plugins.Destroy).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/settings", accounts.ShowSiteSettings)
	route.Post("/dashboard/settings", accounts.UpdateSiteSettings).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/users", accounts.ShowUsers)
	route.Post("/dashboard/users", accounts.StorePasswordMember).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/users/{user}", accounts.UpdatePasswordMember).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/users/requests/{request}", accounts.UpdateOIDCMemberAccess).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/auth/access-request", accounts.ShowAccessRequest)
	route.Get("/setup/complete", accounts.SetupComplete)
	route.Get("/setup", accounts.Setup)
	route.Post("/setup/site", accounts.SetupSite).Middleware(middleware.ThrottlePerMinute(12).WithBucket("cms-setup-site"))
	route.Post("/setup", accounts.Install).Middleware(middleware.ThrottlePerMinute(8).WithBucket("cms-setup"))
	route.Post("/auth/login", accounts.PasswordLogin).Middleware(middleware.ThrottlePerMinute(12).WithBucket("password-login"))
	route.Get("/auth/login", accounts.Login).Middleware(middleware.ThrottlePerMinute(12).WithBucket("oidc-login"))
	route.Get("/auth/callback", accounts.Callback).Middleware(middleware.ThrottlePerMinute(12).WithBucket("oidc-callback"))
	route.Post("/auth/logout", accounts.Logout)
	route.Get("/contact", forms.Contact).Middleware(middleware.ThrottlePerMinute(60).WithBucket("contact-page"))
	route.Get("/dashboard/forms/contact", forms.Inbox).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/forms/contact/revisions", forms.Publish).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/dashboard/forms/contact/inquiries/{inquiry}/attachment", forms.Download).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/forms/contact/inquiries/{inquiry}/status", forms.UpdateStatus).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/forms/contact/inquiries/{inquiry}/expiry", forms.Expire).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Post("/dashboard/forms/contact/inquiries/{inquiry}/export.json", forms.Export).Middleware(web.MiddlewareFunc(accounts.RequireAdmin))
	route.Get("/forms/contact", forms.Show).Middleware(middleware.ThrottlePerMinute(60).WithBucket("contact-form"))
	route.Post("/forms/contact/inquiries", forms.Store).Middleware(middleware.ThrottlePerMinute(12).WithBucket("contact-inquiries"))
	route.Post("/analytics/events", analytics.Store).Middleware(middleware.ThrottlePerMinute(60).WithBucket("analytics"))
	route.View("/signed-out", "signed-out", nil)
	route.Fallback(site.Fallback)
}

func Bare(route *routing.Router, _ *config.Config) {
	databaseSetup := route.Middleware(inertia.Middleware{EncryptHistory: true})
	databaseSetup.Get("/setup/database", accounts.ShowSetupDatabase)
	databaseSetup.Post("/setup/database", accounts.PrepareSetupDatabase)
	route.Get("/ready", readiness.Show)
	route.Get("/sw.js", serviceworker.Show)
	route.Get("/robots.txt", siteindex.Robots)
	route.Get("/sitemap.xml", siteindex.Sitemap)
	route.View("/offline.html", "offline", nil)
}
