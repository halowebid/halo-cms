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
	{Name: "2026_12_05_000000_create_post_types", Run: createPostTypes},
	{Name: "2026_12_05_000001_create_type_revisions", Run: createTypeRevisions},
	{Name: "2026_12_05_000002_create_documents", Run: createDocuments},
	{Name: "2026_12_05_000003_create_document_variants", Run: createDocumentVariants},
	{Name: "2026_12_05_000004_create_content_revisions", Run: createContentRevisions},
	{Name: "2026_12_05_000005_create_entry_operations", Run: createEntryOperations},
	{Name: "2026_12_06_000000_create_field_unique_claims", Run: createFieldUniqueClaims},
	{Name: "2026_12_07_000000_create_revision_references", Run: createRevisionReferences},
	{Name: "2026_12_08_000000_create_cms_roles", Run: createCMSRoles},
	{Name: "2026_12_08_000001_create_cms_role_assignments", Run: createCMSRoleAssignments},
	{Name: "2026_12_09_000000_create_media_folders", Run: createMediaFolders},
	{Name: "2026_12_09_000001_create_media_assets", Run: createMediaAssets},
	{Name: "2026_12_09_000002_create_revision_media_references", Run: createRevisionMediaReferences},
	{Name: "2026_12_10_000000_create_wp_migration_sites", Run: createWPMigrationSites},
	{Name: "2026_12_10_000001_create_wp_migration_runs", Run: createWPMigrationRuns},
	{Name: "2026_12_10_000002_create_wp_migration_records", Run: createWPMigrationRecords},
	{Name: "2026_12_11_000000_create_taxonomies", Run: createTaxonomies},
	{Name: "2026_12_11_000001_create_terms", Run: createTerms},
	{Name: "2026_12_11_000002_create_document_terms", Run: createDocumentTerms},
	{Name: "2026_12_12_000000_create_site_menus", Run: createSiteMenus},
	{Name: "2026_12_12_000001_create_site_redirects", Run: createSiteRedirects},
	{Name: "2026_12_13_000000_create_cms_api_tokens", Run: createCMSAPITokens},
	{Name: "2026_12_13_000001_create_cms_webhooks", Run: createCMSWebhooks},
	{Name: "2026_12_14_000000_create_editorial_reviews", Run: createEditorialReviews},
	{Name: "2026_12_14_000001_create_editorial_comments", Run: createEditorialComments},
	{Name: "2026_12_15_000000_create_acf_group_bindings", Run: createACFGroupBindings},
	{Name: "2026_12_16_000000_drop_legacy_taxonomies", Run: dropLegacyTaxonomies},
	{Name: "2026_12_17_000000_add_wp_migration_last_draft_id", Run: addWPMigrationLastDraftID},
	{Name: "2026_12_18_000000_create_contact_form_revisions", Run: createContactFormRevisions},
	{Name: "2026_12_18_000001_create_contact_inquiries", Run: createContactInquiries},
	{Name: "2026_12_19_000000_create_contact_inquiry_exports", Run: createContactInquiryExports},
	{Name: "2026_12_20_000000_add_contact_notification_status", Run: addContactNotificationStatus},
	{Name: "2026_12_21_000000_add_contact_field_rules", Run: addContactFieldRules},
	{Name: "2026_12_22_000000_add_contact_attachment_policy", Run: addContactAttachmentPolicy},
	{Name: "2026_12_22_000001_add_private_contact_attachments", Run: addPrivateContactAttachments},
	{Name: "2026_12_25_000000_add_shared_publication", Run: AddSharedPublication},
}
