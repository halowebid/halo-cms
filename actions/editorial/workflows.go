package editorial

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var (
	stageKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	stageColors     = []string{"slate", "blue", "amber", "green", "rose", "purple"}
)

type workflowRow struct {
	ID                   string    `db:"id"`
	Name                 string    `db:"name"`
	RequiredPublishStage string    `db:"required_publish_stage"`
	StagesJSON           string    `db:"stages_json"`
	UpdatedAt            time.Time `db:"updated_at"`
}

type workflowTypeRow struct {
	TypeID     string `db:"type_id"`
	WorkflowID string `db:"workflow_id"`
}

type WorkflowInput struct {
	Name                 string               `json:"name"`
	RequiredPublishStage string               `json:"requiredPublishStage"`
	Stages               []models.ReviewStage `json:"stages"`
	TypeIDs              []string             `json:"typeIds"`
	MigrationStage       string               `json:"migrationStage"`
}

func DefaultStages() []models.ReviewStage {
	return []models.ReviewStage{
		{Key: "draft", Name: "Draft", Color: "slate"},
		{Key: "in_review", Name: "In review", Color: "amber"},
		{Key: "approved", Name: "Approved", Color: "green", RequirePublishRight: true},
		{Key: "changes_requested", Name: "Changes requested", Color: "rose", RequirePublishRight: true},
	}
}

func StarterStages() []models.ReviewStage {
	return []models.ReviewStage{
		{Key: "todo", Name: "To do", Color: "slate"},
		{Key: "in_progress", Name: "In progress", Color: "blue"},
		{Key: "ready_to_review", Name: "Ready to review", Color: "amber"},
		{Key: "reviewed", Name: "Reviewed", Color: "green", RequirePublishRight: true},
	}
}

func ListWorkflows(ctx context.Context) ([]models.ReviewWorkflow, error) {
	rows, err := db.Table("editorial_workflows").
		Select("id", "name", "required_publish_stage", "stages_json", "updated_at").
		OrderBy("name").OrderBy("id").
		Get[workflowRow](ctx)
	if err != nil {
		return nil, err
	}
	bindings, err := db.Table("editorial_workflow_types").
		Select("type_id", "workflow_id").
		OrderBy("type_id").
		Get[workflowTypeRow](ctx)
	if err != nil {
		return nil, err
	}
	typesByWorkflow := map[string][]string{}
	for _, b := range bindings {
		typesByWorkflow[b.WorkflowID] = append(typesByWorkflow[b.WorkflowID], b.TypeID)
	}
	out := make([]models.ReviewWorkflow, 0, len(rows))
	for _, r := range rows {
		var stages []models.ReviewStage
		_ = json.Unmarshal([]byte(r.StagesJSON), &stages)
		if stages == nil {
			stages = []models.ReviewStage{}
		}
		typeIDs := typesByWorkflow[r.ID]
		if typeIDs == nil {
			typeIDs = []string{}
		}
		out = append(out, models.ReviewWorkflow{
			ID:                   r.ID,
			Name:                 r.Name,
			RequiredPublishStage: r.RequiredPublishStage,
			Stages:               stages,
			TypeIDs:              typeIDs,
			UpdatedAt:            r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

func GetWorkflowForType(ctx context.Context, typeID string) (models.ReviewWorkflow, bool, error) {
	binding, err := db.Table("editorial_workflow_types").
		Select("type_id", "workflow_id").
		WhereEq("type_id", typeID).
		First[workflowTypeRow](ctx)
	if db.IsNotFound(err) {
		return models.ReviewWorkflow{}, false, nil
	}
	if err != nil {
		return models.ReviewWorkflow{}, false, err
	}
	row, err := db.Table("editorial_workflows").
		Select("id", "name", "required_publish_stage", "stages_json", "updated_at").
		WhereEq("id", binding.WorkflowID).
		First[workflowRow](ctx)
	if db.IsNotFound(err) {
		return models.ReviewWorkflow{}, false, nil
	}
	if err != nil {
		return models.ReviewWorkflow{}, false, err
	}
	var stages []models.ReviewStage
	_ = json.Unmarshal([]byte(row.StagesJSON), &stages)
	if len(stages) == 0 {
		stages = StarterStages()
	}
	bindings, err := db.Table("editorial_workflow_types").
		Select("type_id", "workflow_id").
		WhereEq("workflow_id", row.ID).
		OrderBy("type_id").
		Get[workflowTypeRow](ctx)
	if err != nil {
		return models.ReviewWorkflow{}, false, err
	}
	typeIDs := make([]string, 0, len(bindings))
	for _, b := range bindings {
		typeIDs = append(typeIDs, b.TypeID)
	}
	return models.ReviewWorkflow{
		ID:                   row.ID,
		Name:                 row.Name,
		RequiredPublishStage: row.RequiredPublishStage,
		Stages:               stages,
		TypeIDs:              typeIDs,
		UpdatedAt:            row.UpdatedAt.UTC().Format(time.RFC3339),
	}, true, nil
}

func validateWorkflowInput(input WorkflowInput) (WorkflowInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.RequiredPublishStage = strings.TrimSpace(input.RequiredPublishStage)
	input.MigrationStage = strings.TrimSpace(input.MigrationStage)
	fields := models.FieldErrors{}
	if input.Name == "" || len(input.Name) > 120 {
		fields["name"] = []string{"Enter a workflow name up to 120 characters."}
	}
	if len(input.Stages) == 0 || len(input.Stages) > 20 {
		fields["stages"] = []string{"Define between 1 and 20 workflow stages."}
	}
	cleanStages := make([]models.ReviewStage, 0, len(input.Stages))
	seenKeys := map[string]bool{}
	for _, st := range input.Stages {
		st.Key = strings.TrimSpace(st.Key)
		st.Name = strings.TrimSpace(st.Name)
		st.Color = strings.TrimSpace(st.Color)
		if st.Color == "" {
			st.Color = "slate"
		}
		if !stageKeyPattern.MatchString(st.Key) {
			fields["stages"] = append(fields["stages"], "Each stage key must start with a lowercase letter and use letters, digits, hyphens, or underscores.")
			continue
		}
		if seenKeys[st.Key] {
			fields["stages"] = append(fields["stages"], "Stage keys must be unique.")
			continue
		}
		if st.Name == "" || len(st.Name) > 80 {
			fields["stages"] = append(fields["stages"], "Each stage needs a display name up to 80 characters.")
			continue
		}
		if !slices.Contains(stageColors, st.Color) {
			st.Color = "slate"
		}
		seenKeys[st.Key] = true
		cleanStages = append(cleanStages, st)
	}
	if input.RequiredPublishStage != "" && !seenKeys[input.RequiredPublishStage] {
		fields["requiredPublishStage"] = []string{"Required publish stage must match one of the workflow stages."}
	}
	if input.MigrationStage != "" && !seenKeys[input.MigrationStage] {
		fields["migrationStage"] = []string{"Migration stage must match one of the workflow stages."}
	}
	if len(fields) > 0 {
		return WorkflowInput{}, &models.ValidationError{
			Message: "Fix the workflow fields and try again.",
			Fields:  fields,
		}
	}
	input.Stages = cleanStages
	if input.MigrationStage == "" {
		input.MigrationStage = cleanStages[0].Key
	}
	cleanTypes := make([]string, 0, len(input.TypeIDs))
	for _, tid := range input.TypeIDs {
		tid = strings.TrimSpace(tid)
		if tid != "" && !slices.Contains(cleanTypes, tid) {
			cleanTypes = append(cleanTypes, tid)
		}
	}
	input.TypeIDs = cleanTypes
	return input, nil
}

func CreateWorkflow(ctx context.Context, input WorkflowInput) (models.ReviewWorkflow, error) {
	return saveWorkflow(ctx, "", input)
}

func UpdateWorkflow(ctx context.Context, id string, input WorkflowInput) (models.ReviewWorkflow, error) {
	return saveWorkflow(ctx, id, input)
}

func saveWorkflow(ctx context.Context, id string, raw WorkflowInput) (models.ReviewWorkflow, error) {
	input, err := validateWorkflowInput(raw)
	if err != nil {
		return models.ReviewWorkflow{}, err
	}
	for _, typeID := range input.TypeIDs {
		exists, err := db.Table("post_types").WhereEq("id", typeID).Exists(ctx)
		if err != nil {
			return models.ReviewWorkflow{}, err
		}
		if !exists {
			return models.ReviewWorkflow{}, &models.ValidationError{
				Message: "Selected post type was not found.",
				Fields:  map[string][]string{"typeIds": {"Select only existing post types."}},
			}
		}
	}
	stagesJSON, err := json.Marshal(input.Stages)
	if err != nil {
		return models.ReviewWorkflow{}, err
	}
	now := date.Now(ctx).UTC()
	var result models.ReviewWorkflow
	remappedStages := map[string]string{}
	transferredTypes := make([]string, 0)
	err = db.Transaction(ctx, func(ctx context.Context) error {
		var previousStages []models.ReviewStage
		var previousTypeIDs []string
		if id == "" {
			newID, err := nanoid.New()
			if err != nil {
				return err
			}
			id = newID
			if err := db.Table("editorial_workflows").Insert(ctx, db.Values{
				"id":                     id,
				"name":                   input.Name,
				"required_publish_stage": input.RequiredPublishStage,
				"stages_json":            string(stagesJSON),
				"created_at":             now,
				"updated_at":             now,
			}); err != nil {
				if db.IsUniqueViolation(err) {
					return &models.ValidationError{
						Message: "A workflow with this name already exists.",
						Fields:  map[string][]string{"name": {"Choose a unique workflow name."}},
					}
				}
				return err
			}
		} else {
			existing, err := db.Table("editorial_workflows").
				Select("id", "name", "required_publish_stage", "stages_json", "updated_at").
				WhereEq("id", id).
				First[workflowRow](ctx)
			if db.IsNotFound(err) {
				return models.ErrNotFound
			}
			if err != nil {
				return err
			}
			_ = json.Unmarshal([]byte(existing.StagesJSON), &previousStages)
			prevBindings, err := db.Table("editorial_workflow_types").
				Select("type_id", "workflow_id").
				WhereEq("workflow_id", id).
				Get[workflowTypeRow](ctx)
			if err != nil {
				return err
			}
			for _, b := range prevBindings {
				previousTypeIDs = append(previousTypeIDs, b.TypeID)
			}
			if _, err := db.Table("editorial_workflows").WhereEq("id", id).Update(ctx, db.Values{
				"name":                   input.Name,
				"required_publish_stage": input.RequiredPublishStage,
				"stages_json":            string(stagesJSON),
				"updated_at":             now,
			}); err != nil {
				if db.IsUniqueViolation(err) {
					return &models.ValidationError{
						Message: "A workflow with this name already exists.",
						Fields:  map[string][]string{"name": {"Choose a unique workflow name."}},
					}
				}
				return err
			}
		}

		// Remap reviews for any removed stage to the closest preceding surviving stage (or first surviving stage).
		if len(previousStages) > 0 && len(previousTypeIDs) > 0 {
			newStageSet := map[string]bool{}
			for _, st := range input.Stages {
				newStageSet[st.Key] = true
			}
			for idx, oldStage := range previousStages {
				if newStageSet[oldStage.Key] {
					continue
				}
				fallback := fallbackStageForRemoved(previousStages, idx, newStageSet, input.Stages[0].Key)
				remappedStages[oldStage.Key] = fallback
				if err := remapTypeReviewStages(ctx, previousTypeIDs, id, oldStage.Key, fallback, now); err != nil {
					return err
				}
			}
		}

		// Remove bindings for types no longer in this workflow.
		for _, prevTypeID := range previousTypeIDs {
			if !slices.Contains(input.TypeIDs, prevTypeID) {
				if _, err := db.Table("editorial_workflow_types").
					WhereEq("type_id", prevTypeID).
					WhereEq("workflow_id", id).
					Delete(ctx); err != nil {
					return err
				}
			}
		}

		// Bind requested types, transferring them from any previous workflow and migrating existing reviews.
		for _, typeID := range input.TypeIDs {
			existingBinding, bindErr := db.Table("editorial_workflow_types").
				Select("type_id", "workflow_id").
				WhereEq("type_id", typeID).
				First[workflowTypeRow](ctx)
			transferred := false
			if bindErr == nil {
				if existingBinding.WorkflowID != id {
					transferred = true
					if _, err := db.Table("editorial_workflow_types").WhereEq("type_id", typeID).Update(ctx, db.Values{
						"workflow_id": id,
						"updated_at":  now,
					}); err != nil {
						return err
					}
				}
			} else if db.IsNotFound(bindErr) {
				transferred = true
				if err := db.Table("editorial_workflow_types").Insert(ctx, db.Values{
					"type_id":     typeID,
					"workflow_id": id,
					"created_at":  now,
					"updated_at":  now,
				}); err != nil {
					return err
				}
			} else {
				return bindErr
			}

			if transferred {
				transferredTypes = append(transferredTypes, typeID)
				if err := migrateTypeReviewsToWorkflow(ctx, typeID, id, input.MigrationStage, now); err != nil {
					return err
				}
			}
		}

		result = models.ReviewWorkflow{
			ID:                   id,
			Name:                 input.Name,
			RequiredPublishStage: input.RequiredPublishStage,
			Stages:               input.Stages,
			TypeIDs:              input.TypeIDs,
			UpdatedAt:            now.Format(time.RFC3339),
		}
		return nil
	})
	if err == nil {
		if len(remappedStages) > 0 {
			_, _ = auditactions.Record(ctx, "workflow.stages_remapped", "system:workflow", "editorial_workflow", result.ID, map[string]any{
				"remapped": remappedStages,
			})
		}
		if len(transferredTypes) > 0 {
			_, _ = auditactions.Record(ctx, "workflow.types_transferred", "system:workflow", "editorial_workflow", result.ID, map[string]any{
				"typeIds":        transferredTypes,
				"migrationStage": input.MigrationStage,
			})
		}
	}
	return result, err
}

func fallbackStageForRemoved(previous []models.ReviewStage, removedIdx int, surviving map[string]bool, firstSurviving string) string {
	for i := removedIdx - 1; i >= 0; i-- {
		if surviving[previous[i].Key] {
			return previous[i].Key
		}
	}
	for i := removedIdx + 1; i < len(previous); i++ {
		if surviving[previous[i].Key] {
			return previous[i].Key
		}
	}
	return firstSurviving
}

func remapTypeReviewStages(ctx context.Context, typeIDs []string, workflowID, fromStage, toStage string, now time.Time) error {
	for _, typeID := range typeIDs {
		docs, err := db.Table("documents").Select("id").WhereEq("type_id", typeID).Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return err
		}
		for _, doc := range docs {
			if _, err := db.Table("editorial_reviews").
				WhereEq("document_id", doc.ID).
				WhereEq("stage", fromStage).
				Update(ctx, db.Values{
					"workflow_id": workflowID,
					"stage":       toStage,
					"updated_at":  now,
				}); err != nil {
				return err
			}
		}
	}
	return nil
}

func migrateTypeReviewsToWorkflow(ctx context.Context, typeID, workflowID, destinationStage string, now time.Time) error {
	docs, err := db.Table("documents").Select("id").WhereEq("type_id", typeID).Get[struct {
		ID string `db:"id"`
	}](ctx)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if _, err := db.Table("editorial_reviews").
			WhereEq("document_id", doc.ID).
			Update(ctx, db.Values{
				"workflow_id": workflowID,
				"stage":       destinationStage,
				"updated_at":  now,
			}); err != nil {
			return err
		}
	}
	return nil
}

func DeleteWorkflow(ctx context.Context, id string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		exists, err := db.Table("editorial_workflows").WhereEq("id", id).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return models.ErrNotFound
		}
		if _, err := db.Table("editorial_workflow_types").WhereEq("workflow_id", id).Delete(ctx); err != nil {
			return err
		}
		_, err = db.Table("editorial_workflows").WhereEq("id", id).Delete(ctx)
		return err
	})
}
