package entries

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/db"
)

type RelationOption struct {
	ID    string `db:"id" json:"id"`
	Title string `db:"title" json:"title"`
}

type relationOptionRow struct {
	ID      string `db:"id"`
	Title   string `db:"title"`
	Creator string `db:"creator"`
}

type InverseReference struct {
	DocumentID string `db:"document_id" json:"documentId"`
	TypeID     string `db:"type_id" json:"typeId"`
	Title      string `db:"title" json:"title"`
	TypePlural string `json:"typePlural"`
	Definition string `db:"definition" json:"-"`
	Creator    string `db:"creator" json:"-"`
}

type referenceRecord struct {
	FieldID          string
	Position         int
	TargetDocumentID string
}

type mediaReferenceRecord struct {
	FieldID  string
	Position int
	AssetID  string
	SHA256   string
}

type targetTypeRow struct {
	ID string `db:"id"`
}

func relationIDs(field models.Field, raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if field.Constraints.Cardinality == "many" {
		var ids []string
		if err := json.Unmarshal(raw, &ids); err != nil {
			return nil, err
		}
		return ids, nil
	}
	var id string
	if err := json.Unmarshal(raw, &id); err != nil {
		return nil, err
	}
	if id == "" {
		return nil, nil
	}
	return []string{id}, nil
}

func validateAndCollectReferences(ctx context.Context, scope models.AccessScope, fields []models.Field, values map[string]json.RawMessage) ([]referenceRecord, []mediaReferenceRecord, error) {
	refs := []referenceRecord{}
	mediaRefs := []mediaReferenceRecord{}
	fieldErrs := models.FieldErrors{}
	typeIDCache := map[string]string{}
	if err := collectReferencesScope(ctx, scope, fields, values, "", typeIDCache, &refs, &mediaRefs, fieldErrs); err != nil {
		return nil, nil, err
	}
	if len(fieldErrs) > 0 {
		return nil, nil, &models.ValidationError{Message: "Fix the highlighted fields and try again.", Fields: fieldErrs}
	}
	return refs, mediaRefs, nil
}

func collectReferencesScope(
	ctx context.Context,
	scope models.AccessScope,
	fields []models.Field,
	values map[string]json.RawMessage,
	prefix string,
	typeIDCache map[string]string,
	refs *[]referenceRecord,
	mediaRefs *[]mediaReferenceRecord,
	fieldErrs models.FieldErrors,
) error {
	for _, field := range fields {
		raw, ok := values[field.ID]
		if !ok || len(raw) == 0 || string(raw) == "null" {
			continue
		}
		path := joinPath(prefix, field.Key)
		switch field.Kind {
		case "relation":
			if field.Constraints == nil || field.Constraints.TargetTypeKey == "" {
				continue
			}
			var ids []string
			if field.Constraints.Cardinality == "many" {
				if json.Unmarshal(raw, &ids) != nil {
					continue
				}
			} else {
				var single string
				if json.Unmarshal(raw, &single) != nil || single == "" {
					continue
				}
				ids = []string{single}
			}
			targetTypeID, err := resolveTargetTypeID(ctx, field.Constraints.TargetTypeKey, typeIDCache)
			if err != nil {
				return err
			}
			targetScope, readable := scope.ForContentAction(field.Constraints.TargetTypeKey, "read")
			if targetTypeID == "" || !readable {
				fieldErrs.Add(path, fmt.Sprintf("Target post type %q is not available.", field.Constraints.TargetTypeKey))
				continue
			}
			for pos, targetID := range ids {
				q := db.Table("documents").
					WhereEq("id", targetID).
					WhereEq("type_id", targetTypeID).
					WhereEq("status", "draft")
				if targetScope.OwnContentOnly {
					q = q.WhereEq("creator", scope.Actor)
				}
				doc, err := q.First[document](ctx)
				if db.IsNotFound(err) {
					fieldErrs.Add(path, "Selected related entry was not found or is in trash.")
					break
				}
				if err != nil {
					return err
				}
				*refs = append(*refs, referenceRecord{
					FieldID:          field.ID,
					Position:         pos,
					TargetDocumentID: doc.ID,
				})
			}
		case "media":
			var ids []string
			if field.Constraints != nil && field.Constraints.Cardinality == "many" {
				if json.Unmarshal(raw, &ids) != nil {
					continue
				}
			} else {
				var single string
				if json.Unmarshal(raw, &single) != nil || single == "" {
					continue
				}
				ids = []string{single}
			}
			var allowedKinds []string
			if field.Constraints != nil {
				allowedKinds = field.Constraints.MediaKinds
			}
			for pos, assetID := range ids {
				asset, err := mediaactions.GetAsset(ctx, assetID)
				if err == models.ErrNotFound {
					fieldErrs.Add(path, "Selected media asset was not found.")
					break
				}
				if err != nil {
					return err
				}
				if len(allowedKinds) > 0 {
					kind := "file"
					if asset.IsImage {
						kind = "image"
					}
					if !slices.Contains(allowedKinds, kind) {
						fieldErrs.Add(path, fmt.Sprintf("Selected asset %q does not match allowed media types.", asset.Name))
						break
					}
				}
				*mediaRefs = append(*mediaRefs, mediaReferenceRecord{
					FieldID:  field.ID,
					Position: pos,
					AssetID:  asset.ID,
					SHA256:   asset.SHA256,
				})
			}
		case "richtext":
			for pos, assetID := range collectRichTextAssetIDs(raw) {
				asset, err := mediaactions.GetAsset(ctx, assetID)
				if err == models.ErrNotFound {
					fieldErrs.Add(path, "Embedded image asset was not found.")
					break
				}
				if err != nil {
					return err
				}
				if !asset.IsImage {
					fieldErrs.Add(path, fmt.Sprintf("Embedded asset %q is not an image.", asset.Name))
					break
				}
				*mediaRefs = append(*mediaRefs, mediaReferenceRecord{
					FieldID:  field.ID,
					Position: pos,
					AssetID:  asset.ID,
					SHA256:   asset.SHA256,
				})
			}
		case "group":
			var nested map[string]json.RawMessage
			if json.Unmarshal(raw, &nested) == nil && nested != nil {
				if err := collectReferencesScope(ctx, scope, field.Fields, nested, path, typeIDCache, refs, mediaRefs, fieldErrs); err != nil {
					return err
				}
			}
		case "repeater":
			var rows []repeaterRow
			if json.Unmarshal(raw, &rows) == nil {
				for _, row := range rows {
					if err := collectReferencesScope(ctx, scope, field.Fields, row.Values, joinPath(path, row.ID), typeIDCache, refs, mediaRefs, fieldErrs); err != nil {
						return err
					}
				}
			}
		case "flexible":
			var blocks []flexibleBlock
			if json.Unmarshal(raw, &blocks) == nil {
				layoutByKey := make(map[string]models.FieldLayout, len(field.Layouts))
				for _, l := range field.Layouts {
					layoutByKey[l.Key] = l
				}
				for _, block := range blocks {
					if layout, ok := layoutByKey[block.Layout]; ok {
						if err := collectReferencesScope(ctx, scope, layout.Fields, block.Values, joinPath(path, block.ID), typeIDCache, refs, mediaRefs, fieldErrs); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	return nil
}

func resolveTargetTypeID(ctx context.Context, typeKey string, cache map[string]string) (string, error) {
	if id, ok := cache[typeKey]; ok {
		return id, nil
	}
	row, err := db.Table("post_types").WhereEq("type_key", typeKey).First[targetTypeRow](ctx)
	if db.IsNotFound(err) {
		cache[typeKey] = ""
		return "", nil
	}
	if err != nil {
		return "", err
	}
	cache[typeKey] = row.ID
	return row.ID, nil
}

func writeRevisionReferences(ctx context.Context, revisionID, sourceDocumentID string, refs []referenceRecord, mediaRefs []mediaReferenceRecord) error {
	for _, ref := range refs {
		refID, err := nanoid.New()
		if err != nil {
			return err
		}
		if err := db.Table("revision_references").Insert(ctx, db.Values{
			"id":                 refID,
			"revision_id":        revisionID,
			"source_document_id": sourceDocumentID,
			"field_id":           ref.FieldID,
			"position":           ref.Position,
			"target_document_id": ref.TargetDocumentID,
		}); err != nil {
			return err
		}
	}
	for _, ref := range mediaRefs {
		refID, err := nanoid.New()
		if err != nil {
			return err
		}
		if err := db.Table("revision_media_references").Insert(ctx, db.Values{
			"id":                 refID,
			"revision_id":        revisionID,
			"source_document_id": sourceDocumentID,
			"field_id":           ref.FieldID,
			"position":           ref.Position,
			"asset_id":           ref.AssetID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func hasMediaField(fields []models.Field) bool {
	for _, field := range fields {
		if field.Kind == "media" || field.Kind == "markdown" || (field.Kind == "richtext" && presetFor(field.Constraints) != "compact") {
			return true
		}
		if hasMediaField(field.Fields) {
			return true
		}
		for _, layout := range field.Layouts {
			if hasMediaField(layout.Fields) {
				return true
			}
		}
	}
	return false
}

func MediaOptions(ctx context.Context, scope models.AccessScope, fields []models.Field) ([]models.MediaAsset, error) {
	if !hasMediaField(fields) {
		return []models.MediaAsset{}, nil
	}
	return mediaactions.ListVisibleAssets(ctx, scope, "", "", "")
}

func RelationOptions(ctx context.Context, scope models.AccessScope, fields []models.Field) (map[string][]RelationOption, error) {
	result := map[string][]RelationOption{}
	typeIDCache := map[string]string{}
	optionsByType := map[string][]RelationOption{}
	if err := loadRelationOptionsScope(ctx, scope, fields, typeIDCache, optionsByType, result); err != nil {
		return nil, err
	}
	return result, nil
}

func loadRelationOptionsScope(
	ctx context.Context,
	scope models.AccessScope,
	fields []models.Field,
	typeIDCache map[string]string,
	optionsByType map[string][]RelationOption,
	result map[string][]RelationOption,
) error {
	for _, field := range fields {
		switch field.Kind {
		case "relation":
			if field.Constraints == nil || field.Constraints.TargetTypeKey == "" {
				continue
			}
			targetKey := field.Constraints.TargetTypeKey
			readScope, allowed := scope.ForContentAction(targetKey, "read")
			if !allowed {
				result[field.ID] = []RelationOption{}
				continue
			}
			if cached, ok := optionsByType[targetKey]; ok {
				result[field.ID] = cached
				continue
			}
			typeID, err := resolveTargetTypeID(ctx, targetKey, typeIDCache)
			if err != nil {
				return err
			}
			if typeID == "" {
				optionsByType[targetKey] = []RelationOption{}
				result[field.ID] = []RelationOption{}
				continue
			}
			pt, err := posttypes.Get(ctx, typeID, true)
			if err == models.ErrNotFound {
				optionsByType[targetKey] = []RelationOption{}
				result[field.ID] = []RelationOption{}
				continue
			}
			if err != nil {
				return err
			}
			q := db.Table("documents").
				WhereEq("type_id", typeID).
				WhereEq("status", "draft")
			if readScope.OwnContentOnly {
				q = q.WhereEq("creator", readScope.Actor)
			}
			if readScope.ForCreator(readScope.Actor).CanReadDocumentTitle(pt) && (readScope.OwnContentOnly || readScope.ForOtherCreators().CanReadDocumentTitle(pt)) {
				q = q.OrderBy("title")
			}
			rows, err := q.Select("id", "title", "creator").
				OrderBy("id").
				Limit(200).
				Get[relationOptionRow](ctx)
			if err != nil {
				return err
			}
			options := make([]RelationOption, 0, len(rows))
			for _, row := range rows {
				if !readScope.ForCreator(row.Creator).CanReadDocumentTitle(pt) {
					row.Title = ""
				}
				options = append(options, RelationOption{ID: row.ID, Title: row.Title})
			}
			optionsByType[targetKey] = options
			result[field.ID] = options
		case "group", "repeater":
			if err := loadRelationOptionsScope(ctx, scope, field.Fields, typeIDCache, optionsByType, result); err != nil {
				return err
			}
		case "flexible":
			for _, layout := range field.Layouts {
				if err := loadRelationOptionsScope(ctx, scope, layout.Fields, typeIDCache, optionsByType, result); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func InverseReferences(ctx context.Context, scope models.AccessScope, documentID string) ([]InverseReference, error) {
	q := db.Table("revision_references").
		Join("document_variants", "document_variants.draft_id", "=", "revision_references.revision_id").
		Join("documents", "documents.id", "=", "revision_references.source_document_id").
		Join("post_types", "post_types.id", "=", "documents.type_id").
		Join("type_revisions", "type_revisions.id", "=", "post_types.active_id").
		WhereEq("revision_references.target_document_id", documentID).
		WhereEq("documents.status", "draft")
	rows, err := q.Select("documents.id as document_id", "documents.type_id", "documents.title", "documents.creator", "type_revisions.definition").
		OrderByDesc("documents.updated_at").
		OrderBy("documents.id").
		Limit(50).
		Get[InverseReference](ctx)
	if err != nil {
		return nil, err
	}
	dedup := make([]InverseReference, 0, len(rows))
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.DocumentID] {
			continue
		}
		var def models.PostType
		if json.Unmarshal([]byte(row.Definition), &def) != nil {
			continue
		}
		readScope, allowed := scope.ForContentAction(def.Key, "read")
		if !allowed || (readScope.OwnContentOnly && row.Creator != readScope.Actor) {
			continue
		}
		if !readScope.ForCreator(row.Creator).CanReadDocumentTitle(def) {
			row.Title = ""
		}
		row.TypePlural = def.Plural
		seen[row.DocumentID] = true
		dedup = append(dedup, row)
	}
	return dedup, nil
}
