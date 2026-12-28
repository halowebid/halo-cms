package media

import (
	"errors"
	"net/http"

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
	folders, err := mediaactions.ListFolders(r)
	if err != nil {
		return web.Fail(err)
	}
	assets, err := mediaactions.ListAssets(r, query.Folder, query.Search, query.Kind)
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

func DestroyFolder(r *web.Request) *web.Response {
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
	if err := mediaactions.DeleteAsset(r, r.PathValue("asset")); err != nil {
		return failure(err)
	}
	return web.Redirect("/dashboard/media").WithStatus(http.StatusSeeOther)
}

func File(r *web.Request) *web.Response {
	asset, err := mediaactions.GetAsset(r, r.PathValue("asset"))
	if err != nil {
		return failure(err)
	}
	return web.DiskFile(storage.From(r), asset.StoragePath).
		WithHeader("Content-Type", asset.MimeType).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", "private, max-age=3600")
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if errors.Is(err, models.ErrInvalid) {
		return web.Invalid("form", err.Error())
	}
	return web.Fail(err)
}
