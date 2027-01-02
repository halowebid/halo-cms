package media

import (
	"errors"
	"net/http"
	"strings"

	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type filters struct {
	Folder string `json:"folder"`
	Search string `json:"search"`
	Kind   string `json:"kind"`
}

func (f *filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Folder, rule.Max(21)),
		rule.Field(&f.Search, rule.Max(255)),
		rule.Field(&f.Kind, rule.In("image", "file")),
	)
}

type folderInput struct {
	Name     string `json:"name"`
	ParentID string `json:"parentId"`
}

func (f *folderInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.ParentID, rule.Max(21)),
	)
}

type uploadInput struct {
	File     *web.Upload `json:"file"`
	Name     string      `json:"name"`
	AltText  string      `json:"altText"`
	Caption  string      `json:"caption"`
	FolderID string      `json:"folderId"`
}

func (f *uploadInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.AltText, rule.Max(500)),
		rule.Field(&f.Caption, rule.Max(1000)),
		rule.Field(&f.FolderID, rule.Max(21)),
	)
}

type metadataInput struct {
	Name     string `json:"name"`
	AltText  string `json:"altText"`
	Caption  string `json:"caption"`
	FolderID string `json:"folderId"`
}

func (f *metadataInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.AltText, rule.Max(500)),
		rule.Field(&f.Caption, rule.Max(1000)),
		rule.Field(&f.FolderID, rule.Max(21)),
	)
}

type replaceInput struct {
	File *web.Upload `json:"file"`
}

func (f *replaceInput) Rules() validation.Rules {
	return validation.For(f)
}

func Index(r *web.Request) *web.Response {
	query, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	folders, err := mediaactions.ListVisibleFolders(r, scope)
	if err != nil {
		return web.Fail(err)
	}
	assets, err := mediaactions.ListVisibleAssets(r, scope, query.Folder, query.Search, query.Kind)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("media/index", inertia.Props{
		"folders":       folders,
		"assets":        assets,
		"currentFolder": query.Folder,
		"search":        query.Search,
		"kind":          query.Kind,
	})
}

func StoreFolder(r *web.Request) *web.Response {
	form, err := r.Validate[folderInput]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := mediaactions.CreateFolder(r, form.Name, form.ParentID); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/media").WithStatus(http.StatusSeeOther)
}

type moveFolderInput struct {
	ParentID string `json:"parentId"`
}

func (f *moveFolderInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ParentID, rule.Max(21)))
}

type urlIngestInput struct {
	URL      string `json:"url"`
	Name     string `json:"name"`
	AltText  string `json:"altText"`
	Caption  string `json:"caption"`
	FolderID string `json:"folderId"`
}

func (f *urlIngestInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.Max(2048)),
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.AltText, rule.Max(500)),
		rule.Field(&f.Caption, rule.Max(1000)),
		rule.Field(&f.FolderID, rule.Max(21)),
	)
}

func MoveFolder(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if scope.OwnContentOnly {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[moveFolderInput]()
	if err != nil {
		return web.Fail(err)
	}
	folder, err := mediaactions.MoveFolder(r, r.PathValue("folder"), form.ParentID)
	if err != nil {
		return aiFailure(err)
	}
	return web.JSON(map[string]any{"folder": folder}).WithHeader("Cache-Control", "no-store")
}

func StoreAssetFromURL(r *web.Request) *web.Response {
	form, err := r.Validate[urlIngestInput]()
	if err != nil {
		return web.Fail(err)
	}
	asset, err := mediaactions.IngestFromURL(r, mediaactions.URLIngestInput{
		URL:      form.URL,
		Name:     form.Name,
		AltText:  form.AltText,
		Caption:  form.Caption,
		FolderID: form.FolderID,
		Actor:    accounts.Actor(r),
	})
	if err != nil {
		return aiFailure(err)
	}
	return web.JSON(map[string]any{"asset": asset}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func DestroyFolder(r *web.Request) *web.Response {
	recursive := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("recursive")), "true")
	if recursive {
		scope, err := accounts.AccessScope(r)
		if err != nil {
			return web.Fail(err)
		}
		if _, err := mediaactions.DeleteFolderRecursive(r, scope, r.PathValue("folder")); err != nil {
			return failure(err)
		}
		return web.Redirect("/dashboard/media").WithStatus(http.StatusSeeOther)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if scope.OwnContentOnly {
		return web.Abort(http.StatusForbidden)
	}
	if err := mediaactions.DeleteFolder(r, r.PathValue("folder")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/media").WithStatus(http.StatusSeeOther)
}

func StoreAsset(r *web.Request) *web.Response {
	form, err := r.Validate[uploadInput]()
	if err != nil {
		return web.Fail(err)
	}
	actor := accounts.Actor(r)
	asset, err := mediaactions.UploadAsset(r, mediaactions.UploadInput{
		File:     form.File,
		Name:     form.Name,
		AltText:  form.AltText,
		Caption:  form.Caption,
		FolderID: form.FolderID,
		Actor:    actor,
	})
	if err != nil {
		return failure(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(asset).WithStatus(http.StatusCreated)
	}
	path := "/dashboard/media"
	if form.FolderID != "" {
		path += "?folder=" + form.FolderID
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func UpdateAsset(r *web.Request) *web.Response {
	if response := authorizeAsset(r, r.PathValue("asset")); response != nil {
		return response
	}
	form, err := r.Validate[metadataInput]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := mediaactions.UpdateMetadata(r, r.PathValue("asset"), mediaactions.UpdateMetadataInput{
		Name:     form.Name,
		AltText:  form.AltText,
		Caption:  form.Caption,
		FolderID: form.FolderID,
	}); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/media").WithStatus(http.StatusSeeOther)
}

func ReplaceAsset(r *web.Request) *web.Response {
	if response := authorizeAsset(r, r.PathValue("asset")); response != nil {
		return response
	}
	form, err := r.Validate[replaceInput]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := mediaactions.ReplaceFile(r, r.PathValue("asset"), form.File); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/media").WithStatus(http.StatusSeeOther)
}

func DestroyAsset(r *web.Request) *web.Response {
	if response := authorizeAsset(r, r.PathValue("asset")); response != nil {
		return response
	}
	if err := mediaactions.DeleteAsset(r, r.PathValue("asset")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/media").WithStatus(http.StatusSeeOther)
}

type bulkDeleteAssetsForm struct {
	AssetIDsCSV string `json:"assetIdsCsv"`
}

func (f *bulkDeleteAssetsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.AssetIDsCSV, rule.Required, rule.Max(4096)))
}

func BulkDestroyAssets(r *web.Request) *web.Response {
	form, err := r.Validate[bulkDeleteAssetsForm]()
	if err != nil {
		return web.Fail(err)
	}
	ids := strings.Split(form.AssetIDsCSV, ",")
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			if response := authorizeAsset(r, id); response != nil {
				return response
			}
		}
	}
	if err := mediaactions.DeleteAssets(r, ids); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/media").WithStatus(http.StatusSeeOther)
}

func File(r *web.Request) *web.Response {
	if response := authorizeAsset(r, r.PathValue("asset")); response != nil {
		return response
	}
	asset, err := mediaactions.GetAsset(r, r.PathValue("asset"))
	if err != nil {
		return failure(err)
	}
	return web.DiskFile(storage.From(r), asset.StoragePath).
		WithHeader("Content-Type", asset.MimeType).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", "private, max-age=3600")
}

type usageImpactForm struct {
	AssetIDsCSV  string `json:"assetIdsCsv"`
	FolderIDsCSV string `json:"folderIdsCsv"`
}

func (f *usageImpactForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.AssetIDsCSV, rule.Max(4096)),
		rule.Field(&f.FolderIDsCSV, rule.Max(4096)),
	)
}

type referencesQuery struct {
	Status   string `json:"status"`
	Search   string `json:"search"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}

func (q *referencesQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Status, rule.Max(32)),
		rule.Field(&q.Search, rule.Max(255)),
	)
}

func UsageImpact(r *web.Request) *web.Response {
	form, err := r.Validate[usageImpactForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	var assetIDs, folderIDs []string
	for _, p := range strings.Split(form.AssetIDsCSV, ",") {
		if v := strings.TrimSpace(p); v != "" {
			assetIDs = append(assetIDs, v)
		}
	}
	for _, p := range strings.Split(form.FolderIDsCSV, ",") {
		if v := strings.TrimSpace(p); v != "" {
			folderIDs = append(folderIDs, v)
		}
	}
	report, err := mediaactions.UsageImpact(r, scope, assetIDs, folderIDs)
	if err != nil {
		return web.Fail(err)
	}
	if scope.OwnContentOnly {
		for _, id := range report.AffectedAssetIDs {
			if err := mediaactions.AuthorizeAsset(r, scope, id); err != nil {
				return failure(err)
			}
		}
	}
	return web.JSON(report).WithHeader("Cache-Control", "no-store")
}

func References(r *web.Request) *web.Response {
	if response := authorizeAsset(r, r.PathValue("asset")); response != nil {
		return response
	}
	query, err := r.Query[referencesQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	page, err := mediaactions.ReferenceDetails(r, scope, r.PathValue("asset"), query.Status, query.Search, query.Page, query.PageSize)
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(page).WithHeader("Cache-Control", "no-store")
}

type aiBackfillForm struct {
	Mode        string `json:"mode"`
	AssetIDsCSV string `json:"assetIdsCsv"`
}

func (f *aiBackfillForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Mode, rule.Max(16)),
		rule.Field(&f.AssetIDsCSV, rule.Max(4096)),
	)
}

type aiJobsQuery struct {
	AssetID string `json:"assetId"`
}

func (q *aiJobsQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.AssetID, rule.Max(21)))
}

func ListAIJobs(r *web.Request) *web.Response {
	query, err := r.Query[aiJobsQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	jobs, err := mediaactions.ListAIMetadataJobs(r, query.AssetID)
	if err != nil {
		return web.Fail(err)
	}
	if scope.OwnContentOnly {
		visible := make([]models.MediaAIJob, 0, len(jobs))
		for _, job := range jobs {
			err := mediaactions.AuthorizeAsset(r, scope, job.AssetID)
			if errors.Is(err, models.ErrForbidden) || errors.Is(err, models.ErrNotFound) {
				continue
			}
			if err != nil {
				return web.Fail(err)
			}
			visible = append(visible, job)
		}
		jobs = visible
	}
	return web.JSON(map[string]any{"jobs": jobs}).WithHeader("Cache-Control", "no-store")
}

func QueueAIJobs(r *web.Request) *web.Response {
	form, err := r.Validate[aiBackfillForm]()
	if err != nil {
		return web.Fail(err)
	}
	var assetIDs []string
	for _, p := range strings.Split(form.AssetIDsCSV, ",") {
		if v := strings.TrimSpace(p); v != "" {
			assetIDs = append(assetIDs, v)
		}
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	jobs, err := mediaactions.QueueVisibleAIMetadataJobs(r, scope, form.Mode, assetIDs)
	if err != nil {
		return aiFailure(err)
	}
	return web.JSON(map[string]any{"jobs": jobs}).WithStatus(http.StatusCreated)
}

func InterruptAIJob(r *web.Request) *web.Response {
	job, err := mediaactions.GetAIMetadataJob(r, r.PathValue("job"))
	if err != nil {
		return aiFailure(err)
	}
	if response := authorizeAsset(r, job.AssetID); response != nil {
		return response
	}
	job, err = mediaactions.InterruptAIMetadataJob(r, accounts.Actor(r), job.ID)
	if err != nil {
		return aiFailure(err)
	}
	return web.JSON(map[string]any{"job": job})
}

func aiFailure(err error) *web.Response {
	var valErr *models.ValidationError
	if errors.As(err, &valErr) {
		return web.JSON(map[string]any{
			"message": valErr.Message,
			"errors":  valErr.Fields,
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrConflict) {
		return web.JSON(map[string]any{
			"message": "AI metadata job is already in a terminal state.",
		}).WithStatus(http.StatusConflict)
	}
	return failure(err)
}

func authorizeAsset(r *web.Request, id string) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := mediaactions.AuthorizeAsset(r, scope, id); err != nil {
		return failure(err)
	}
	return nil
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
