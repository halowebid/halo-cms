package entries

import (
	"context"
	"encoding/json"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

type InverseRelation struct {
	SourceCardinality string           `json:"sourceCardinality"`
	Key               string           `json:"key"`
	SourceTypeID      string           `json:"sourceTypeId"`
	FieldID           string           `json:"fieldId"`
	SourceLabel       string           `json:"sourceLabel"`
	SourcePlural      string           `json:"sourcePlural"`
	Cardinality       string           `json:"cardinality"`
	Options           []RelationOption `json:"options"`
	SelectedIDs       []string         `json:"selectedIds"`
}

func InverseOptions(ctx context.Context, scope models.AccessScope, targetTypeKey, targetDocumentID string) ([]InverseRelation, error) {
	type sourceType struct {
		ID         string `db:"id"`
		Definition string `db:"definition"`
	}
	rows, err := db.Table("post_types").
		Join("type_revisions", "type_revisions.id", "=", "post_types.active_id").
		WhereColumn("type_revisions.type_id", "=", "post_types.id").
		WhereEq("post_types.status", "active").
		Select("post_types.id", "type_revisions.definition").
		OrderBy("post_types.type_key").Get[sourceType](ctx)
	if err != nil {
		return nil, err
	}
	result := []InverseRelation{}
	for _, row := range rows {
		var source models.PostType
		if err := json.Unmarshal([]byte(row.Definition), &source); err != nil {
			return nil, err
		}
		readScope, allowed := scope.ForContentAction(source.Key, "read")
		if !allowed {
			continue
		}
		for _, field := range source.Fields {
			c := field.Constraints
			if field.Kind != "relation" || field.Localized || c == nil || c.TargetTypeKey != targetTypeKey || c.InverseKey == "" || (c.InverseCardinality != "one" && c.InverseCardinality != "many") || !scope.CanAccessField(source.Key, field.Key) || !scope.CanAccessField(targetTypeKey, c.InverseKey) {
				continue
			}
			q := db.Table("documents").WhereEq("type_id", row.ID).WhereEq("status", "draft")
			if readScope.OwnContentOnly {
				q = q.WhereEq("creator", readScope.Actor)
			}
			if readScope.ForCreator(readScope.Actor).CanReadDocumentTitle(source) && (readScope.OwnContentOnly || readScope.ForOtherCreators().CanReadDocumentTitle(source)) {
				q = q.OrderBy("title")
			}
			rows, err := q.Select("id", "title", "creator").OrderBy("id").Get[relationOptionRow](ctx)
			if err != nil {
				return nil, err
			}
			options := make([]RelationOption, 0, len(rows))
			for _, row := range rows {
				if !readScope.ForCreator(row.Creator).CanReadDocumentTitle(source) {
					row.Title = ""
				}
				options = append(options, RelationOption{ID: row.ID, Title: row.Title})
			}
			refs := db.Table("revision_references").
				Join("document_variants", "document_variants.draft_id", "=", "revision_references.revision_id").
				Join("documents", "documents.id", "=", "revision_references.source_document_id").
				WhereColumn("document_variants.document_id", "=", "documents.id").
				WhereEq("documents.type_id", row.ID).WhereEq("documents.status", "draft").
				WhereEq("revision_references.field_id", field.ID).
				WhereEq("revision_references.target_document_id", targetDocumentID)
			if readScope.OwnContentOnly {
				refs = refs.WhereEq("documents.creator", readScope.Actor)
			}
			selected, err := refs.Select("documents.id").OrderBy("documents.id").Get[RelationOption](ctx)
			if err != nil {
				return nil, err
			}
			ids := []string{}
			seen := map[string]bool{}
			for _, option := range selected {
				if !seen[option.ID] {
					ids = append(ids, option.ID)
					seen[option.ID] = true
				}
			}
			sourceCardinality := "one"
			if c.Cardinality == "many" {
				sourceCardinality = "many"
			}
			result = append(result, InverseRelation{
				Key: c.InverseKey, SourceTypeID: row.ID, FieldID: field.ID,
				SourceLabel: source.Label, SourcePlural: source.Plural,
				Cardinality: c.InverseCardinality, SourceCardinality: sourceCardinality,
				Options: options, SelectedIDs: ids,
			})
		}
	}
	return result, nil
}
