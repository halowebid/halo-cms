package wpmigrations

import (
	"context"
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

type pubVariantRow struct {
	DocumentID  string `db:"document_id"`
	PublishedID string `db:"published_id"`
}

func ReconcileSite(ctx context.Context, siteID string) (ReconciliationReport, error) {
	plan, err := loadPlan(ctx, siteID)
	if errors.Is(err, models.ErrInvalid) {
		return ReconciliationReport{SiteID: siteID, Checks: []CutoverCheck{{Key: "mapping", Label: "Review the saved mapping", Detail: err.Error()}}}, nil
	}
	if err != nil {
		return ReconciliationReport{}, err
	}
	row, snap, records, preview := plan.site, plan.snapshot, plan.existing, plan.preview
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
	variants, err := db.Table("document_variants").Select("document_id", "published_id").Get[pubVariantRow](ctx)
	if err != nil {
		return ReconciliationReport{}, err
	}
	publishedDocs := map[string]bool{}
	for _, v := range variants {
		if v.PublishedID != "" {
			publishedDocs[v.DocumentID] = true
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

	redirects, _ := siteactions.ListRedirects(ctx)
	redirectSet := map[string]bool{}
	for _, redir := range redirects {
		if redir.Enabled {
			redirectSet[redir.SourcePath] = true
		}
	}
	legacyMatched := 0
	for _, post := range snap.Posts {
		legacy := legacyPathFor(snap.PermalinkStructure, post)
		if legacy != "" && redirectSet[legacy] {
			legacyMatched++
		}
	}

	matched := preview.TotalRecords - preview.ExcludedCount
	coverage := fmt.Sprintf("%d of %d matching source records still pending creation.", preview.CreatedCount, matched)
	if matched == 0 {
		coverage = noMatchingRecords
	}
	checks := []CutoverCheck{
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

	return ReconciliationReport{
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
	}, nil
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
		"inventory_json":   string(invRaw),
		"snapshot_json":    string(snapRaw),
		"last_report_json": "",
		"updated_at":       date.Now(ctx).UTC(),
	}); err != nil {
		return MigrationInventory{}, err
	}
	return inv, nil
}

func GenerateLegacyRedirects(ctx context.Context, siteID string) (int, error) {
	row, err := loadSiteRow(ctx, siteID)
	if err != nil {
		return 0, err
	}
	var snap NormalizedSnapshot
	_ = json.Unmarshal([]byte(row.SnapshotJSON), &snap)
	var mapping MigrationMapping
	_ = json.Unmarshal([]byte(row.MappingJSON), &mapping)

	targets, err := loadActiveTypesByID(ctx)
	if err != nil {
		return 0, err
	}
	targetKeyBySource := map[string]string{}
	for _, rule := range mapping.Types {
		if target, ok := targets[rule.TargetTypeID]; ok && target.Key != "" {
			targetKeyBySource[rule.SourcePostType] = target.Key
		}
	}

	created := 0
	for _, post := range snap.Posts {
		targetTypeKey, ok := targetKeyBySource[post.Type]
		if !ok || strings.TrimSpace(post.Slug) == "" {
			continue
		}
		sourcePath := legacyPathFor(snap.PermalinkStructure, post)
		targetPath := "/content/" + targetTypeKey + "/" + strings.Trim(post.Slug, "/")
		if sourcePath == "" || sourcePath == targetPath {
			continue
		}
		_, err := siteactions.CreateRedirect(ctx, siteactions.CreateRedirectInput{
			SourcePath: sourcePath,
			TargetURL:  targetPath,
			StatusCode: http.StatusMovedPermanently,
			Notes:      fmt.Sprintf("WordPress migration (%s #%s)", row.Name, post.ID),
		})
		if err == nil {
			created++
		}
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
