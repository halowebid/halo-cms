package media

import (
	"context"
	"sort"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

type ReferencedDocument struct {
	DocumentID string `json:"documentId"`
	TypeID     string `json:"typeId"`
	TypeKey    string `json:"typeKey"`
	Title      string `json:"title"`
	Status     string `json:"status"`
}

type UsageImpactReport struct {
	AffectedAssetCount  int                  `json:"affectedAssetCount"`
	AffectedAssetIDs    []string             `json:"affectedAssetIds"`
	TotalDocumentCount  int                  `json:"totalDocumentCount"`
	VisibleDocuments    []ReferencedDocument `json:"visibleDocuments"`
	HiddenDocumentCount int                  `json:"hiddenDocumentCount"`
}

type ReferencePage struct {
	AssetID    string               `json:"assetId"`
	Page       int                  `json:"page"`
	PageSize   int                  `json:"pageSize"`
	Total      int                  `json:"total"`
	Hidden     int                  `json:"hidden"`
	References []ReferencedDocument `json:"references"`
}

type mediaRefDetailRow struct {
	AssetID          string `db:"asset_id"`
	SourceDocumentID string `db:"source_document_id"`
	TypeID           string `db:"type_id"`
	TypeKey          string `db:"type_key"`
	Creator          string `db:"creator"`
	Locale           string `db:"locale"`
	Title            string `db:"title"`
	DocStatus        string `db:"doc_status"`
	DraftID          string `db:"draft_id"`
	PublishedID      string `db:"published_id"`
	RevisionID       string `db:"revision_id"`
}

func expandFolderTree(ctx context.Context, seedFolderIDs []string) ([]string, error) {
	if len(seedFolderIDs) == 0 {
		return nil, nil
	}
	folders, err := ListFolders(ctx)
	if err != nil {
		return nil, err
	}
	byParent := map[string][]string{}
	valid := map[string]bool{}
	for _, f := range folders {
		valid[f.ID] = true
		byParent[f.ParentID] = append(byParent[f.ParentID], f.ID)
	}
	seen := map[string]bool{}
	queue := make([]string, 0, len(seedFolderIDs))
	for _, id := range seedFolderIDs {
		id = strings.TrimSpace(id)
		if id != "" && valid[id] && !seen[id] {
			seen[id] = true
			queue = append(queue, id)
		}
	}
	for i := 0; i < len(queue); i++ {
		for _, child := range byParent[queue[i]] {
			if !seen[child] {
				seen[child] = true
				queue = append(queue, child)
			}
		}
	}
	return queue, nil
}

// UsageImpact deduplicates assets across direct file + folder + parent-folder selections and counts each
// referencing document once across locales, versions, and components, separating visible vs hidden counts (M03).
func UsageImpact(ctx context.Context, scope models.AccessScope, assetIDs, folderIDs []string) (UsageImpactReport, error) {
	assetSet := map[string]bool{}
	for _, id := range assetIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			assetSet[trimmed] = true
		}
	}
	expandedFolders, err := expandFolderTree(ctx, folderIDs)
	if err != nil {
		return UsageImpactReport{}, err
	}
	if len(expandedFolders) > 0 {
		rows, err := db.Table("media_assets").
			Select("id").
			WhereIn("folder_id", expandedFolders).
			Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return UsageImpactReport{}, err
		}
		for _, r := range rows {
			assetSet[r.ID] = true
		}
	}
	uniqueAssets := make([]string, 0, len(assetSet))
	for id := range assetSet {
		uniqueAssets = append(uniqueAssets, id)
	}
	sort.Strings(uniqueAssets)

	report := UsageImpactReport{
		AffectedAssetCount: len(uniqueAssets),
		AffectedAssetIDs:   uniqueAssets,
		VisibleDocuments:   []ReferencedDocument{},
	}
	if len(uniqueAssets) == 0 {
		return report, nil
	}

	docs, hidden, err := loadDeduplicatedAssetDocuments(ctx, scope, uniqueAssets)
	if err != nil {
		return UsageImpactReport{}, err
	}
	report.VisibleDocuments = docs
	report.HiddenDocumentCount = hidden
	report.TotalDocumentCount = len(docs) + hidden
	return report, nil
}

// ReferenceDetails returns filtered, searched, paginated references for one asset, ensuring unauthorized
// documents never disclose titles, status, or sort positions (M04).
func ReferenceDetails(ctx context.Context, scope models.AccessScope, assetID, statusFilter, search string, page, pageSize int) (ReferencePage, error) {
	if _, err := GetAsset(ctx, assetID); err != nil {
		return ReferencePage{}, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	docs, hidden, err := loadDeduplicatedAssetDocuments(ctx, scope, []string{assetID})
	if err != nil {
		return ReferencePage{}, err
	}
	statusFilter = strings.ToLower(strings.TrimSpace(statusFilter))
	searchNeedle := strings.ToLower(strings.TrimSpace(search))

	filtered := make([]ReferencedDocument, 0, len(docs))
	for _, doc := range docs {
		if statusFilter != "" && doc.Status != statusFilter {
			continue
		}
		if searchNeedle != "" && !strings.Contains(strings.ToLower(doc.Title), searchNeedle) {
			continue
		}
		filtered = append(filtered, doc)
	}
	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return ReferencePage{
		AssetID:    assetID,
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		Hidden:     hidden,
		References: filtered[start:end],
	}, nil
}

func loadDeduplicatedAssetDocuments(ctx context.Context, scope models.AccessScope, assetIDs []string) ([]ReferencedDocument, int, error) {
	rows, err := db.Table("revision_media_references as rmr").
		Join("documents as d", "d.id", "=", "rmr.source_document_id").
		Join("post_types as pt", "pt.id", "=", "d.type_id").
		Join("document_variants as dv", "dv.document_id", "=", "d.id").
		WhereIn("rmr.asset_id", assetIDs).
		Select(
			"rmr.asset_id",
			"rmr.source_document_id",
			"rmr.revision_id",
			"d.type_id",
			"pt.type_key",
			"d.creator",
			"dv.locale",
			"d.title",
			"d.status as doc_status",
			"dv.draft_id",
			"dv.published_id",
		).
		Get[mediaRefDetailRow](ctx)
	if err != nil {
		return nil, 0, err
	}

	type docAgg struct {
		ref          ReferencedDocument
		hasDraft     bool
		hasPub       bool
		draftDiffers bool
		accessible   bool
		scope        models.AccessScope
	}
	byDoc := map[string]*docAgg{}
	types := map[string]models.PostType{}
	for _, r := range rows {
		// Only count references that belong to a current draft or published variant pointer.
		isDraftRef := r.DraftID != "" && r.RevisionID == r.DraftID
		isPubRef := r.PublishedID != "" && r.RevisionID == r.PublishedID
		if !isDraftRef && !isPubRef {
			continue
		}
		if r.DocStatus == "in_trash" {
			continue
		}
		agg, ok := byDoc[r.SourceDocumentID]
		if !ok {
			title := r.Title
			readScope, allowed := scope.ForContentAction(r.TypeKey, "read")
			if allowed {
				readScope = readScope.ForCreator(r.Creator)
				pt, loaded := types[r.TypeID]
				if !loaded {
					pt, err = posttypes.Get(ctx, r.TypeID, true)
					if err != nil {
						return nil, 0, err
					}
					types[r.TypeID] = pt
				}
				if !readScope.CanReadDocumentTitle(pt) {
					title = ""
				}
			}
			agg = &docAgg{
				ref: ReferencedDocument{
					DocumentID: r.SourceDocumentID,
					TypeID:     r.TypeID,
					TypeKey:    r.TypeKey,
					Title:      title,
				},
				accessible: allowed && (!readScope.OwnContentOnly || r.Creator == readScope.Actor),
				scope:      readScope,
			}
			byDoc[r.SourceDocumentID] = agg
		}
		if isDraftRef {
			agg.hasDraft = true
		}
		if isPubRef {
			agg.hasPub = true
		}
		if r.PublishedID != "" && r.DraftID != r.PublishedID {
			agg.draftDiffers = true
		}
	}

	// Document titles are shared across locales, so every variant must be accessible.
	for _, r := range rows {
		if agg := byDoc[r.SourceDocumentID]; agg != nil && !agg.scope.CanAccessLocale(r.TypeKey, r.Locale) {
			agg.accessible = false
		}
	}

	visible := make([]ReferencedDocument, 0, len(byDoc))
	hidden := 0
	for _, agg := range byDoc {
		if !agg.accessible {
			hidden++
			continue
		}
		switch {
		case agg.hasPub && agg.draftDiffers:
			agg.ref.Status = "modified"
		case agg.hasPub:
			agg.ref.Status = "published"
		default:
			agg.ref.Status = "draft"
		}
		visible = append(visible, agg.ref)
	}
	sort.Slice(visible, func(i, j int) bool {
		ti := strings.ToLower(visible[i].Title)
		tj := strings.ToLower(visible[j].Title)
		if ti != tj {
			return ti < tj
		}
		return visible[i].DocumentID < visible[j].DocumentID
	})
	return visible, hidden, nil
}
