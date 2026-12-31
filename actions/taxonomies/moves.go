package taxonomies

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type TermMoveImpact struct {
	ID            string   `json:"id"`
	OldBreadcrumb string   `json:"oldBreadcrumb"`
	NewBreadcrumb string   `json:"newBreadcrumb"`
	ArchivePath   string   `json:"archivePath"`
	DocumentIDs   []string `json:"documentIds"`
	MenuIDs       []string `json:"menuIds"`
	PriorPaths    []string `json:"priorPaths"`
}

type MoveImpact struct {
	Terms []TermMoveImpact `json:"terms"`
}

type MergeImpact struct {
	Source               TermMoveImpact `json:"source"`
	Target               TermMoveImpact `json:"target"`
	DescendantIDs        []string       `json:"descendantIds"`
	DuplicateRevisionIDs []string       `json:"duplicateRevisionIds"`
}

type impactAssignment struct {
	TermID     string `db:"term_id"`
	RevisionID string `db:"revision_id"`
	DocumentID string `db:"document_id"`
}
type impactMenu struct {
	ID        string `db:"id"`
	ItemsJSON string `db:"items_json"`
}
type impactRedirect struct {
	SourcePath string `db:"source_path"`
	TargetURL  string `db:"target_url"`
}

func PreviewTermMove(ctx context.Context, scope models.AccessScope, vocabularyID, termID, parentID string) (MoveImpact, error) {
	if !scope.FullAdmin {
		return MoveImpact{}, models.ErrForbidden
	}
	v, terms, err := moveTree(ctx, vocabularyID, false)
	if err != nil {
		return MoveImpact{}, err
	}
	return moveImpact(ctx, v, terms, termID, parentID)
}

func MoveTerm(ctx context.Context, scope models.AccessScope, vocabularyID, termID, parentID string) error {
	if !scope.FullAdmin {
		return models.ErrForbidden
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		v, terms, err := moveTree(ctx, vocabularyID, true)
		if err != nil {
			return err
		}
		impact, err := moveImpact(ctx, v, terms, termID, parentID)
		if err != nil {
			return err
		}
		byID := make(map[string]Term, len(terms))
		for _, term := range terms {
			byID[term.ID] = term
		}
		depth := 1
		if parentID != "" {
			depth = byID[parentID].Depth + 1
		}
		delta := depth - byID[termID].Depth
		for _, item := range impact.Terms {
			values := db.Values{"depth": byID[item.ID].Depth + delta, "updated_at": date.Now(ctx).UTC()}
			if item.ID == termID {
				values["parent_id"] = parentID
			}
			if _, err := db.Table("taxonomy_terms").WhereEq("id", item.ID).WhereEq("vocabulary_id", vocabularyID).Update(ctx, values); err != nil {
				return err
			}
		}
		return nil
	})
	if db.IsUniqueViolation(err) {
		return fmt.Errorf("%w: term slug already exists in this branch", models.ErrConflict)
	}
	return err
}

func PreviewTermMerge(ctx context.Context, scope models.AccessScope, vocabularyID, sourceID, targetID string) (MergeImpact, error) {
	if !scope.FullAdmin {
		return MergeImpact{}, models.ErrForbidden
	}
	v, terms, err := moveTree(ctx, vocabularyID, false)
	if err != nil {
		return MergeImpact{}, err
	}
	if sourceID == targetID {
		return MergeImpact{}, fmt.Errorf("%w: choose a different survivor", models.ErrInvalid)
	}
	byID := make(map[string]Term, len(terms))
	for _, term := range terms {
		byID[term.ID] = term
	}
	source, ok := byID[sourceID]
	if !ok {
		return MergeImpact{}, models.ErrNotFound
	}
	target, ok := byID[targetID]
	if !ok {
		return MergeImpact{}, fmt.Errorf("%w: survivor is not in this vocabulary", models.ErrInvalid)
	}
	sourcePath, err := breadcrumb(byID, sourceID)
	if err != nil {
		return MergeImpact{}, err
	}
	targetPath, err := breadcrumb(byID, targetID)
	if err != nil {
		return MergeImpact{}, err
	}
	ids := descendants(terms, sourceID)
	for _, id := range ids {
		if id == targetID {
			return MergeImpact{}, fmt.Errorf("%w: survivor is a descendant", models.ErrInvalid)
		}
	}
	sourceImpact, err := termImpact(ctx, v, source, sourcePath, sourcePath)
	if err != nil {
		return MergeImpact{}, err
	}
	targetImpact, err := termImpact(ctx, v, target, targetPath, targetPath)
	if err != nil {
		return MergeImpact{}, err
	}
	assignments, err := db.Table("term_assignments").Select("term_id", "revision_id").WhereIn("term_id", []string{sourceID, targetID}).Get[impactAssignment](ctx)
	if err != nil {
		return MergeImpact{}, err
	}
	sourceRevisions := map[string]bool{}
	for _, row := range assignments {
		if row.TermID == sourceID {
			sourceRevisions[row.RevisionID] = true
		}
	}
	duplicates := []string{}
	for _, row := range assignments {
		if row.TermID == targetID && sourceRevisions[row.RevisionID] {
			duplicates = append(duplicates, row.RevisionID)
		}
	}
	sort.Strings(duplicates)
	return MergeImpact{Source: sourceImpact, Target: targetImpact, DescendantIDs: ids[1:], DuplicateRevisionIDs: duplicates}, nil
}

type mergeAssignmentRow struct {
	TermID     string `db:"term_id"`
	RevisionID string `db:"revision_id"`
	IsPrimary  bool   `db:"is_primary"`
}

type mergeAffectedDocRow struct {
	DocumentID string `db:"document_id"`
	Creator    string `db:"creator"`
	TypeID     string `db:"type_id"`
}

// MergeTerm merges sourceID into targetID, keeping one edge per document revision,
// preserving a valid primary term when either merged edge was primary, re-parenting
// descendants, and stopping with ErrForbidden if any affected record is unauthorized (B23).
func MergeTerm(ctx context.Context, scope models.AccessScope, vocabularyID, sourceID, targetID string) (MergeImpact, error) {
	if !scope.FullAdmin && !scope.CanPublishContent {
		return MergeImpact{}, models.ErrForbidden
	}
	if sourceID == targetID {
		return MergeImpact{}, fmt.Errorf("%w: choose a different survivor", models.ErrInvalid)
	}
	var impact MergeImpact
	err := db.Transaction(ctx, func(ctx context.Context) error {
		v, terms, err := moveTree(ctx, vocabularyID, true)
		if err != nil {
			return err
		}
		byID := make(map[string]Term, len(terms))
		for _, term := range terms {
			byID[term.ID] = term
		}
		source, ok := byID[sourceID]
		if !ok {
			return models.ErrNotFound
		}
		target, ok := byID[targetID]
		if !ok {
			return fmt.Errorf("%w: survivor is not in this vocabulary", models.ErrInvalid)
		}
		ids := descendants(terms, sourceID)
		for _, id := range ids {
			if id == targetID {
				return fmt.Errorf("%w: survivor is a descendant", models.ErrInvalid)
			}
		}
		// Check authorization on every document affected by merging sourceID (B23).
		affectedDocs, err := db.Table("term_assignments").
			Join("content_revisions", "content_revisions.id", "=", "term_assignments.revision_id").
			Join("document_variants", "document_variants.id", "=", "content_revisions.variant_id").
			Join("documents", "documents.id", "=", "document_variants.document_id").
			WhereEq("term_assignments.term_id", sourceID).
			Select("documents.id as document_id", "documents.creator", "documents.type_id").
			Get[mergeAffectedDocRow](ctx)
		if err != nil {
			return err
		}
		typeKeys := map[string]string{}
		for _, doc := range affectedDocs {
			typeKey, cached := typeKeys[doc.TypeID]
			if !cached {
				pt, ptErr := posttypes.Get(ctx, doc.TypeID, true)
				if ptErr != nil {
					return ptErr
				}
				typeKey = pt.Key
				typeKeys[doc.TypeID] = typeKey
			}
			if !scope.CanAccessType(typeKey) || (scope.OwnContentOnly && doc.Creator != scope.Actor) {
				return models.ErrForbidden
			}
		}
		// Check child depth & sibling slug collisions before mutating.
		depthDelta := target.Depth - source.Depth
		for _, descID := range ids[1:] {
			if byID[descID].Depth+depthDelta > v.MaxDepth {
				return fmt.Errorf("%w: maximum depth exceeded", models.ErrInvalid)
			}
		}
		for _, term := range terms {
			if term.ParentID != sourceID {
				continue
			}
			for _, sibling := range terms {
				if sibling.ID != term.ID && sibling.ParentID == targetID && sibling.Slug == term.Slug {
					return fmt.Errorf("%w: term slug already exists under survivor", models.ErrConflict)
				}
			}
		}

		sourcePath, err := breadcrumb(byID, sourceID)
		if err != nil {
			return err
		}
		targetPath, err := breadcrumb(byID, targetID)
		if err != nil {
			return err
		}
		sourceImpact, err := termImpact(ctx, v, source, sourcePath, sourcePath)
		if err != nil {
			return err
		}
		targetImpact, err := termImpact(ctx, v, target, targetPath, targetPath)
		if err != nil {
			return err
		}

		assignments, err := db.Table("term_assignments").
			Select("term_id", "revision_id", "is_primary").
			WhereIn("term_id", []string{sourceID, targetID}).
			Get[mergeAssignmentRow](ctx)
		if err != nil {
			return err
		}
		targetRevs := map[string]mergeAssignmentRow{}
		var sourceRows []mergeAssignmentRow
		for _, row := range assignments {
			if row.TermID == targetID {
				targetRevs[row.RevisionID] = row
			} else if row.TermID == sourceID {
				sourceRows = append(sourceRows, row)
			}
		}
		duplicates := []string{}
		for _, row := range sourceRows {
			if targetRow, hasTarget := targetRevs[row.RevisionID]; hasTarget {
				duplicates = append(duplicates, row.RevisionID)
				if _, err := db.Table("term_assignments").
					WhereEq("revision_id", row.RevisionID).
					WhereEq("term_id", sourceID).
					Delete(ctx); err != nil {
					return err
				}
				if row.IsPrimary && !targetRow.IsPrimary {
					if _, err := db.Table("term_assignments").
						WhereEq("revision_id", row.RevisionID).
						WhereEq("term_id", targetID).
						Update(ctx, db.Values{"is_primary": true}); err != nil {
						return err
					}
				}
			} else {
				if _, err := db.Table("term_assignments").
					WhereEq("revision_id", row.RevisionID).
					WhereEq("term_id", sourceID).
					Update(ctx, db.Values{"term_id": targetID}); err != nil {
					return err
				}
			}
		}
		sort.Strings(duplicates)

		now := date.Now(ctx).UTC()
		for _, descID := range ids[1:] {
			term := byID[descID]
			vals := db.Values{"depth": term.Depth + depthDelta, "updated_at": now}
			if term.ParentID == sourceID {
				vals["parent_id"] = targetID
			}
			if _, err := db.Table("taxonomy_terms").WhereEq("id", descID).WhereEq("vocabulary_id", vocabularyID).Update(ctx, vals); err != nil {
				return err
			}
		}
		if _, err := db.Table("taxonomy_terms").WhereEq("id", sourceID).WhereEq("vocabulary_id", vocabularyID).Delete(ctx); err != nil {
			return err
		}
		impact = MergeImpact{
			Source:               sourceImpact,
			Target:               targetImpact,
			DescendantIDs:        ids[1:],
			DuplicateRevisionIDs: duplicates,
		}
		return nil
	})
	if db.IsUniqueViolation(err) {
		return MergeImpact{}, fmt.Errorf("%w: term slug already exists under survivor", models.ErrConflict)
	}
	return impact, err
}

func moveTree(ctx context.Context, vocabularyID string, lock bool) (Vocabulary, []Term, error) {
	query := db.Table("vocabularies").WhereEq("id", vocabularyID)
	if lock {
		query = query.LockForUpdate()
	}
	v, err := query.First[Vocabulary](ctx)
	if db.IsNotFound(err) {
		return Vocabulary{}, nil, models.ErrNotFound
	}
	if err != nil {
		return Vocabulary{}, nil, err
	}
	terms, err := db.Table("taxonomy_terms").WhereEq("vocabulary_id", vocabularyID).OrderBy("id").Get[Term](ctx)
	return v, terms, err
}

func moveImpact(ctx context.Context, v Vocabulary, terms []Term, termID, parentID string) (MoveImpact, error) {
	byID := make(map[string]Term, len(terms))
	for _, term := range terms {
		byID[term.ID] = term
	}
	root, ok := byID[termID]
	if !ok {
		return MoveImpact{}, models.ErrNotFound
	}
	parentDepth := 0
	if parentID != "" {
		parent, ok := byID[parentID]
		if !ok {
			return MoveImpact{}, fmt.Errorf("%w: parent is not in this vocabulary", models.ErrInvalid)
		}
		parentDepth = parent.Depth
	}
	ids := descendants(terms, termID)
	for _, id := range ids {
		if id == parentID {
			return MoveImpact{}, fmt.Errorf("%w: parent would create a cycle", models.ErrInvalid)
		}
	}
	for _, term := range terms {
		if term.ID != root.ID && term.ParentID == parentID && term.Slug == root.Slug {
			return MoveImpact{}, fmt.Errorf("%w: term slug already exists in this branch", models.ErrConflict)
		}
	}
	parentPath := ""
	if parentID != "" {
		var err error
		parentPath, err = breadcrumb(byID, parentID)
		if err != nil {
			return MoveImpact{}, err
		}
	}
	result := MoveImpact{Terms: make([]TermMoveImpact, 0, len(ids))}
	for _, id := range ids {
		term := byID[id]
		if term.Depth-root.Depth+parentDepth+1 > v.MaxDepth {
			return MoveImpact{}, fmt.Errorf("%w: maximum depth exceeded", models.ErrInvalid)
		}
		oldPath, err := breadcrumb(byID, id)
		if err != nil {
			return MoveImpact{}, err
		}
		oldRoot, err := breadcrumb(byID, root.ID)
		if err != nil {
			return MoveImpact{}, err
		}
		newRoot := root.Name
		if parentPath != "" {
			newRoot = parentPath + " / " + root.Name
		}
		newPath := newRoot + strings.TrimPrefix(oldPath, oldRoot)
		item, err := termImpact(ctx, v, term, oldPath, newPath)
		if err != nil {
			return MoveImpact{}, err
		}
		result.Terms = append(result.Terms, item)
	}
	return result, nil
}

func descendants(terms []Term, root string) []string {
	ids := []string{root}
	seen := map[string]bool{root: true}
	for i := 0; i < len(ids); i++ {
		for _, term := range terms {
			if term.ParentID == ids[i] && !seen[term.ID] {
				seen[term.ID] = true
				ids = append(ids, term.ID)
			}
		}
	}
	return ids
}

func breadcrumb(terms map[string]Term, id string) (string, error) {
	names := []string{}
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			return "", fmt.Errorf("%w: existing taxonomy cycle", models.ErrInvalid)
		}
		seen[id] = true
		term, ok := terms[id]
		if !ok {
			return "", fmt.Errorf("%w: missing taxonomy parent", models.ErrInvalid)
		}
		names = append(names, term.Name)
		id = term.ParentID
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	return strings.Join(names, " / "), nil
}

func termImpact(ctx context.Context, v Vocabulary, term Term, oldPath, newPath string) (TermMoveImpact, error) {
	path := "/archive/" + v.Key + "/" + term.ID
	result := TermMoveImpact{ID: term.ID, OldBreadcrumb: oldPath, NewBreadcrumb: newPath, ArchivePath: path, DocumentIDs: []string{}, MenuIDs: []string{}, PriorPaths: []string{}}
	rows, err := db.Table("term_assignments").Join("content_revisions", "content_revisions.id", "=", "term_assignments.revision_id").Join("document_variants", "document_variants.id", "=", "content_revisions.variant_id").WhereEq("term_assignments.term_id", term.ID).Select("document_variants.document_id").Get[impactAssignment](ctx)
	if err != nil {
		return result, err
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if !seen[row.DocumentID] {
			seen[row.DocumentID] = true
			result.DocumentIDs = append(result.DocumentIDs, row.DocumentID)
		}
	}
	sort.Strings(result.DocumentIDs)
	menus, err := db.Table("site_menus").Select("id", "items_json").Get[impactMenu](ctx)
	if err != nil {
		return result, err
	}
	for _, menu := range menus {
		var items []models.MenuItem
		if err := json.Unmarshal([]byte(menu.ItemsJSON), &items); err != nil {
			return result, err
		}
		for _, item := range items {
			if item.URL == path {
				result.MenuIDs = append(result.MenuIDs, menu.ID)
				break
			}
		}
	}
	sort.Strings(result.MenuIDs)
	redirects, err := db.Table("site_redirects").Select("source_path", "target_url").WhereEq("target_url", path).Get[impactRedirect](ctx)
	if err != nil {
		return result, err
	}
	for _, redirect := range redirects {
		result.PriorPaths = append(result.PriorPaths, redirect.SourcePath)
	}
	sort.Strings(result.PriorPaths)
	return result, nil
}
