package posttypes

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/models"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type schemaFolderRow struct {
	ID       string `db:"id"`
	Name     string `db:"name"`
	ParentID string `db:"parent_id"`
}

type layoutRow struct {
	TypeID               string    `db:"type_id"`
	ListColumnsJSON      string    `db:"list_columns_json"`
	DefaultSort          string    `db:"default_sort"`
	PageSize             int       `db:"page_size"`
	RelationDisplayField string    `db:"relation_display_field"`
	FieldWidthsJSON      string    `db:"field_widths_json"`
	UpdatedBy            string    `db:"updated_by"`
	UpdatedAt            time.Time `db:"updated_at"`
}

func ListFolders(ctx context.Context) ([]models.SchemaFolder, error) {
	rows, err := db.Table("schema_folders").
		Select("id", "name", "parent_id").
		OrderBy("name").OrderBy("id").
		Get[schemaFolderRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.SchemaFolder, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.SchemaFolder{ID: r.ID, Name: r.Name, ParentID: r.ParentID})
	}
	return out, nil
}

func hasSiblingNameCollision(ctx context.Context, parentID, name, excludeID string) (bool, error) {
	rows, err := db.Table("schema_folders").
		Select("id", "name", "parent_id").
		WhereEq("parent_id", parentID).
		Get[schemaFolderRow](ctx)
	if err != nil {
		return false, err
	}
	needle := strings.ToLower(strings.TrimSpace(name))
	for _, r := range rows {
		if r.ID == excludeID {
			continue
		}
		if strings.ToLower(strings.TrimSpace(r.Name)) == needle {
			return true, nil
		}
	}
	return false, nil
}

func CreateFolder(ctx context.Context, name, parentID string) (models.SchemaFolder, error) {
	name = strings.TrimSpace(name)
	parentID = strings.TrimSpace(parentID)
	if name == "" || len(name) > 120 {
		return models.SchemaFolder{}, &models.ValidationError{
			Message: "Folder name is required.",
			Fields:  map[string][]string{"name": {"Enter a folder name up to 120 characters."}},
		}
	}
	if parentID != "" {
		exists, err := db.Table("schema_folders").WhereEq("id", parentID).Exists(ctx)
		if err != nil {
			return models.SchemaFolder{}, err
		}
		if !exists {
			return models.SchemaFolder{}, &models.ValidationError{
				Message: "Parent folder was not found.",
				Fields:  map[string][]string{"parentId": {"Choose an existing parent folder."}},
			}
		}
	}
	collision, err := hasSiblingNameCollision(ctx, parentID, name, "")
	if err != nil {
		return models.SchemaFolder{}, err
	}
	if collision {
		return models.SchemaFolder{}, &models.ValidationError{
			Message: "A sibling folder with the same name already exists.",
			Fields:  map[string][]string{"name": {"Folder names must be unique (case-insensitive) within the same parent."}},
		}
	}
	id, err := gonanoid.New()
	if err != nil {
		return models.SchemaFolder{}, err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("schema_folders").Insert(ctx, db.Values{
		"id":         id,
		"name":       name,
		"parent_id":  parentID,
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		return models.SchemaFolder{}, err
	}
	return models.SchemaFolder{ID: id, Name: name, ParentID: parentID}, nil
}

func MoveFolder(ctx context.Context, folderID, newParentID string) (models.SchemaFolder, error) {
	newParentID = strings.TrimSpace(newParentID)
	row, err := db.Table("schema_folders").Select("id", "name", "parent_id").WhereEq("id", folderID).First[schemaFolderRow](ctx)
	if db.IsNotFound(err) {
		return models.SchemaFolder{}, models.ErrNotFound
	}
	if err != nil {
		return models.SchemaFolder{}, err
	}
	if newParentID == folderID {
		return models.SchemaFolder{}, &models.ValidationError{
			Message: "A folder cannot be moved inside itself.",
			Fields:  map[string][]string{"parentId": {"Select a different parent folder."}},
		}
	}
	if newParentID != "" {
		all, err := ListFolders(ctx)
		if err != nil {
			return models.SchemaFolder{}, err
		}
		parentOf := make(map[string]string, len(all))
		exists := false
		for _, f := range all {
			parentOf[f.ID] = f.ParentID
			if f.ID == newParentID {
				exists = true
			}
		}
		if !exists {
			return models.SchemaFolder{}, &models.ValidationError{
				Message: "Destination parent folder was not found.",
				Fields:  map[string][]string{"parentId": {"Choose an existing parent folder."}},
			}
		}
		cur := newParentID
		for cur != "" {
			if cur == folderID {
				return models.SchemaFolder{}, &models.ValidationError{
					Message: "A folder cannot be moved into one of its descendants.",
					Fields:  map[string][]string{"parentId": {"Circular folder nesting is not allowed."}},
				}
			}
			cur = parentOf[cur]
		}
	}
	collision, err := hasSiblingNameCollision(ctx, newParentID, row.Name, folderID)
	if err != nil {
		return models.SchemaFolder{}, err
	}
	if collision {
		return models.SchemaFolder{}, &models.ValidationError{
			Message: "Destination already contains a folder with the same name.",
			Fields:  map[string][]string{"parentId": {"Case-only sibling collision blocked without altering children."}},
		}
	}
	if _, err := db.Table("schema_folders").WhereEq("id", folderID).Update(ctx, db.Values{
		"parent_id":  newParentID,
		"updated_at": date.Now(ctx).UTC(),
	}); err != nil {
		return models.SchemaFolder{}, err
	}
	return models.SchemaFolder{ID: row.ID, Name: row.Name, ParentID: newParentID}, nil
}

func MoveTypeToFolder(ctx context.Context, typeID, folderID string) error {
	folderID = strings.TrimSpace(folderID)
	if _, err := loadType(ctx, typeID); err != nil {
		return err
	}
	if folderID != "" {
		exists, err := db.Table("schema_folders").WhereEq("id", folderID).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return &models.ValidationError{
				Message: "Target schema folder was not found.",
				Fields:  map[string][]string{"folderId": {"Choose an existing schema folder."}},
			}
		}
	}
	_, err := db.Table("post_types").WhereEq("id", typeID).Update(ctx, db.Values{
		"folder_id":  folderID,
		"updated_at": date.Now(ctx).UTC(),
	})
	return err
}

func TypeFolderID(ctx context.Context, typeID string) (string, error) {
	row, err := db.Table("post_types").Select("folder_id").WhereEq("id", typeID).First[struct {
		FolderID string `db:"folder_id"`
	}](ctx)
	if db.IsNotFound(err) {
		return "", models.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return row.FolderID, nil
}

// DeleteFolder removes a schema folder. Non-recursive deletion preserves child folders and types by reparenting them;
// recursive deletion removes the folder subtree and moves any types back to the parent folder (or root) without data loss (D02).
func DeleteFolder(ctx context.Context, folderID string, recursive bool) (int, error) {
	deletedCount := 0
	err := db.Transaction(ctx, func(ctx context.Context) error {
		target, err := db.Table("schema_folders").Select("id", "name", "parent_id").WhereEq("id", folderID).First[schemaFolderRow](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		now := date.Now(ctx).UTC()
		if !recursive {
			// Check for case-only name collision when lifting direct children into target.ParentID.
			children, err := db.Table("schema_folders").Select("id", "name", "parent_id").WhereEq("parent_id", folderID).Get[schemaFolderRow](ctx)
			if err != nil {
				return err
			}
			for _, child := range children {
				collision, err := hasSiblingNameCollision(ctx, target.ParentID, child.Name, target.ID)
				if err != nil {
					return err
				}
				if collision {
					return &models.ValidationError{
						Message: "Cannot remove folder because a child name collides in the parent folder.",
						Fields:  map[string][]string{"folderId": {"Rename colliding sibling folder first."}},
					}
				}
			}
			if _, err := db.Table("schema_folders").WhereEq("parent_id", folderID).Update(ctx, db.Values{
				"parent_id":  target.ParentID,
				"updated_at": now,
			}); err != nil {
				return err
			}
			if _, err := db.Table("post_types").WhereEq("folder_id", folderID).Update(ctx, db.Values{
				"folder_id":  target.ParentID,
				"updated_at": now,
			}); err != nil {
				return err
			}
			if _, err := db.Table("schema_folders").WhereEq("id", folderID).Delete(ctx); err != nil {
				return err
			}
			deletedCount = 1
			return nil
		}

		// Recursive deletion: gather full subtree IDs, move any post types in the subtree to target.ParentID, then delete folders.
		all, err := ListFolders(ctx)
		if err != nil {
			return err
		}
		childrenByParent := map[string][]string{}
		for _, f := range all {
			childrenByParent[f.ParentID] = append(childrenByParent[f.ParentID], f.ID)
		}
		toDelete := []string{folderID}
		for i := 0; i < len(toDelete); i++ {
			cur := toDelete[i]
			toDelete = append(toDelete, childrenByParent[cur]...)
		}
		if _, err := db.Table("post_types").WhereIn("folder_id", toDelete).Update(ctx, db.Values{
			"folder_id":  target.ParentID,
			"updated_at": now,
		}); err != nil {
			return err
		}
		if _, err := db.Table("schema_folders").WhereIn("id", toDelete).Delete(ctx); err != nil {
			return err
		}
		deletedCount = len(toDelete)
		return nil
	})
	return deletedCount, err
}

type LayoutInput struct {
	ListColumns          []string          `json:"listColumns"`
	DefaultSort          string            `json:"defaultSort"`
	PageSize             int               `json:"pageSize"`
	RelationDisplayField string            `json:"relationDisplayField"`
	FieldWidths          map[string]string `json:"fieldWidths"`
}

var validLayoutWidths = []string{"full", "half", "third"}
var validLayoutSorts = []string{"updated_desc", "updated_asc", "title_asc", "title_desc"}

func SaveLayout(ctx context.Context, actor, typeID string, in LayoutInput) (models.PostTypeLayout, error) {
	pt, err := Get(ctx, typeID, false)
	if err != nil {
		return models.PostTypeLayout{}, err
	}
	fieldKeys := map[string]bool{}
	for _, f := range pt.Fields {
		fieldKeys[f.Key] = true
	}
	cleanCols := make([]string, 0, len(in.ListColumns))
	for _, c := range in.ListColumns {
		c = strings.TrimSpace(c)
		if c == "" || slices.Contains(cleanCols, c) {
			continue
		}
		if !fieldKeys[c] {
			return models.PostTypeLayout{}, &models.ValidationError{
				Message: "Unknown column field key in layout.",
				Fields:  map[string][]string{"listColumns": {"Field key " + c + " does not exist on this post type."}},
			}
		}
		cleanCols = append(cleanCols, c)
	}
	sortMode := strings.TrimSpace(in.DefaultSort)
	if sortMode == "" {
		sortMode = "updated_desc"
	}
	if !slices.Contains(validLayoutSorts, sortMode) {
		return models.PostTypeLayout{}, &models.ValidationError{
			Message: "Unsupported default sort mode.",
			Fields:  map[string][]string{"defaultSort": {"Choose updated_desc, updated_asc, title_asc, or title_desc."}},
		}
	}
	pageSize := in.PageSize
	if pageSize == 0 {
		pageSize = 25
	}
	if pageSize < 5 || pageSize > 200 {
		return models.PostTypeLayout{}, &models.ValidationError{
			Message: "Page size must be between 5 and 200.",
			Fields:  map[string][]string{"pageSize": {"Enter a page size between 5 and 200."}},
		}
	}
	relDisplay := strings.TrimSpace(in.RelationDisplayField)
	if relDisplay != "" && !fieldKeys[relDisplay] {
		return models.PostTypeLayout{}, &models.ValidationError{
			Message: "Relation display field does not exist on this post type.",
			Fields:  map[string][]string{"relationDisplayField": {"Choose a valid field key."}},
		}
	}
	cleanWidths := map[string]string{}
	for k, w := range in.FieldWidths {
		if !fieldKeys[k] || !slices.Contains(validLayoutWidths, w) {
			return models.PostTypeLayout{}, &models.ValidationError{
				Message: "Invalid field width configuration.",
				Fields:  map[string][]string{"fieldWidths": {"Use full, half, or third for existing field keys."}},
			}
		}
		cleanWidths[k] = w
	}

	colsJSON, _ := json.Marshal(cleanCols)
	widthsJSON, _ := json.Marshal(cleanWidths)
	now := date.Now(ctx).UTC()
	exists, err := db.Table("post_type_layouts").WhereEq("type_id", typeID).Exists(ctx)
	if err != nil {
		return models.PostTypeLayout{}, err
	}
	if exists {
		if _, err := db.Table("post_type_layouts").WhereEq("type_id", typeID).Update(ctx, db.Values{
			"list_columns_json":      string(colsJSON),
			"default_sort":           sortMode,
			"page_size":              pageSize,
			"relation_display_field": relDisplay,
			"field_widths_json":      string(widthsJSON),
			"updated_by":             actor,
			"updated_at":             now,
		}); err != nil {
			return models.PostTypeLayout{}, err
		}
	} else {
		if err := db.Table("post_type_layouts").Insert(ctx, db.Values{
			"type_id":                typeID,
			"list_columns_json":      string(colsJSON),
			"default_sort":           sortMode,
			"page_size":              pageSize,
			"relation_display_field": relDisplay,
			"field_widths_json":      string(widthsJSON),
			"updated_by":             actor,
			"created_at":             now,
			"updated_at":             now,
		}); err != nil {
			return models.PostTypeLayout{}, err
		}
	}
	return models.PostTypeLayout{
		TypeID:               typeID,
		ListColumns:          cleanCols,
		DefaultSort:          sortMode,
		PageSize:             pageSize,
		RelationDisplayField: relDisplay,
		FieldWidths:          cleanWidths,
		UpdatedBy:            actor,
		UpdatedAt:            now.Format(time.RFC3339),
	}, nil
}

// GetLayoutForScope returns the saved layout filtered by the caller's field read permissions so
// a persisted layout can never restore or reveal a field whose read permission was revoked (D06).
func GetLayoutForScope(ctx context.Context, scope models.AccessScope, pt models.PostType) (models.PostTypeLayout, error) {
	if !scope.CanAccessType(pt.Key) {
		return models.PostTypeLayout{}, models.ErrForbidden
	}
	row, err := db.Table("post_type_layouts").
		Select("type_id", "list_columns_json", "default_sort", "page_size", "relation_display_field", "field_widths_json", "updated_by", "updated_at").
		WhereEq("type_id", pt.ID).
		First[layoutRow](ctx)
	if db.IsNotFound(err) {
		return models.PostTypeLayout{
			TypeID:      pt.ID,
			ListColumns: []string{},
			DefaultSort: "updated_desc",
			PageSize:    25,
			FieldWidths: map[string]string{},
		}, nil
	}
	if err != nil {
		return models.PostTypeLayout{}, err
	}
	var rawCols []string
	var rawWidths map[string]string
	_ = json.Unmarshal([]byte(row.ListColumnsJSON), &rawCols)
	_ = json.Unmarshal([]byte(row.FieldWidthsJSON), &rawWidths)

	visibleCols := make([]string, 0, len(rawCols))
	for _, key := range rawCols {
		if scope.CanAccessField(pt.Key, key) {
			visibleCols = append(visibleCols, key)
		}
	}
	visibleWidths := make(map[string]string, len(rawWidths))
	for key, w := range rawWidths {
		if scope.CanAccessField(pt.Key, key) {
			visibleWidths[key] = w
		}
	}
	relField := row.RelationDisplayField
	if relField != "" && !scope.CanAccessField(pt.Key, relField) {
		relField = ""
	}
	return models.PostTypeLayout{
		TypeID:               row.TypeID,
		ListColumns:          visibleCols,
		DefaultSort:          row.DefaultSort,
		PageSize:             row.PageSize,
		RelationDisplayField: relField,
		FieldWidths:          visibleWidths,
		UpdatedBy:            row.UpdatedBy,
		UpdatedAt:            row.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}
