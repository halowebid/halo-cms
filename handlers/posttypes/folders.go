package posttypes

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	ptactions "github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type folderForm struct {
	Name     string `json:"name"`
	ParentID string `json:"parentId"`
}

func (f *folderForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.ParentID, rule.Max(21)),
	)
}

type moveFolderForm struct {
	ParentID string `json:"parentId"`
}

func (f *moveFolderForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ParentID, rule.Max(21)))
}

type moveTypeFolderForm struct {
	FolderID string `json:"folderId"`
}

func (f *moveTypeFolderForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.FolderID, rule.Max(21)))
}

type layoutForm struct {
	ListColumnsCSV       string `json:"listColumnsCsv"`
	DefaultSort          string `json:"defaultSort"`
	PageSize             int    `json:"pageSize"`
	RelationDisplayField string `json:"relationDisplayField"`
	FieldWidthsJSON      string `json:"fieldWidthsJson"`
}

func (f *layoutForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ListColumnsCSV, rule.Max(2048)),
		rule.Field(&f.DefaultSort, rule.Max(64)),
		rule.Field(&f.RelationDisplayField, rule.Max(64)),
		rule.Field(&f.FieldWidthsJSON, rule.Max(4096)),
	)
}

type renameFieldForm struct {
	NewKey string `json:"newKey"`
}

func (f *renameFieldForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NewKey, rule.Required, rule.Max(64)))
}

func RenameField(r *web.Request) *web.Response {
	form, err := r.Validate[renameFieldForm]()
	if err != nil {
		return web.Fail(err)
	}
	res, err := ptactions.RenameField(r, accounts.Actor(r), r.PathValue("type"), r.PathValue("field"), form.NewKey)
	if err != nil {
		return folderFailure(err)
	}
	return web.JSON(res).WithHeader("Cache-Control", "no-store")
}

func ListFolders(r *web.Request) *web.Response {
	items, err := ptactions.ListFolders(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"folders": items}).WithHeader("Cache-Control", "no-store")
}

func StoreFolder(r *web.Request) *web.Response {
	form, err := r.Validate[folderForm]()
	if err != nil {
		return web.Fail(err)
	}
	folder, err := ptactions.CreateFolder(r, form.Name, form.ParentID)
	if err != nil {
		return folderFailure(err)
	}
	return web.JSON(folder).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func MoveFolder(r *web.Request) *web.Response {
	form, err := r.Validate[moveFolderForm]()
	if err != nil {
		return web.Fail(err)
	}
	folder, err := ptactions.MoveFolder(r, r.PathValue("folder"), form.ParentID)
	if err != nil {
		return folderFailure(err)
	}
	return web.JSON(folder).WithHeader("Cache-Control", "no-store")
}

func DestroyFolder(r *web.Request) *web.Response {
	recursive := r.URL.Query().Get("recursive") == "true"
	count, err := ptactions.DeleteFolder(r, r.PathValue("folder"), recursive)
	if err != nil {
		return folderFailure(err)
	}
	return web.JSON(map[string]any{"deletedFolders": count}).WithHeader("Cache-Control", "no-store")
}

func MoveTypeFolder(r *web.Request) *web.Response {
	form, err := r.Validate[moveTypeFolderForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := ptactions.MoveTypeToFolder(r, r.PathValue("type"), form.FolderID); err != nil {
		return folderFailure(err)
	}
	return web.JSON(map[string]any{"folderId": form.FolderID}).WithHeader("Cache-Control", "no-store")
}

func ShowLayout(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	pt, err := ptactions.Get(r, r.PathValue("type"), false)
	if err != nil {
		return folderFailure(err)
	}
	layout, err := ptactions.GetLayoutForScope(r, scope, pt)
	if err != nil {
		return folderFailure(err)
	}
	return web.JSON(layout).WithHeader("Cache-Control", "no-store")
}

func SaveLayout(r *web.Request) *web.Response {
	form, err := r.Validate[layoutForm]()
	if err != nil {
		return web.Fail(err)
	}
	var cols []string
	if strings.TrimSpace(form.ListColumnsCSV) != "" {
		for _, p := range strings.Split(form.ListColumnsCSV, ",") {
			if k := strings.TrimSpace(p); k != "" {
				cols = append(cols, k)
			}
		}
	}
	widths := map[string]string{}
	if strings.TrimSpace(form.FieldWidthsJSON) != "" {
		if err := json.Unmarshal([]byte(form.FieldWidthsJSON), &widths); err != nil {
			return web.Invalid("fieldWidthsJson", "Submit valid JSON mapping field keys to full, half, or third.")
		}
	}
	layout, err := ptactions.SaveLayout(r, accounts.Actor(r), r.PathValue("type"), ptactions.LayoutInput{
		ListColumns:          cols,
		DefaultSort:          form.DefaultSort,
		PageSize:             form.PageSize,
		RelationDisplayField: form.RelationDisplayField,
		FieldWidths:          widths,
	})
	if err != nil {
		return folderFailure(err)
	}
	return web.JSON(layout).WithHeader("Cache-Control", "no-store")
}

func folderFailure(err error) *web.Response {
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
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
