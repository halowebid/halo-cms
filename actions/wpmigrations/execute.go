package wpmigrations

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type SiteDetail struct {
	Site       models.WPMigrationSite  `json:"site"`
	Inventory  MigrationInventory      `json:"inventory"`
	Mapping    MigrationMapping        `json:"mapping"`
	LastReport *MigrationReport        `json:"lastReport,omitempty"`
	Runs       []models.WPMigrationRun `json:"runs"`
}

type siteRow struct {
	ReviewRoundID  string `db:"review_round_id"`
	ID             string `db:"id"`
	Name           string `db:"name"`
	SourceKind     string `db:"source_kind"`
	Installation   string `db:"installation"`
	Prefix         string `db:"prefix"`
	Timezone       string `db:"timezone"`
	Status         string `db:"status"`
	InventoryJSON  string `db:"inventory_json"`
	SnapshotJSON   string `db:"snapshot_json"`
	MappingJSON    string `db:"mapping_json"`
	LastReportJSON string `db:"last_report_json"`
	Creator        string `db:"creator"`
}

type runRow struct {
	ID           string    `db:"id"`
	SiteID       string    `db:"site_id"`
	Mode         string    `db:"mode"`
	Status       string    `db:"status"`
	Checkpoint   int       `db:"checkpoint"`
	CreatedCount int       `db:"created_count"`
	UpdatedCount int       `db:"updated_count"`
	SkippedCount int       `db:"skipped_count"`
	ErrorCount   int       `db:"error_count"`
	Actor        string    `db:"actor"`
	CreatedAt    time.Time `db:"created_at"`
}

type migratedRecordRow struct {
	ID             string `db:"id"`
	SourceType     string `db:"source_type"`
	SourceID       string `db:"source_id"`
	Locale         string `db:"locale"`
	DocumentID     string `db:"document_id"`
	LastHash       string `db:"last_hash"`
	LastDraftID    string `db:"last_draft_id"`
	CurrentDraftID string `db:"-"`
	PublishedID    string `db:"-"`
}

func (r siteRow) toModel() models.WPMigrationSite {
	return models.WPMigrationSite{
		ID:           r.ID,
		Name:         r.Name,
		SourceKind:   r.SourceKind,
		Installation: r.Installation,
		Prefix:       r.Prefix,
		Timezone:     r.Timezone,
		Status:       r.Status,
		Creator:      r.Creator,
	}
}

func ListSites(ctx context.Context) ([]models.WPMigrationSite, error) {
	rows, err := db.Table("wp_migration_sites").
		Select("id", "name", "source_kind", "installation", "prefix", "timezone", "status", "creator").
		OrderByDesc("updated_at").OrderByDesc("id").
		Get[models.WPMigrationSite](ctx)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []models.WPMigrationSite{}, nil
	}
	return rows, nil
}

func loadSiteRow(ctx context.Context, siteID string) (siteRow, error) {
	row, err := db.Table("wp_migration_sites").WhereEq("id", siteID).First[siteRow](ctx)
	if db.IsNotFound(err) {
		return siteRow{}, models.ErrNotFound
	}
	return row, err
}

func GetSiteDetail(ctx context.Context, siteID string) (SiteDetail, error) {
	row, err := loadSiteRow(ctx, siteID)
	if err != nil {
		return SiteDetail{}, err
	}
	var inv MigrationInventory
	_ = json.Unmarshal([]byte(row.InventoryJSON), &inv)
	var mapping MigrationMapping
	_ = json.Unmarshal([]byte(row.MappingJSON), &mapping)
	if mapping.Types == nil {
		mapping.Types = []TypeMappingRule{}
	}
	var lastReport *MigrationReport
	if strings.TrimSpace(row.LastReportJSON) != "" {
		var rep MigrationReport
		if json.Unmarshal([]byte(row.LastReportJSON), &rep) == nil {
			lastReport = &rep
		}
	}
	rawRuns, err := db.Table("wp_migration_runs").
		WhereEq("site_id", siteID).
		OrderByDesc("created_at").OrderByDesc("id").
		Limit(20).
		Get[runRow](ctx)
	if err != nil {
		return SiteDetail{}, err
	}
	runs := make([]models.WPMigrationRun, 0, len(rawRuns))
	for _, rr := range rawRuns {
		runs = append(runs, models.WPMigrationRun{
			ID:           rr.ID,
			SiteID:       rr.SiteID,
			Mode:         rr.Mode,
			Status:       rr.Status,
			Checkpoint:   rr.Checkpoint,
			CreatedCount: rr.CreatedCount,
			UpdatedCount: rr.UpdatedCount,
			SkippedCount: rr.SkippedCount,
			ErrorCount:   rr.ErrorCount,
			Actor:        rr.Actor,
			CreatedAt:    rr.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return SiteDetail{
		Site:       row.toModel(),
		Inventory:  inv,
		Mapping:    mapping,
		LastReport: lastReport,
		Runs:       runs,
	}, nil
}

func CreateSite(ctx context.Context, name, actor string, rawSource []byte) (models.WPMigrationSite, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return models.WPMigrationSite{}, invalid("Migration site name is required and must be at most 120 characters.")
	}
	snap, err := parseImportSource(ctx, rawSource)
	if err != nil {
		return models.WPMigrationSite{}, err
	}
	inv := BuildInventory(snap)
	allTypes, err := posttypes.List(ctx)
	if err != nil {
		return models.WPMigrationSite{}, err
	}
	mapping := AutoMatchMapping(inv, allTypes)

	id, err := nanoid.New()
	if err != nil {
		return models.WPMigrationSite{}, err
	}
	invJSON, _ := json.Marshal(inv)
	snapJSON, _ := json.Marshal(snap)
	mapJSON, _ := json.Marshal(mapping)
	now := date.Now(ctx).UTC()

	err = db.Table("wp_migration_sites").Insert(ctx, db.Values{
		"id":               id,
		"name":             name,
		"source_kind":      snap.SourceKind,
		"installation":     snap.Installation,
		"prefix":           snap.Prefix,
		"timezone":         snap.Timezone,
		"status":           "discovered",
		"inventory_json":   string(invJSON),
		"snapshot_json":    string(snapJSON),
		"mapping_json":     string(mapJSON),
		"last_report_json": "",
		"creator":          actor,
		"created_at":       now,
		"updated_at":       now,
	})
	if err != nil {
		return models.WPMigrationSite{}, err
	}
	row, err := loadSiteRow(ctx, id)
	if err != nil {
		return models.WPMigrationSite{}, err
	}
	return row.toModel(), nil
}

func SaveMapping(ctx context.Context, siteID string, mapping MigrationMapping) error {
	row, err := loadSiteRow(ctx, siteID)
	if err != nil {
		return err
	}
	targets, err := loadActiveTypesByID(ctx)
	if err != nil {
		return err
	}
	if err := validateMapping(mapping, row.InventoryJSON, targets); err != nil {
		return err
	}
	if mapping.Types == nil {
		mapping.Types = []TypeMappingRule{}
	}
	encoded, err := json.Marshal(mapping)
	if err != nil {
		return err
	}
	_, err = db.Table("wp_migration_sites").WhereEq("id", siteID).Update(ctx, db.Values{
		"mapping_json":     string(encoded),
		"review_round_id":  "",
		"last_report_json": "",
		"status":           "mapped",
		"updated_at":       date.Now(ctx).UTC(),
	})
	return err
}

func loadActiveTypesByID(ctx context.Context) (map[string]models.PostType, error) {
	allTypes, err := posttypes.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]models.PostType, len(allTypes))
	for _, pt := range allTypes {
		if pt.ActiveID != "" {
			full, err := posttypes.Get(ctx, pt.ID, true)
			if err != nil {
				return nil, err
			}
			out[full.ID] = full
		}
	}
	return out, nil
}

func loadExistingRecords(ctx context.Context, siteID string) (map[string]migratedRecordRow, error) {
	rows, err := db.Table("wp_migration_records").WhereEq("site_id", siteID).Get[migratedRecordRow](ctx)
	if err != nil {
		return nil, err
	}
	type draftRow struct {
		RecordID    string `db:"id"`
		DraftID     string `db:"draft_id"`
		PublishedID string `db:"published_id"`
	}
	drafts, err := db.Table("wp_migration_records").
		Join("document_variants", "document_variants.document_id", "=", "wp_migration_records.document_id").
		WhereColumn("document_variants.locale", "=", "wp_migration_records.locale").
		WhereEq("wp_migration_records.site_id", siteID).
		Select("wp_migration_records.id", "document_variants.draft_id", "document_variants.published_id").Get[draftRow](ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]draftRow, len(drafts))
	for _, draft := range drafts {
		byID[draft.RecordID] = draft
	}
	out := make(map[string]migratedRecordRow, len(rows))
	for _, r := range rows {
		r.CurrentDraftID = byID[r.ID].DraftID
		r.PublishedID = byID[r.ID].PublishedID
		out[recordKey(r.SourceType, r.SourceID, r.Locale)] = r
	}
	return out, nil
}

func recordKey(sourceType, sourceID, locale string) string {
	return sourceType + ":" + sourceID + ":" + locale
}

type migrationPlan struct {
	site     siteRow
	snapshot NormalizedSnapshot
	mapping  MigrationMapping
	targets  map[string]models.PostType
	existing map[string]migratedRecordRow
	images   map[string]string
	preview  MigrationReport
}

func loadPlan(ctx context.Context, siteID string) (migrationPlan, error) {
	row, err := loadSiteRow(ctx, siteID)
	if err != nil {
		return migrationPlan{}, err
	}
	var snap NormalizedSnapshot
	if err := json.Unmarshal([]byte(row.SnapshotJSON), &snap); err != nil {
		return migrationPlan{}, err
	}
	var mapping MigrationMapping
	if err := json.Unmarshal([]byte(row.MappingJSON), &mapping); err != nil {
		return migrationPlan{}, err
	}
	targets, err := loadActiveTypesByID(ctx)
	if err != nil {
		return migrationPlan{}, err
	}
	if err := validateMapping(mapping, row.InventoryJSON, targets); err != nil {
		return migrationPlan{}, err
	}
	existing, err := loadExistingRecords(ctx, siteID)
	if err != nil {
		return migrationPlan{}, err
	}
	images, err := stagedImages(ctx, snap)
	if err != nil {
		return migrationPlan{}, err
	}
	plan := migrationPlan{site: row, snapshot: snap, mapping: mapping, targets: targets, existing: existing, images: images}
	err = plan.refreshPreview()
	return plan, err
}

func (plan *migrationPlan) refreshPreview() error {
	row, mapping, targets := plan.site, plan.mapping, plan.targets
	report := PreviewMapping(plan.snapshot, mapping, targets, plan.existing, plan.images)
	schemas := make(map[string]string)
	for _, rule := range mapping.Types {
		schemas[rule.TargetTypeID] = targets[rule.TargetTypeID].ActiveID
	}
	inputs, err := json.Marshal(struct {
		Converter, Site, Snapshot, Mapping string
		Schemas, Images                    map[string]string
		Records                            map[string]migratedRecordRow
		Totals                             [5]int
	}{"wordpress-v14", row.ID, row.SnapshotJSON, row.MappingJSON, schemas, plan.images, plan.existing, [5]int{report.TotalRecords, report.CreatedCount, report.UpdatedCount, report.SkippedCount, report.ErrorCount}})
	if err != nil {
		return err
	}
	report.Fingerprint = fmt.Sprintf("%x", sha256.Sum256(inputs))
	plan.preview = report
	return nil
}

func RunDryPreview(ctx context.Context, siteID, actor string) (MigrationReport, error) {
	plan, err := loadPlan(ctx, siteID)
	if err != nil {
		return MigrationReport{}, err
	}
	report := plan.preview
	report.PlanID, err = nanoid.New()
	if err != nil {
		return MigrationReport{}, err
	}
	if err := saveRunReport(ctx, siteID, "dry_run", actor, report); err != nil {
		return MigrationReport{}, err
	}
	return report, nil
}

const importBatchSize = 25

type pendingRelationPatch struct {
	Target       models.PostType
	DocumentID   string
	Locale       string
	Hash         string
	RelationRefs map[string][]string
	RecordIndex  int
}

// A cancelled run must not treat an unlinked draft as a complete import.
func pendingRelationHash(hash string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("pending-relations:"+hash)))
}

type ImportRequest struct {
	SiteID    string
	PlanID    string
	Operation string
}

func ExecuteMigration(ctx context.Context, scope models.AccessScope, request ImportRequest) (MigrationReport, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (MigrationReport, error) {
		return importApprovedPlan(ctx, scope, request)
	})
}

func importApprovedPlan(ctx context.Context, scope models.AccessScope, request ImportRequest) (MigrationReport, error) {
	siteID, planID := request.SiteID, request.PlanID
	if request.Operation != "cancel" {
		if err := checkMigrationPause(ctx, siteID); err != nil {
			return MigrationReport{}, err
		}
	}
	plan, err := loadPlan(ctx, siteID)
	if err != nil {
		return MigrationReport{}, err
	}
	stale := fmt.Errorf("%w: Run a new preview and approve its results before importing.", models.ErrInvalid)
	var reviewed MigrationReport
	if json.Unmarshal([]byte(plan.site.LastReportJSON), &reviewed) != nil || planID == "" || reviewed.PlanID != planID {
		return MigrationReport{}, stale
	}
	if reviewed.Mode == "execute" {
		return MigrationReport{}, invalid("This plan has already run. Review the saved report before starting another import.")
	}
	switch request.Operation {
	case "batch":
		if reviewed.Mode != "dry_run" && reviewed.Mode != "paused" {
			return MigrationReport{}, stale
		}
	case "cancel":
		if reviewed.Mode != "paused" {
			return MigrationReport{}, stale
		}
	case "":
		if reviewed.Mode != "dry_run" {
			return MigrationReport{}, stale
		}
	default:
		return MigrationReport{}, stale
	}
	if request.Operation != "cancel" && reviewed.Fingerprint != plan.preview.Fingerprint {
		return MigrationReport{}, stale
	}
	if plan.preview.TotalRecords == plan.preview.ExcludedCount {
		return MigrationReport{}, invalid(noMatchingRecords)
	}
	// Consume this preview once, even if two tabs submit it together.
	claimed, err := db.Table("wp_migration_sites").WhereEq("id", siteID).WhereEq("last_report_json", plan.site.LastReportJSON).Update(ctx, db.Values{"last_report_json": ""})
	if err != nil {
		return MigrationReport{}, err
	}
	if claimed != 1 {
		return MigrationReport{}, stale
	}
	if request.Operation == "cancel" {
		reviewed.Mode = "cancelled"
		return reviewed, saveRunReport(ctx, siteID, reviewed.Mode, scope.Actor, reviewed)
	}
	snap, mapping, targets, existing := plan.snapshot, plan.mapping, plan.targets, plan.existing
	relationTypes := relationTargetTypes(snap, mapping, targets)
	// Track sourcePostID -> Halo CMS documentID across Pass 1 and existing records.
	docBySourceID := map[string]string{}
	for _, rec := range existing {
		if rec.DocumentID != "" {
			docBySourceID[rec.SourceID] = rec.DocumentID
		}
	}

	report := MigrationReport{
		Mode: "execute", PlanID: planID, Fingerprint: reviewed.Fingerprint, Joins: plan.preview.Joins,
		Records: []PreviewRecord{},
	}
	if reviewed.Mode == "paused" {
		report = reviewed
		report.Mode = "execute"
	}
	start := report.TotalRecords
	position := 0
	pendingRels := []pendingRelationPatch{}

importRules:
	for _, rule := range mapping.Types {
		if rule.TargetTypeID == "" {
			continue
		}
		target, ok := targets[rule.TargetTypeID]
		if !ok || target.ActiveID == "" {
			continue
		}
		// Order primary posts before translations so translation_of resolves to parent documentId.
		var primaryPosts, translatedPosts []NormalizedPost
		posts, translationIssues := translationPosts(snap, mapping, target, rule.SourcePostType)
		for _, p := range posts {
			if p.TranslationOf != "" {
				included := len(rule.IncludeStatuses) == 0 || slices.Contains(rule.IncludeStatuses, p.Status)
				if request.Operation == "batch" && included && (len(target.Locales) == 0 || migrationLocale(target, p) == target.DefaultLocale) {
					return MigrationReport{}, invalid("Map each translation to a non-default locale before importing batches.")
				}
				translatedPosts = append(translatedPosts, p)
			} else {
				primaryPosts = append(primaryPosts, p)
			}
		}
		ordered := append(primaryPosts, translatedPosts...)

		for _, post := range ordered {
			position++
			if position <= start {
				result := report.Records[position-1]
				if result.PendingRelations && plan.preview.TotalRecords-start <= importBatchSize {
					prev := existing[recordKey(post.Type, post.ID, result.Locale)]
					transformed := transformPost(snap, post, rule, target, plan.images)
					if prev.LastHash != pendingRelationHash(transformed.Hash) || prev.conflictsWith(transformed.Hash) {
						return MigrationReport{}, stale
					}
					pendingRels = append(pendingRels, pendingRelationPatch{
						Target: target, DocumentID: prev.DocumentID, Locale: result.Locale,
						Hash: transformed.Hash, RelationRefs: transformed.RelationRefs, RecordIndex: position - 1,
					})
				}
				continue
			}
			if request.Operation == "batch" && report.TotalRecords-start == importBatchSize {
				report.Mode = "paused"
				break importRules
			}
			if len(rule.IncludeStatuses) > 0 && !slices.Contains(rule.IncludeStatuses, post.Status) {
				report.TotalRecords++
				report.SkippedCount++
				report.ExcludedCount++
				report.Records = append(report.Records, PreviewRecord{
					SourceID:      post.ID,
					SourceType:    post.Type,
					Locale:        migrationLocale(target, post),
					Title:         post.Title,
					TargetTypeKey: target.Key,
					Action:        "skip",
					Excluded:      true,
					Diagnostics:   append([]string{"Excluded by status filter (" + post.Status + ")."}, mediaDiagnostics(snap, post)...),
				})
				continue
			}

			report.TotalRecords++
			transformed := transformPost(snap, post, rule, target, plan.images)
			transformed.validateRelations(target, relationTypes)
			issues := append(translationIssues[post.ID], translationSafety(post, posts, rule, target, existing)...)
			if len(issues) > 0 {
				transformed.Diagnostics = append(transformed.Diagnostics, issues...)
				transformed.FatalError = true
			}
			if transformed.FatalError {
				report.ErrorCount++
				report.Records = append(report.Records, PreviewRecord{
					SourceID:         post.ID,
					SourceType:       post.Type,
					Locale:           migrationLocale(target, post),
					Title:            post.Title,
					TargetTypeKey:    target.Key,
					Action:           "error",
					MappedFieldCount: len(transformed.Values),
					Diagnostics:      transformed.Diagnostics,
				})
				continue
			}

			writeLocale := migrationLocale(target, post)
			recKey := recordKey(post.Type, post.ID, writeLocale)
			prev, alreadyImported := existing[recKey]
			if alreadyImported && prev.LastHash == transformed.Hash {
				report.SkippedCount++
				report.Records = append(report.Records, PreviewRecord{
					SourceID:         post.ID,
					SourceType:       post.Type,
					Locale:           writeLocale,
					Title:            post.Title,
					TargetTypeKey:    target.Key,
					Action:           "skip",
					MappedFieldCount: len(transformed.Values),
					Diagnostics:      append(transformed.Diagnostics, "Unchanged since last import."),
				})
				continue
			}

			if alreadyImported && prev.conflictsWith(transformed.Hash) {
				report.ErrorCount++
				report.Records = append(report.Records, PreviewRecord{SourceID: post.ID, SourceType: post.Type, Locale: writeLocale, Title: post.Title, TargetTypeKey: target.Key, Action: "conflict", Diagnostics: []string{draftConflict}})
				continue
			}
			valuesToWrite := transformed.Values
			isNonDefault := len(target.Locales) > 0 && writeLocale != target.DefaultLocale
			if isNonDefault {
				filtered := map[string]json.RawMessage{}
				for _, f := range target.Fields {
					if f.Localized {
						if v, ok := valuesToWrite[f.ID]; ok {
							filtered[f.ID] = v
						}
					}
				}
				valuesToWrite = filtered
			}

			changesBytes, _ := json.Marshal(valuesToWrite)
			opID, _ := nanoid.New()
			var docID string
			var writeErr error
			action := "create"

			clearJSON := "[]"
			if len(transformed.ClearFields) > 0 {
				if clearBytes, err := json.Marshal(transformed.ClearFields); err == nil {
					clearJSON = string(clearBytes)
				}
			}

			needsRelations := len(transformed.RelationRefs) > 0 && !isNonDefault
			resumeRelations := needsRelations && alreadyImported && prev.LastHash == pendingRelationHash(transformed.Hash)
			if resumeRelations {
				action = "update"
				docID = prev.DocumentID
			} else if alreadyImported {
				action = "update"
				docID, writeErr = entries.Write(ctx, scope, target.ID, prev.DocumentID, "update", entries.Input{
					SchemaRevision: target.ActiveID,
					ExpectedDraft:  prev.LastDraftID,
					OperationID:    opID,
					Locale:         writeLocale,
					ChangesJSON:    string(changesBytes),
					ClearJSON:      clearJSON,
				})
			} else if isNonDefault && post.TranslationOf != "" {
				parentKey := recordKey(post.Type, post.TranslationOf, target.DefaultLocale)
				parentDocID := existing[parentKey].DocumentID
				if parentDocID == "" {
					writeErr = fmt.Errorf("translation parent WordPress post %s has not been imported", post.TranslationOf)
				} else {
					currentEntry, getErr := entries.Get(ctx, scope, target.ID, parentDocID, writeLocale)
					if getErr != nil {
						writeErr = getErr
					} else if destinationErr := checkTranslationDestination(currentEntry); destinationErr != nil {
						writeErr = destinationErr
					} else {
						docID, writeErr = entries.Write(ctx, scope, target.ID, parentDocID, "update", entries.Input{
							SchemaRevision: target.ActiveID,
							ExpectedDraft:  currentEntry.DraftID,
							OperationID:    opID,
							Locale:         writeLocale,
							ChangesJSON:    string(changesBytes),
							ClearJSON:      "[]",
						})
					}
				}
			} else {
				docID, writeErr = entries.Write(ctx, scope, target.ID, "", "create", entries.Input{
					SchemaRevision: target.ActiveID,
					OperationID:    opID,
					Locale:         writeLocale,
					ChangesJSON:    string(changesBytes),
					ClearJSON:      "[]",
				})
			}

			if writeErr != nil {
				report.ErrorCount++
				report.Records = append(report.Records, PreviewRecord{
					SourceID:         post.ID,
					SourceType:       post.Type,
					Locale:           writeLocale,
					Title:            post.Title,
					TargetTypeKey:    target.Key,
					Action:           "error",
					MappedFieldCount: len(valuesToWrite),
					Diagnostics:      append(transformed.Diagnostics, writeErr.Error()),
				})
				continue
			}

			hash := transformed.Hash
			if needsRelations {
				hash = pendingRelationHash(hash)
			}
			if err := upsertMigratedRecord(ctx, siteID, post.Type, post.ID, writeLocale, docID, hash, alreadyImported, prev.ID); err != nil {
				return MigrationReport{}, err
			}
			existing[recKey] = migratedRecordRow{
				SourceType: post.Type, SourceID: post.ID, Locale: writeLocale, DocumentID: docID, LastHash: hash,
			}
			if !isNonDefault {
				docBySourceID[post.ID] = docID
			}

			if action == "create" {
				report.CreatedCount++
			} else {
				report.UpdatedCount++
			}
			recIdx := len(report.Records)
			report.Records = append(report.Records, PreviewRecord{
				SourceID:         post.ID,
				SourceType:       post.Type,
				Locale:           writeLocale,
				Title:            post.Title,
				TargetTypeKey:    target.Key,
				Action:           action,
				MappedFieldCount: len(valuesToWrite),
				Diagnostics:      transformed.Diagnostics,
			})
			if needsRelations {
				report.Records[recIdx].PendingRelations = true
				pendingRels = append(pendingRels, pendingRelationPatch{
					Target:       target,
					DocumentID:   docID,
					Locale:       writeLocale,
					Hash:         transformed.Hash,
					RelationRefs: transformed.RelationRefs,
					RecordIndex:  recIdx,
				})
			}
		}
	}

	// Pass 2: resolve WordPress post ID relations to allocated Halo CMS document IDs.
	resolvedHashes := make(map[int]string)
	for i, patch := range pendingRels {
		if report.Mode == "paused" || (request.Operation == "batch" && i == importBatchSize) {
			report.Mode = "paused"
			break
		}
		fieldByID := make(map[string]models.Field, len(patch.Target.Fields))
		for _, f := range patch.Target.Fields {
			fieldByID[f.ID] = f
		}
		relChanges := map[string]json.RawMessage{}
		missing := false
		for fieldID, sourceIDs := range patch.RelationRefs {
			field, ok := fieldByID[fieldID]
			if !ok {
				continue
			}
			resolved := make([]string, 0, len(sourceIDs))
			for _, sid := range sourceIDs {
				if targetDocID := docBySourceID[sid]; targetDocID != "" {
					resolved = append(resolved, targetDocID)
				} else {
					missing = true
					report.Records[patch.RecordIndex].Diagnostics = append(
						report.Records[patch.RecordIndex].Diagnostics,
						"Unresolved related WordPress post ID "+sid+" on field "+field.Key+".",
					)
				}
			}
			if len(resolved) == 0 {
				continue
			}
			if field.Constraints != nil && field.Constraints.Cardinality == "many" {
				raw, _ := json.Marshal(resolved)
				relChanges[fieldID] = raw
			} else {
				raw, _ := json.Marshal(resolved[0])
				relChanges[fieldID] = raw
			}
		}
		if missing || len(relChanges) == 0 {
			report.Records[patch.RecordIndex].PendingRelations = false
			report.ErrorCount++
			continue
		}
		currentEntry, getErr := entries.Get(ctx, scope, patch.Target.ID, patch.DocumentID, patch.Locale)
		if getErr != nil {
			return MigrationReport{}, getErr
		}
		changesBytes, _ := json.Marshal(relChanges)
		opID, _ := nanoid.New()
		if _, err := entries.Write(ctx, scope, patch.Target.ID, patch.DocumentID, "update", entries.Input{
			SchemaRevision: patch.Target.ActiveID,
			ExpectedDraft:  currentEntry.DraftID,
			OperationID:    opID,
			Locale:         patch.Locale,
			ChangesJSON:    string(changesBytes),
			ClearJSON:      "[]",
		}); err != nil {
			return MigrationReport{}, err
		}
		report.Records[patch.RecordIndex].PendingRelations = false
		resolvedHashes[patch.RecordIndex] = patch.Hash
	}

	// Relation resolution can advance a draft after its initial write.
	records, err := loadExistingRecords(ctx, siteID)
	if err != nil {
		return MigrationReport{}, err
	}
	for index, result := range report.Records {
		hash, resolved := resolvedHashes[index]
		if index < start && !resolved {
			continue
		}
		if result.Action != "create" && result.Action != "update" {
			continue
		}
		record := records[recordKey(result.SourceType, result.SourceID, result.Locale)]
		if record.CurrentDraftID == "" {
			return MigrationReport{}, fmt.Errorf("missing imported draft for %s", result.SourceID)
		}
		values := db.Values{"last_draft_id": record.CurrentDraftID}
		if resolved {
			values["last_hash"] = hash
		}
		if _, err := db.Table("wp_migration_records").WhereEq("id", record.ID).Update(ctx, values); err != nil {
			return MigrationReport{}, err
		}
	}
	if report.Mode == "paused" {
		// Bind the next approval to the committed drafts, not the pre-import snapshot.
		plan.existing, err = loadExistingRecords(ctx, siteID)
		if err != nil {
			return MigrationReport{}, err
		}
		if err := plan.refreshPreview(); err != nil {
			return MigrationReport{}, err
		}
		report.Fingerprint = plan.preview.Fingerprint
		report.PlanID, err = nanoid.New()
		if err != nil {
			return MigrationReport{}, err
		}
	}
	if err := saveRunReport(ctx, siteID, report.Mode, scope.Actor, report); err != nil {
		return MigrationReport{}, err
	}
	return report, nil
}

func upsertMigratedRecord(ctx context.Context, siteID, sourceType, sourceID, locale, docID, hash string, exists bool, existingID string) error {
	now := date.Now(ctx).UTC()
	if exists && existingID != "" {
		_, err := db.Table("wp_migration_records").WhereEq("id", existingID).Update(ctx, db.Values{
			"document_id": docID,
			"last_hash":   hash,
			"updated_at":  now,
		})
		return err
	}
	id, err := nanoid.New()
	if err != nil {
		return err
	}
	return db.Table("wp_migration_records").Insert(ctx, db.Values{
		"id":          id,
		"site_id":     siteID,
		"source_type": sourceType,
		"source_id":   sourceID,
		"locale":      locale,
		"document_id": docID,
		"last_hash":   hash,
		"created_at":  now,
		"updated_at":  now,
	})
}

func saveRunReport(ctx context.Context, siteID, mode, actor string, report MigrationReport) error {
	runID, err := nanoid.New()
	if err != nil {
		return err
	}
	status := "completed"
	if mode == "paused" || mode == "cancelled" {
		status = mode
	} else if report.TotalRecords == report.ExcludedCount {
		status = "failed"
	} else if report.ErrorCount > 0 {
		if report.CreatedCount > 0 || report.UpdatedCount > 0 || report.SkippedCount > report.ExcludedCount {
			status = "partial"
		} else {
			status = "failed"
		}
	}
	reportJSON, _ := json.Marshal(report)
	now := date.Now(ctx).UTC()
	if err := db.Table("wp_migration_runs").Insert(ctx, db.Values{
		"id":            runID,
		"site_id":       siteID,
		"mode":          mode,
		"status":        status,
		"checkpoint":    report.TotalRecords,
		"created_count": report.CreatedCount,
		"updated_count": report.UpdatedCount,
		"skipped_count": report.SkippedCount,
		"error_count":   report.ErrorCount,
		"report_json":   string(reportJSON),
		"actor":         actor,
		"created_at":    now,
		"updated_at":    now,
	}); err != nil {
		return err
	}
	updateVals := db.Values{
		"last_report_json": string(reportJSON),
		"updated_at":       now,
	}
	if mode == "execute" && (report.CreatedCount > 0 || report.UpdatedCount > 0) {
		updateVals["status"] = "imported"
	}
	_, err = db.Table("wp_migration_sites").WhereEq("id", siteID).Update(ctx, updateVals)
	return err
}
