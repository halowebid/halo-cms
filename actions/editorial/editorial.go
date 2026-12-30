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

	"github.com/halowebid/halo-cms/actions/integrations"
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
	WorkflowID string    `db:"workflow_id"`
	Stage      string    `db:"stage"`
	Reviewer   string    `db:"reviewer"`
	Assignee   string    `db:"assignee"`
	Note       string    `db:"note"`
	UpdatedAt  time.Time `db:"updated_at"`
}

type commentRow struct {
	ID         string    `db:"id"`
	DocumentID string    `db:"document_id"`
	Locale     string    `db:"locale"`
	FieldID    string    `db:"field_id"`
	AnchorID   string    `db:"anchor_id"`
	QuoteText  *string   `db:"quote_text"`
	Placed     bool      `db:"placed"`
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
	SchemaID  string `db:"schema_id"`
	Payload   string `db:"payload"`
}

type typeDefinitionRow struct {
	ID         string `db:"id"`
	Definition string `db:"definition"`
}

type documentRow struct {
	ID     string `db:"id"`
	TypeID string `db:"type_id"`
	Title  string `db:"title"`
	Status string `db:"status"`
}

func GetReview(ctx context.Context, documentID, locale string) (models.EditorialReview, error) {
	return GetReviewForType(ctx, "", documentID, locale)
}

func GetReviewForType(ctx context.Context, typeID, documentID, locale string) (models.EditorialReview, error) {
	row, err := db.Table("editorial_reviews").
		Select("id", "document_id", "locale", "workflow_id", "stage", "reviewer", "assignee", "note", "updated_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		First[reviewRow](ctx)
	if db.IsNotFound(err) {
		defaultStage := "draft"
		workflowID := ""
		if typeID != "" {
			if wf, ok, wfErr := GetWorkflowForType(ctx, typeID); wfErr == nil && ok && len(wf.Stages) > 0 {
				defaultStage = wf.Stages[0].Key
				workflowID = wf.ID
			}
		}
		return models.EditorialReview{
			DocumentID: documentID,
			Locale:     locale,
			WorkflowID: workflowID,
			Stage:      defaultStage,
		}, nil
	}
	if err != nil {
		return models.EditorialReview{}, err
	}
	return models.EditorialReview{
		ID:         row.ID,
		DocumentID: row.DocumentID,
		Locale:     row.Locale,
		WorkflowID: row.WorkflowID,
		Stage:      row.Stage,
		Reviewer:   row.Reviewer,
		Assignee:   row.Assignee,
		Note:       row.Note,
		UpdatedAt:  row.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func SetReviewStage(ctx context.Context, documentID, locale, stage, reviewer, note string) (models.EditorialReview, error) {
	return setReviewStageInternal(ctx, "", "", documentID, locale, stage, reviewer, note, nil)
}

func SetReviewStageForType(ctx context.Context, scope models.AccessScope, typeID, documentID, locale, stage, note string) (models.EditorialReview, error) {
	stage = strings.TrimSpace(stage)
	workflowID := ""
	wf, hasWorkflow, err := GetWorkflowForType(ctx, typeID)
	if err != nil {
		return models.EditorialReview{}, err
	}
	if hasWorkflow {
		workflowID = wf.ID
		var matched *models.ReviewStage
		for i := range wf.Stages {
			if wf.Stages[i].Key == stage {
				matched = &wf.Stages[i]
				break
			}
		}
		if matched == nil {
			return models.EditorialReview{}, &models.ValidationError{
				Message: "Unsupported editorial workflow stage.",
				Fields:  map[string][]string{"stage": {"Select a stage from the assigned workflow."}},
			}
		}
		if matched.RequirePublishRight && !scope.CanPublishContent && !scope.FullAdmin {
			return models.EditorialReview{}, models.ErrForbidden
		}
	} else {
		if !slices.Contains(validStages, stage) {
			return models.EditorialReview{}, &models.ValidationError{
				Message: "Unsupported editorial workflow stage.",
				Fields:  map[string][]string{"stage": {"Stage must be draft, in_review, approved, or changes_requested."}},
			}
		}
		if stage == "approved" && !scope.CanPublishContent && !scope.FullAdmin {
			return models.EditorialReview{}, models.ErrForbidden
		}
	}
	review, err := setReviewStageInternal(ctx, typeID, workflowID, documentID, locale, stage, scope.Actor, note, nil)
	if err != nil {
		return models.EditorialReview{}, err
	}
	return review, nil
}

func setReviewStageInternal(ctx context.Context, typeID, workflowID, documentID, locale, stage, reviewer, note string, validOverride []string) (models.EditorialReview, error) {
	stage = strings.TrimSpace(stage)
	if workflowID == "" {
		allowed := validStages
		if len(validOverride) > 0 {
			allowed = validOverride
		}
		if !slices.Contains(allowed, stage) {
			return models.EditorialReview{}, &models.ValidationError{
				Message: "Unsupported editorial workflow stage.",
				Fields:  map[string][]string{"stage": {"Stage must be draft, in_review, approved, or changes_requested."}},
			}
		}
	}
	note = strings.TrimSpace(note)
	now := date.Now(ctx).UTC()

	var result models.EditorialReview
	var previousStage string
	existing, err := db.Table("editorial_reviews").
		Select("id", "document_id", "locale", "workflow_id", "stage", "reviewer", "assignee", "note", "updated_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		First[reviewRow](ctx)
	if err == nil {
		previousStage = existing.Stage
		if _, err := db.Table("editorial_reviews").WhereEq("id", existing.ID).Update(ctx, db.Values{
			"workflow_id": workflowID,
			"stage":       stage,
			"reviewer":    reviewer,
			"note":        note,
			"updated_at":  now,
		}); err != nil {
			return models.EditorialReview{}, err
		}
		result = models.EditorialReview{
			ID:         existing.ID,
			DocumentID: documentID,
			Locale:     locale,
			WorkflowID: workflowID,
			Stage:      stage,
			Reviewer:   reviewer,
			Assignee:   existing.Assignee,
			Note:       note,
			UpdatedAt:  now.Format(time.RFC3339),
		}
	} else if !db.IsNotFound(err) {
		return models.EditorialReview{}, err
	} else {
		id, err := nanoid.New()
		if err != nil {
			return models.EditorialReview{}, err
		}
		if err := db.Table("editorial_reviews").Insert(ctx, db.Values{
			"id":          id,
			"document_id": documentID,
			"locale":      locale,
			"workflow_id": workflowID,
			"stage":       stage,
			"reviewer":    reviewer,
			"assignee":    "",
			"note":        note,
			"created_at":  now,
			"updated_at":  now,
		}); err != nil {
			return models.EditorialReview{}, err
		}
		result = models.EditorialReview{
			ID:         id,
			DocumentID: documentID,
			Locale:     locale,
			WorkflowID: workflowID,
			Stage:      stage,
			Reviewer:   reviewer,
			Note:       note,
			UpdatedAt:  now.Format(time.RFC3339),
		}
	}

	if previousStage != stage {
		integrations.DispatchEventWithOptions(ctx, "review.stage.changed", map[string]any{
			"typeId":        typeID,
			"documentId":    documentID,
			"locale":        locale,
			"workflowId":    workflowID,
			"previousStage": previousStage,
			"stage":         stage,
			"assignee":      result.Assignee,
			"actor":         reviewer,
		}, integrations.DispatchOptions{
			DeliveryKey: fmt.Sprintf("review:%s:%s:%s:%d", documentID, locale, stage, now.UnixNano()),
		})
	}
	return result, nil
}

func ListAssignableStaff(ctx context.Context) ([]models.StaffAssignee, error) {
	type userRow struct {
		ID    string `db:"id"`
		Name  string `db:"name"`
		Email string `db:"email"`
	}
	rows, err := db.Table("users").Select("id", "name", "email").OrderBy("name").OrderBy("id").Get[userRow](ctx)
	if err != nil {
		return nil, err
	}
	installed, _ := models.InstalledCMS(ctx)
	out := make([]models.StaffAssignee, 0, len(rows))
	for _, r := range rows {
		if installed.AdminUserID != nil && *installed.AdminUserID == r.ID {
			out = append(out, models.StaffAssignee{Subject: r.ID, Name: r.Name, Email: r.Email})
			continue
		}
		member, memberErr := models.FindPasswordMember(ctx, r.ID)
		if db.IsNotFound(memberErr) || (memberErr == nil && member.Status == models.MemberActive) {
			out = append(out, models.StaffAssignee{Subject: r.ID, Name: r.Name, Email: r.Email})
		}
	}
	return out, nil
}

func staffSubjectExists(ctx context.Context, subject string) (bool, error) {
	installed, err := models.InstalledCMS(ctx)
	if err != nil && !db.IsNotFound(err) {
		return false, err
	}
	if installed.AdminUserID != nil && *installed.AdminUserID == subject {
		return true, nil
	}
	if installed.OIDCSubject != nil && *installed.OIDCSubject == subject {
		return true, nil
	}
	exists, err := db.Table("users").WhereEq("id", subject).Exists(ctx)
	if err != nil {
		return false, err
	}
	if exists {
		member, memberErr := models.FindPasswordMember(ctx, subject)
		if db.IsNotFound(memberErr) {
			return true, nil
		}
		if memberErr != nil {
			return false, memberErr
		}
		return member.Status == models.MemberActive, nil
	}
	member, err := models.FindOIDCMember(ctx, subject)
	if err == nil && member.Status == models.MemberActive {
		return true, nil
	}
	if err != nil && !db.IsNotFound(err) {
		return false, err
	}
	return false, nil
}

// AssignReviewer updates only the editorial assignment without changing document timestamps or publication state.
func AssignReviewer(ctx context.Context, scope models.AccessScope, typeID, documentID, locale, assignee string) (models.EditorialReview, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.EditorialReview{}, models.ErrForbidden
	}
	assignee = strings.TrimSpace(assignee)
	if assignee != "" {
		ok, err := staffSubjectExists(ctx, assignee)
		if err != nil {
			return models.EditorialReview{}, err
		}
		if !ok {
			return models.EditorialReview{}, &models.ValidationError{
				Message: "Selected reviewer was not found.",
				Fields:  map[string][]string{"assignee": {"Choose an active staff member."}},
			}
		}
	}

	now := date.Now(ctx).UTC()
	existing, err := db.Table("editorial_reviews").
		Select("id", "document_id", "locale", "workflow_id", "stage", "reviewer", "assignee", "note", "updated_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		First[reviewRow](ctx)
	if err == nil {
		if _, err := db.Table("editorial_reviews").WhereEq("id", existing.ID).Update(ctx, db.Values{
			"assignee":   assignee,
			"updated_at": now,
		}); err != nil {
			return models.EditorialReview{}, err
		}
		return models.EditorialReview{
			ID:         existing.ID,
			DocumentID: documentID,
			Locale:     locale,
			WorkflowID: existing.WorkflowID,
			Stage:      existing.Stage,
			Reviewer:   existing.Reviewer,
			Assignee:   assignee,
			Note:       existing.Note,
			UpdatedAt:  now.Format(time.RFC3339),
		}, nil
	}
	if !db.IsNotFound(err) {
		return models.EditorialReview{}, err
	}

	defaultStage := "draft"
	workflowID := ""
	if typeID != "" {
		if wf, ok, wfErr := GetWorkflowForType(ctx, typeID); wfErr == nil && ok && len(wf.Stages) > 0 {
			defaultStage = wf.Stages[0].Key
			workflowID = wf.ID
		}
	}
	id, err := nanoid.New()
	if err != nil {
		return models.EditorialReview{}, err
	}
	if err := db.Table("editorial_reviews").Insert(ctx, db.Values{
		"id":          id,
		"document_id": documentID,
		"locale":      locale,
		"workflow_id": workflowID,
		"stage":       defaultStage,
		"reviewer":    "",
		"assignee":    assignee,
		"note":        "",
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		return models.EditorialReview{}, err
	}
	return models.EditorialReview{
		ID:         id,
		DocumentID: documentID,
		Locale:     locale,
		WorkflowID: workflowID,
		Stage:      defaultStage,
		Assignee:   assignee,
		UpdatedAt:  now.Format(time.RFC3339),
	}, nil
}

func ListComments(ctx context.Context, documentID, locale string) ([]models.EditorialComment, error) {
	rows, err := db.Table("editorial_comments").
		Select("id", "document_id", "locale", "field_id", "anchor_id", "quote_text", "placed", "author", "body", "resolved", "created_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		OrderBy("created_at").OrderBy("id").
		Get[commentRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.EditorialComment, 0, len(rows))
	for _, r := range rows {
		q := ""
		if r.QuoteText != nil {
			q = *r.QuoteText
		}
		out = append(out, models.EditorialComment{
			ID:         r.ID,
			DocumentID: r.DocumentID,
			Locale:     r.Locale,
			FieldID:    r.FieldID,
			AnchorID:   r.AnchorID,
			QuoteText:  q,
			Placed:     r.Placed,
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
		Placed:     true,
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

func loadSchemaFields(ctx context.Context, schemaID string) []models.Field {
	if schemaID == "" {
		return nil
	}
	row, err := db.Table("type_revisions").
		Select("id", "definition").
		WhereEq("id", schemaID).
		First[typeDefinitionRow](ctx)
	if err != nil {
		return nil
	}
	var def struct {
		Fields []models.Field `json:"fields"`
	}
	if json.Unmarshal([]byte(row.Definition), &def) != nil {
		return nil
	}
	return def.Fields
}

func diffStructuredRows(leftRaw, rightRaw any) []models.RevisionRowDiff {
	leftList, leftOK := leftRaw.([]any)
	rightList, rightOK := rightRaw.([]any)
	if !leftOK && !rightOK {
		return nil
	}
	type indexedRow struct {
		idx int
		val map[string]any
	}
	leftByID := map[string]indexedRow{}
	leftOrder := make([]string, 0, len(leftList))
	for i, item := range leftList {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := m["id"].(string)
		if id == "" {
			id = fmt.Sprintf("row-%d", i)
		}
		leftByID[id] = indexedRow{idx: i, val: m}
		leftOrder = append(leftOrder, id)
	}
	rightByID := map[string]indexedRow{}
	rightOrder := make([]string, 0, len(rightList))
	for i, item := range rightList {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := m["id"].(string)
		if id == "" {
			id = fmt.Sprintf("row-%d", i)
		}
		rightByID[id] = indexedRow{idx: i, val: m}
		rightOrder = append(rightOrder, id)
	}
	if len(leftByID) == 0 && len(rightByID) == 0 {
		return nil
	}

	seen := map[string]bool{}
	diffs := make([]models.RevisionRowDiff, 0, len(leftByID)+len(rightByID))
	for _, id := range rightOrder {
		seen[id] = true
		r := rightByID[id]
		l, existed := leftByID[id]
		if !existed {
			diffs = append(diffs, models.RevisionRowDiff{
				RowID:      id,
				Status:     "added",
				LeftIndex:  -1,
				RightIndex: r.idx,
				RightValue: formatValue(r.val),
			})
			continue
		}
		lv := formatValue(l.val)
		rv := formatValue(r.val)
		status := "unchanged"
		if !reflect.DeepEqual(l.val, r.val) {
			status = "changed"
		} else if l.idx != r.idx {
			status = "moved"
		}
		diffs = append(diffs, models.RevisionRowDiff{
			RowID:      id,
			Status:     status,
			LeftIndex:  l.idx,
			RightIndex: r.idx,
			LeftValue:  lv,
			RightValue: rv,
		})
	}
	for _, id := range leftOrder {
		if seen[id] {
			continue
		}
		l := leftByID[id]
		diffs = append(diffs, models.RevisionRowDiff{
			RowID:      id,
			Status:     "removed",
			LeftIndex:  l.idx,
			RightIndex: -1,
			LeftValue:  formatValue(l.val),
		})
	}
	return diffs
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
		Select("id", "variant_id", "schema_id", "payload").
		WhereEq("id", leftRevID).
		First[revisionPayloadRow](ctx)
	if db.IsNotFound(err) || (err == nil && !validVariant[leftRev.VariantID]) {
		return models.RevisionDiff{}, models.ErrNotFound
	}
	if err != nil {
		return models.RevisionDiff{}, err
	}

	rightRev, err := db.Table("content_revisions").
		Select("id", "variant_id", "schema_id", "payload").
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

	leftFields := loadSchemaFields(ctx, leftRev.SchemaID)
	rightFields := loadSchemaFields(ctx, rightRev.SchemaID)
	if len(rightFields) == 0 {
		rightFields = pt.Fields
	}
	leftByID := map[string]models.Field{}
	for _, f := range leftFields {
		leftByID[f.ID] = f
	}
	rightByID := map[string]models.Field{}
	for _, f := range rightFields {
		rightByID[f.ID] = f
	}

	orderedIDs := make([]string, 0, len(pt.Fields)+len(leftFields))
	seenField := map[string]bool{}
	for _, f := range pt.Fields {
		if !seenField[f.ID] {
			seenField[f.ID] = true
			orderedIDs = append(orderedIDs, f.ID)
		}
	}
	for _, f := range rightFields {
		if !seenField[f.ID] {
			seenField[f.ID] = true
			orderedIDs = append(orderedIDs, f.ID)
		}
	}
	for _, f := range leftFields {
		if !seenField[f.ID] {
			seenField[f.ID] = true
			orderedIDs = append(orderedIDs, f.ID)
		}
	}

	diffs := make([]models.RevisionFieldDiff, 0, len(orderedIDs))
	for _, fieldID := range orderedIDs {
		lf, hasLeft := leftByID[fieldID]
		rf, hasRight := rightByID[fieldID]
		activeField := rf
		if !hasRight {
			activeField = lf
		}
		l := formatValue(leftVals[fieldID])
		r := formatValue(rightVals[fieldID])
		renamed := hasLeft && hasRight && (lf.Key != rf.Key || lf.Label != rf.Label)
		var rows []models.RevisionRowDiff
		if activeField.Kind == "repeater" || activeField.Kind == "flexible" {
			rows = diffStructuredRows(leftVals[fieldID], rightVals[fieldID])
		}
		item := models.RevisionFieldDiff{
			FieldID:    fieldID,
			FieldKey:   activeField.Key,
			Label:      activeField.Label,
			Renamed:    renamed,
			Changed:    l != r,
			LeftValue:  l,
			RightValue: r,
			Rows:       rows,
		}
		if renamed {
			item.LeftKey = lf.Key
			item.RightKey = rf.Key
			item.LeftLabel = lf.Label
			item.RightLabel = rf.Label
		}
		diffs = append(diffs, item)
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
		Select("r.id", "r.variant_id", "r.schema_id", "r.payload").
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
