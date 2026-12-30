package editorial

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/posttypes"
	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var validStages = []string{"draft", "in_review", "approved", "changes_requested"}

type reviewRow struct {
	ID         string    `db:"id"`
	DocumentID string    `db:"document_id"`
	Locale     string    `db:"locale"`
	Stage      string    `db:"stage"`
	Reviewer   string    `db:"reviewer"`
	Note       string    `db:"note"`
	UpdatedAt  time.Time `db:"updated_at"`
}

type commentRow struct {
	ID         string    `db:"id"`
	DocumentID string    `db:"document_id"`
	Locale     string    `db:"locale"`
	Author     string    `db:"author"`
	Body       string    `db:"body"`
	Resolved   bool      `db:"resolved"`
	CreatedAt  time.Time `db:"created_at"`
}

type variantRow struct {
	ID         string `db:"id"`
	DocumentID string `db:"document_id"`
	Locale     string `db:"locale"`
	DraftID    string `db:"draft_id"`
}

type revisionPayloadRow struct {
	ID        string `db:"id"`
	VariantID string `db:"variant_id"`
	Payload   string `db:"payload"`
}

type documentRow struct {
	ID     string `db:"id"`
	TypeID string `db:"type_id"`
	Title  string `db:"title"`
	Status string `db:"status"`
}

func GetReview(ctx context.Context, documentID, locale string) (models.EditorialReview, error) {
	row, err := db.Table("editorial_reviews").
		Select("id", "document_id", "locale", "stage", "reviewer", "note", "updated_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		First[reviewRow](ctx)
	if db.IsNotFound(err) {
		return models.EditorialReview{
			DocumentID: documentID,
			Locale:     locale,
			Stage:      "draft",
		}, nil
	}
	if err != nil {
		return models.EditorialReview{}, err
	}
	return models.EditorialReview{
		ID:         row.ID,
		DocumentID: row.DocumentID,
		Locale:     row.Locale,
		Stage:      row.Stage,
		Reviewer:   row.Reviewer,
		Note:       row.Note,
		UpdatedAt:  row.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func SetReviewStage(ctx context.Context, documentID, locale, stage, reviewer, note string) (models.EditorialReview, error) {
	stage = strings.TrimSpace(stage)
	if !slices.Contains(validStages, stage) {
		return models.EditorialReview{}, &models.ValidationError{
			Message: "Unsupported editorial workflow stage.",
			Fields:  map[string][]string{"stage": {"Stage must be draft, in_review, approved, or changes_requested."}},
		}
	}
	note = strings.TrimSpace(note)
	now := date.Now(ctx).UTC()

	existing, err := db.Table("editorial_reviews").
		Select("id", "document_id", "locale", "stage", "reviewer", "note", "updated_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		First[reviewRow](ctx)
	if err == nil {
		if _, err := db.Table("editorial_reviews").WhereEq("id", existing.ID).Update(ctx, db.Values{
			"stage":      stage,
			"reviewer":   reviewer,
			"note":       note,
			"updated_at": now,
		}); err != nil {
			return models.EditorialReview{}, err
		}
		return models.EditorialReview{
			ID:         existing.ID,
			DocumentID: documentID,
			Locale:     locale,
			Stage:      stage,
			Reviewer:   reviewer,
			Note:       note,
			UpdatedAt:  now.Format(time.RFC3339),
		}, nil
	}
	if !db.IsNotFound(err) {
		return models.EditorialReview{}, err
	}

	id, err := nanoid.New()
	if err != nil {
		return models.EditorialReview{}, err
	}
	if err := db.Table("editorial_reviews").Insert(ctx, db.Values{
		"id":          id,
		"document_id": documentID,
		"locale":      locale,
		"stage":       stage,
		"reviewer":    reviewer,
		"note":        note,
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		return models.EditorialReview{}, err
	}
	return models.EditorialReview{
		ID:         id,
		DocumentID: documentID,
		Locale:     locale,
		Stage:      stage,
		Reviewer:   reviewer,
		Note:       note,
		UpdatedAt:  now.Format(time.RFC3339),
	}, nil
}

func ListComments(ctx context.Context, documentID, locale string) ([]models.EditorialComment, error) {
	rows, err := db.Table("editorial_comments").
		Select("id", "document_id", "locale", "author", "body", "resolved", "created_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		OrderBy("created_at").OrderBy("id").
		Get[commentRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.EditorialComment, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.EditorialComment{
			ID:         r.ID,
			DocumentID: r.DocumentID,
			Locale:     r.Locale,
			Author:     r.Author,
			Body:       r.Body,
			Resolved:   r.Resolved,
			CreatedAt:  r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

func AddComment(ctx context.Context, documentID, locale, author, body string) (models.EditorialComment, error) {
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 2000 {
		return models.EditorialComment{}, &models.ValidationError{
			Message: "Comment body is required.",
			Fields:  map[string][]string{"body": {"Enter a note up to 2000 characters."}},
		}
	}
	id, err := nanoid.New()
	if err != nil {
		return models.EditorialComment{}, err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("editorial_comments").Insert(ctx, db.Values{
		"id":          id,
		"document_id": documentID,
		"locale":      locale,
		"author":      author,
		"body":        body,
		"resolved":    false,
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		return models.EditorialComment{}, err
	}
	return models.EditorialComment{
		ID:         id,
		DocumentID: documentID,
		Locale:     locale,
		Author:     author,
		Body:       body,
		Resolved:   false,
		CreatedAt:  now.Format(time.RFC3339),
	}, nil
}

func ToggleCommentResolved(ctx context.Context, documentID, commentID string, resolved bool) error {
	exists, err := db.Table("editorial_comments").
		WhereEq("id", commentID).
		WhereEq("document_id", documentID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrNotFound
	}
	_, err = db.Table("editorial_comments").WhereEq("id", commentID).Update(ctx, db.Values{
		"resolved":   resolved,
		"updated_at": date.Now(ctx).UTC(),
	})
	return err
}

func formatValue(val any) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return v
	case bool, float64, int, int64:
		return fmt.Sprintf("%v", v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(raw)
	}
}

func CompareRevisions(ctx context.Context, typeID, docID, leftRevID, rightRevID string) (models.RevisionDiff, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return models.RevisionDiff{}, err
	}
	variants, err := db.Table("document_variants").
		Select("id", "document_id", "locale", "draft_id").
		WhereEq("document_id", docID).
		Get[variantRow](ctx)
	if err != nil {
		return models.RevisionDiff{}, err
	}
	validVariant := map[string]bool{}
	for _, v := range variants {
		validVariant[v.ID] = true
	}

	leftRev, err := db.Table("content_revisions").
		Select("id", "variant_id", "payload").
		WhereEq("id", leftRevID).
		First[revisionPayloadRow](ctx)
	if db.IsNotFound(err) || (err == nil && !validVariant[leftRev.VariantID]) {
		return models.RevisionDiff{}, models.ErrNotFound
	}
	if err != nil {
		return models.RevisionDiff{}, err
	}

	rightRev, err := db.Table("content_revisions").
		Select("id", "variant_id", "payload").
		WhereEq("id", rightRevID).
		First[revisionPayloadRow](ctx)
	if db.IsNotFound(err) || (err == nil && !validVariant[rightRev.VariantID]) {
		return models.RevisionDiff{}, models.ErrNotFound
	}
	if err != nil {
		return models.RevisionDiff{}, err
	}

	leftVals := map[string]any{}
	rightVals := map[string]any{}
	_ = json.Unmarshal([]byte(leftRev.Payload), &leftVals)
	_ = json.Unmarshal([]byte(rightRev.Payload), &rightVals)

	diffs := make([]models.RevisionFieldDiff, 0, len(pt.Fields))
	for _, field := range pt.Fields {
		l := formatValue(leftVals[field.ID])
		r := formatValue(rightVals[field.ID])
		diffs = append(diffs, models.RevisionFieldDiff{
			FieldKey:   field.Key,
			Label:      field.Label,
			Changed:    l != r,
			LeftValue:  l,
			RightValue: r,
		})
	}

	return models.RevisionDiff{
		LeftRevisionID:  leftRev.ID,
		RightRevisionID: rightRev.ID,
		Fields:          diffs,
	}, nil
}

func BuildBackupBundle(ctx context.Context) (models.BackupBundle, error) {
	allTypes, err := posttypes.List(ctx)
	if err != nil {
		return models.BackupBundle{}, err
	}
	menus, err := siteactions.ListMenus(ctx)
	if err != nil {
		return models.BackupBundle{}, err
	}
	redirects, err := siteactions.ListRedirects(ctx)
	if err != nil {
		return models.BackupBundle{}, err
	}

	exportedDocs, err := backupDocuments(ctx)
	if err != nil {
		return models.BackupBundle{}, err
	}
	media, err := mediaManifest(ctx)
	if err != nil {
		return models.BackupBundle{}, err
	}
	if media == nil {
		media = []models.BackupMedia{}
	}

	return models.BackupBundle{
		Media:      media,
		Version:    "1.0",
		ExportedAt: date.Now(ctx).UTC().Format(time.RFC3339),
		PostTypes:  allTypes,
		Menus:      menus,
		Redirects:  redirects,
		Documents:  exportedDocs,
	}, nil
}

func backupDocuments(ctx context.Context) ([]models.BackupDocument, error) {
	docs, err := db.Table("documents").
		Select("id", "type_id", "title", "status").
		OrderBy("id").
		Get[documentRow](ctx)
	if err != nil {
		return nil, err
	}
	variants, err := db.Table("document_variants").
		Select("id", "document_id", "locale", "draft_id").
		Get[variantRow](ctx)
	if err != nil {
		return nil, err
	}
	revs, err := db.Table("content_revisions as r").
		Join("document_variants as v", "v.draft_id", "=", "r.id").
		Select("r.id", "r.variant_id", "r.payload").
		Get[revisionPayloadRow](ctx)
	if err != nil {
		return nil, err
	}
	revByID := make(map[string]revisionPayloadRow, len(revs))
	for _, r := range revs {
		revByID[r.ID] = r
	}
	variantsByDoc := map[string][]variantRow{}
	for _, v := range variants {
		variantsByDoc[v.DocumentID] = append(variantsByDoc[v.DocumentID], v)
	}

	exportedDocs := make([]models.BackupDocument, 0, len(docs))
	for _, doc := range docs {
		for _, v := range variantsByDoc[doc.ID] {
			vals := map[string]any{}
			if v.DraftID != "" {
				rev, ok := revByID[v.DraftID]
				if !ok || rev.VariantID != v.ID {
					return nil, fmt.Errorf("missing draft for variant %s", v.ID)
				}
				if err := json.Unmarshal([]byte(rev.Payload), &vals); err != nil || vals == nil {
					return nil, fmt.Errorf("invalid draft payload for variant %s", v.ID)
				}
			}
			exportedDocs = append(exportedDocs, models.BackupDocument{
				ID:      doc.ID,
				TypeID:  doc.TypeID,
				Title:   doc.Title,
				Status:  doc.Status,
				Locale:  v.Locale,
				DraftID: v.DraftID,
				Values:  vals,
			})
		}
	}

	return exportedDocs, nil
}

func mediaManifest(ctx context.Context) ([]models.BackupMedia, error) {
	return db.Table("media_assets").
		Select("id", "filename", "mime_type", "size_bytes", "sha256").
		OrderBy("id").Get[models.BackupMedia](ctx)
}

type BackupVariant struct {
	ID     string `json:"id"`
	Locale string `json:"locale"`
}

type BackupPreview struct {
	MissingVariants   []BackupVariant `json:"missingVariants"`
	DocumentConflicts []BackupVariant `json:"documentConflicts"`
	Variants          int             `json:"variants"`
	MissingTypes      []string        `json:"missingTypes"`
	SchemaConflicts   []string        `json:"schemaConflicts"`
	MissingMedia      []string        `json:"missingMedia"`
	MediaConflicts    []string        `json:"mediaConflicts"`
}

func PreviewBackup(ctx context.Context, data []byte) (BackupPreview, error) {
	var bundle models.BackupBundle
	if err := json.Unmarshal(data, &bundle); err != nil || bundle.Version != "1.0" || bundle.PostTypes == nil || bundle.Documents == nil || bundle.Media == nil {
		return BackupPreview{}, models.ErrInvalid
	}
	preview := BackupPreview{
		MissingVariants: []BackupVariant{}, DocumentConflicts: []BackupVariant{},
		Variants: len(bundle.Documents), MissingTypes: []string{}, SchemaConflicts: []string{},
		MissingMedia: []string{}, MediaConflicts: []string{},
	}
	types, err := posttypes.List(ctx)
	if err != nil {
		return BackupPreview{}, err
	}
	localTypes := make(map[string]models.PostType, len(types))
	for _, pt := range types {
		localTypes[pt.ID] = pt
	}
	seenTypes := make(map[string]bool)
	seenKeys := make(map[string]bool)
	for _, pt := range bundle.PostTypes {
		if pt.ID == "" || pt.Key == "" || pt.Fields == nil || seenTypes[pt.ID] || seenKeys[pt.Key] {
			return BackupPreview{}, models.ErrInvalid
		}
		seenTypes[pt.ID] = true
		seenKeys[pt.Key] = true
		if local, ok := localTypes[pt.ID]; !ok {
			preview.MissingTypes = append(preview.MissingTypes, pt.ID)
		} else if !reflect.DeepEqual(local, pt) {
			preview.SchemaConflicts = append(preview.SchemaConflicts, pt.ID)
		}
	}
	documents, err := backupDocuments(ctx)
	if err != nil {
		return BackupPreview{}, err
	}
	localVariants := make(map[BackupVariant]models.BackupDocument, len(documents))
	for _, doc := range documents {
		localVariants[BackupVariant{ID: doc.ID, Locale: doc.Locale}] = doc
	}
	variants := make(map[BackupVariant]bool)
	documentTypes := make(map[string]string)
	for _, doc := range bundle.Documents {
		key := BackupVariant{ID: doc.ID, Locale: doc.Locale}
		if doc.ID == "" || !seenTypes[doc.TypeID] || doc.Values == nil || variants[key] {
			return BackupPreview{}, models.ErrInvalid
		}
		if owner, exists := documentTypes[doc.ID]; exists && owner != doc.TypeID {
			return BackupPreview{}, models.ErrInvalid
		}
		documentTypes[doc.ID] = doc.TypeID
		variants[key] = true
		if local, ok := localVariants[key]; !ok {
			preview.MissingVariants = append(preview.MissingVariants, key)
		} else if !reflect.DeepEqual(local, doc) {
			preview.DocumentConflicts = append(preview.DocumentConflicts, key)
		}
	}
	assets, err := mediaManifest(ctx)
	if err != nil {
		return BackupPreview{}, err
	}
	localMedia := make(map[string]models.BackupMedia, len(assets))
	for _, asset := range assets {
		localMedia[asset.ID] = asset
	}
	seenMedia := make(map[string]bool)
	for _, asset := range bundle.Media {
		if asset.ID == "" || seenMedia[asset.ID] || asset.SizeBytes < 0 || len(asset.SHA256) != 64 {
			return BackupPreview{}, models.ErrInvalid
		}
		if _, err := hex.DecodeString(asset.SHA256); err != nil {
			return BackupPreview{}, models.ErrInvalid
		}
		seenMedia[asset.ID] = true
		if local, ok := localMedia[asset.ID]; !ok {
			preview.MissingMedia = append(preview.MissingMedia, asset.ID)
		} else if local != asset {
			preview.MediaConflicts = append(preview.MediaConflicts, asset.ID)
		} else {
			exists, matches, err := mediaactions.VerifyBackupFile(ctx, asset)
			if err != nil {
				return BackupPreview{}, err
			}
			if !exists {
				preview.MissingMedia = append(preview.MissingMedia, asset.ID)
			} else if !matches {
				preview.MediaConflicts = append(preview.MediaConflicts, asset.ID)
			}
		}
	}
	return preview, nil
}
