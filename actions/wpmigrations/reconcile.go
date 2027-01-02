package wpmigrations

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type CutoverCheck struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

type ReconciliationReport struct {
	ReviewApproved         bool           `json:"reviewApproved"`
	ReviewID               string         `json:"reviewId,omitempty"`
	SiteID                 string         `json:"siteId"`
	SiteName               string         `json:"siteName"`
	SourceMappedCount      int            `json:"sourceMappedCount"`
	ImportedRecordCount    int            `json:"importedRecordCount"`
	ExistingDocumentCount  int            `json:"existingDocumentCount"`
	PublishedDocumentCount int            `json:"publishedDocumentCount"`
	MissingCount           int            `json:"missingCount"`
	HashDriftCount         int            `json:"hashDriftCount"`
	OrphanedRecordCount    int            `json:"orphanedRecordCount"`
	ErrorCount             int            `json:"errorCount"`
	LegacyRedirectsCreated int            `json:"legacyRedirectsCreated"`
	ReadyForCutover        bool           `json:"readyForCutover"`
	Checks                 []CutoverCheck `json:"checks"`
}

type docStatusRow struct {
	ID     string `db:"id"`
	Status string `db:"status"`
}

func ReconcileSite(ctx context.Context, siteID string) (ReconciliationReport, error) {
	plan, err := loadPlan(ctx, siteID)
	if errors.Is(err, models.ErrInvalid) {
		return ReconciliationReport{SiteID: siteID, Checks: []CutoverCheck{{Key: "mapping", Label: "Review the saved mapping", Detail: err.Error()}}}, nil
	}
	if err != nil {
		return ReconciliationReport{}, err
	}
	row, records, preview := plan.site, plan.existing, plan.preview
	docIDs := map[string]bool{}
	for _, r := range records {
		if r.DocumentID != "" {
			docIDs[r.DocumentID] = true
		}
	}

	docs, err := db.Table("documents").Select("id", "status").Get[docStatusRow](ctx)
	if err != nil {
		return ReconciliationReport{}, err
	}
	existingDocs := map[string]docStatusRow{}
	for _, d := range docs {
		existingDocs[d.ID] = d
	}
	publishedDocs := map[string]bool{}
	for _, record := range records {
		if record.PublishedID != "" {
			publishedDocs[record.DocumentID] = true
		}
	}
	existingCount := 0
	publishedCount := 0
	orphanedCount := 0
	for docID := range docIDs {
		d, ok := existingDocs[docID]
		if !ok || d.Status == "in_trash" {
			orphanedCount++
			continue
		}
		existingCount++
		if publishedDocs[docID] {
			publishedCount++
		}
	}

	redirects, err := siteactions.ListRedirects(ctx)
	if err != nil {
		return ReconciliationReport{}, err
	}
	active := map[string]string{}
	enabled := map[string]bool{}
	for _, redirect := range redirects {
		if redirect.Enabled {
			enabled[redirect.SourcePath] = true
			if redirect.StatusCode == http.StatusMovedPermanently {
				active[redirect.SourcePath] = redirect.TargetURL
			}
		}
	}
	expected, pendingPublication, unexpectedPublic := plan.cutoverRequirements()
	destinations := make(map[string]string, len(expected))
	legacyMatched := 0
	for _, redirect := range expected {
		destinations[redirect.SourcePath] = active[redirect.SourcePath]
		if active[redirect.SourcePath] == redirect.TargetURL && !enabled[redirect.TargetURL] {
			legacyMatched++
		}
	}

	matched := preview.TotalRecords - preview.ExcludedCount
	coverage := fmt.Sprintf("%d of %d matching source records still pending creation.", preview.CreatedCount, matched)
	if matched == 0 {
		coverage = noMatchingRecords
	}
	checks := []CutoverCheck{
		{Key: "visibility", Label: "Only public source records are published", Passed: unexpectedPublic == 0, Detail: fmt.Sprintf("%d published destination records lack a public source. Review withdrawals before cutover.", unexpectedPublic)},
		{
			Key:    "publication",
			Label:  "Public source revisions are live in each mapped locale",
			Passed: pendingPublication == 0,
			Detail: fmt.Sprintf("%d public source records need publication.", pendingPublication),
		},
		{
			Key:    "legacy_redirects",
			Label:  "Legacy URLs have the expected permanent redirects",
			Passed: legacyMatched == len(expected),
			Detail: fmt.Sprintf("%d of %d expected redirects are active and point directly to the mapped path.", legacyMatched, len(expected)),
		},
		{
			Key:    "source_coverage",
			Label:  "All mapped source records imported",
			Passed: matched > 0 && preview.CreatedCount == 0,
			Detail: coverage,
		},
		{
			Key:    "hash_sync",
			Label:  "Source and destination hashes synchronized",
			Passed: preview.UpdatedCount == 0,
			Detail: fmt.Sprintf("%d source records have drifted since last sync.", preview.UpdatedCount),
		},
		{
			Key:    "no_orphans",
			Label:  "No missing or trashed destination documents",
			Passed: orphanedCount == 0,
			Detail: fmt.Sprintf("%d migrated records point to missing or trashed documents.", orphanedCount),
		},
		{
			Key:    "zero_errors",
			Label:  "Zero mapping or validation errors",
			Passed: preview.ErrorCount == 0,
			Detail: fmt.Sprintf("%d records reported mapping or validation errors.", preview.ErrorCount),
		},
	}

	present := make(map[string]bool, len(preview.Records))
	var excluded []string
	for _, r := range preview.Records {
		key := recordKey(r.SourceType, r.SourceID, r.Locale)
		present[key] = true
		if _, imported := records[key]; r.Excluded && imported {
			excluded = append(excluded, key)
		}
	}
	var absent []string
	for key := range records {
		if !present[key] {
			absent = append(absent, key)
		}
	}
	slices.Sort(absent)
	if len(absent) > 0 {
		checks = append(checks, CutoverCheck{Key: "source_absent", Label: "Review previously imported records missing from this mapping", Passed: false,
			Detail: fmt.Sprintf("%d absent. Check export coverage before withdrawal. No documents were removed. First missing keys: %s", len(absent), strings.Join(absent[:min(10, len(absent))], ", "))})
	}

	if len(excluded) > 0 {
		slices.Sort(excluded)
		checks = append(checks, CutoverCheck{Key: "source_excluded", Label: "Review previously imported records excluded by the status filter", Passed: false,
			Detail: fmt.Sprintf("%d excluded. No documents were removed. First excluded keys: %s", len(excluded), strings.Join(excluded[:min(10, len(excluded))], ", "))})
	}

	ready := true
	for _, chk := range checks {
		if !chk.Passed {
			ready = false
		}
	}

	report := ReconciliationReport{
		SiteID:                 row.ID,
		SiteName:               row.Name,
		SourceMappedCount:      preview.TotalRecords,
		ImportedRecordCount:    len(records),
		ExistingDocumentCount:  existingCount,
		PublishedDocumentCount: publishedCount,
		MissingCount:           preview.CreatedCount,
		HashDriftCount:         preview.UpdatedCount,
		OrphanedRecordCount:    orphanedCount,
		ErrorCount:             preview.ErrorCount,
		LegacyRedirectsCreated: legacyMatched,
		ReadyForCutover:        ready,
		Checks:                 checks,
	}
	evidence, err := json.Marshal(struct {
		Plan         string
		Destinations map[string]string
		Report       ReconciliationReport
	}{preview.Fingerprint, destinations, report})
	if err != nil {
		return ReconciliationReport{}, err
	}
	report.ReviewID = fmt.Sprintf("%x", sha256.Sum256(evidence))
	review, err := CurrentReview(ctx, siteID)
	if err != nil {
		return ReconciliationReport{}, err
	}
	report.ReviewApproved = ready && review.ReviewID == report.ReviewID && review.EditorialAt != "" && review.OperationsAt != "" && review.DataOwnerAt != ""
	return report, nil
}

func SyncSnapshot(ctx context.Context, siteID string, rawSource []byte) (MigrationInventory, error) {
	row, err := loadSiteRow(ctx, siteID)
	if err != nil {
		return MigrationInventory{}, err
	}
	snap, err := parseImportSource(ctx, rawSource)
	if err != nil {
		return MigrationInventory{}, err
	}
	var previous NormalizedSnapshot
	if err := json.Unmarshal([]byte(row.SnapshotJSON), &previous); err != nil {
		return MigrationInventory{}, err
	}
	if previous.SourceKind != snap.SourceKind || previous.Installation != snap.Installation || previous.Prefix != snap.Prefix || previous.BlogID != snap.BlogID {
		return MigrationInventory{}, invalid("The source does not match this WordPress site. Check the installation, blog ID, table prefix, and export format.")
	}
	inv := BuildInventory(snap)
	snapRaw, err := json.Marshal(snap)
	if err != nil {
		return MigrationInventory{}, err
	}
	// Compare persisted representations so omitted empty fields do not create changes.
	var next NormalizedSnapshot
	if err := json.Unmarshal(snapRaw, &next); err != nil {
		return MigrationInventory{}, err
	}
	delta := SnapshotDelta(previous, next)
	inv.Delta = &delta
	invRaw, err := json.Marshal(inv)
	if err != nil {
		return MigrationInventory{}, err
	}
	if _, err := db.Table("wp_migration_sites").WhereEq("id", siteID).Update(ctx, db.Values{
		"source_kind":      snap.SourceKind,
		"installation":     snap.Installation,
		"prefix":           snap.Prefix,
		"timezone":         snap.Timezone,
		"status":           "synced_pending",
		"review_round_id":  "",
		"inventory_json":   string(invRaw),
		"snapshot_json":    string(snapRaw),
		"last_report_json": "",
		"updated_at":       date.Now(ctx).UTC(),
	}); err != nil {
		return MigrationInventory{}, err
	}
	return inv, nil
}

func (plan migrationPlan) cutoverRequirements() (redirects []siteactions.CreateRedirectInput, pendingPublication, unexpectedPublic int) {
	public := make(map[string]bool)
	for _, rule := range plan.mapping.Types {
		target := plan.targets[rule.TargetTypeID]
		if target.Key == "" || (len(rule.IncludeStatuses) > 0 && !slices.Contains(rule.IncludeStatuses, "publish")) {
			continue
		}
		posts, _ := translationPosts(plan.snapshot, plan.mapping, target, rule.SourcePostType)
		for _, post := range posts {
			if post.Status != "publish" {
				continue
			}
			locale := migrationLocale(target, post)
			key := recordKey(post.Type, post.ID, locale)
			public[key] = true
			record := plan.existing[key]
			if record.PublishedID == "" || record.PublishedID != record.LastDraftID {
				pendingPublication++
			}
			source := legacyPathFor(plan.snapshot.PermalinkStructure, post)
			destination := "/content/" + target.Key + "/" + strings.Trim(post.Slug, "/")
			if source == "" || source == destination {
				continue
			}
			redirects = append(redirects, siteactions.CreateRedirectInput{
				SourcePath: source, TargetURL: destination, StatusCode: http.StatusMovedPermanently,
				Notes: fmt.Sprintf("WordPress migration (%s #%s)", plan.site.Name, post.ID),
			})
		}
	}
	for key, record := range plan.existing {
		if record.PublishedID != "" && !public[key] {
			unexpectedPublic++
		}
	}
	return redirects, pendingPublication, unexpectedPublic
}

func GenerateLegacyRedirects(ctx context.Context, siteID string) (int, error) {
	plan, err := loadPlan(ctx, siteID)
	if err != nil {
		return 0, err
	}
	redirects, err := siteactions.ListRedirects(ctx)
	if err != nil {
		return 0, err
	}
	existing := make(map[string]bool, len(redirects))
	for _, redirect := range redirects {
		existing[redirect.SourcePath] = true
	}
	created := 0
	expected, _, _ := plan.cutoverRequirements()
	for _, redirect := range expected {
		if existing[redirect.SourcePath] {
			continue
		}
		if _, err := siteactions.CreateRedirect(ctx, redirect); err != nil {
			return created, err
		}
		existing[redirect.SourcePath] = true
		created++
	}
	return created, nil
}

func legacyPathFor(permalinkStructure string, post NormalizedPost) string {
	slug := strings.Trim(strings.TrimSpace(post.Slug), "/")
	if slug == "" {
		return ""
	}
	structure := strings.TrimSpace(permalinkStructure)
	if post.Type == "post" && strings.Contains(structure, "%year%") && len(post.PublishedAt) >= 7 {
		year := post.PublishedAt[0:4]
		month := post.PublishedAt[5:7]
		if strings.Contains(structure, "%day%") && len(post.PublishedAt) >= 10 {
			day := post.PublishedAt[8:10]
			return siteactions.NormalizePath(fmt.Sprintf("/%s/%s/%s/%s", year, month, day, slug))
		}
		return siteactions.NormalizePath(fmt.Sprintf("/%s/%s/%s", year, month, slug))
	}
	if post.Type != "post" && post.Type != "page" {
		return siteactions.NormalizePath(fmt.Sprintf("/%s/%s", post.Type, slug))
	}
	return siteactions.NormalizePath("/" + slug)
}
