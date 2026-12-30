package workflows

import (
	"encoding/json"
	"errors"
	"net/http"

	edactions "github.com/halowebid/halo-cms/actions/editorial"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type workflowForm struct {
	Name                 string `json:"name"`
	RequiredPublishStage string `json:"requiredPublishStage"`
	StagesJSON           string `json:"stagesJson"`
	TypeIDsJSON          string `json:"typeIdsJson"`
	MigrationStage       string `json:"migrationStage"`
}

func (f *workflowForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.RequiredPublishStage, rule.Max(64)),
		rule.Field(&f.StagesJSON, rule.Required, rule.Max(32768)),
		rule.Field(&f.TypeIDsJSON, rule.Max(32768)),
		rule.Field(&f.MigrationStage, rule.Max(64)),
	)
}

func Index(r *web.Request) *web.Response {
	items, err := edactions.ListWorkflows(r)
	if err != nil {
		return web.Fail(err)
	}
	allTypes, err := posttypes.List(r)
	if err != nil {
		return web.Fail(err)
	}
	typeSummaries := make([]map[string]string, 0, len(allTypes))
	for _, pt := range allTypes {
		typeSummaries = append(typeSummaries, map[string]string{
			"id":     pt.ID,
			"key":    pt.Key,
			"label":  pt.Label,
			"plural": pt.Plural,
		})
	}
	return inertia.Render("workflows/index", inertia.Props{
		"workflows":     items,
		"postTypes":     typeSummaries,
		"starterStages": edactions.StarterStages(),
	})
}

func parseWorkflowForm(form workflowForm) (edactions.WorkflowInput, *web.Response) {
	var stages []models.ReviewStage
	if err := json.Unmarshal([]byte(form.StagesJSON), &stages); err != nil {
		return edactions.WorkflowInput{}, web.Invalid("stages", "Submit a valid JSON array of workflow stages.")
	}
	var typeIDs []string
	if form.TypeIDsJSON != "" {
		if err := json.Unmarshal([]byte(form.TypeIDsJSON), &typeIDs); err != nil {
			return edactions.WorkflowInput{}, web.Invalid("typeIds", "Submit a valid JSON array of post type IDs.")
		}
	}
	return edactions.WorkflowInput{
		Name:                 form.Name,
		RequiredPublishStage: form.RequiredPublishStage,
		Stages:               stages,
		TypeIDs:              typeIDs,
		MigrationStage:       form.MigrationStage,
	}, nil
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[workflowForm]()
	if err != nil {
		return web.Fail(err)
	}
	input, invalid := parseWorkflowForm(form)
	if invalid != nil {
		return invalid
	}
	if _, err := edactions.CreateWorkflow(r, input); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/workflows").WithStatus(http.StatusSeeOther)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[workflowForm]()
	if err != nil {
		return web.Fail(err)
	}
	input, invalid := parseWorkflowForm(form)
	if invalid != nil {
		return invalid
	}
	if _, err := edactions.UpdateWorkflow(r, r.PathValue("workflow"), input); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/workflows").WithStatus(http.StatusSeeOther)
}

func Destroy(r *web.Request) *web.Response {
	if err := edactions.DeleteWorkflow(r, r.PathValue("workflow")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/workflows").WithStatus(http.StatusSeeOther)
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		var invalid validation.Errors
		invalid.Add("form", ve.Message)
		for field, messages := range ve.Fields {
			for _, message := range messages {
				invalid.Add(field, message)
			}
		}
		return web.InvalidErrors(invalid)
	}
	return web.Fail(err)
}
