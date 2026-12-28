package dashboard

import (
	"encoding/json"

	"github.com/halowebid/halo-cms/handlers/accounts"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

type recentEntry struct {
	ID         string `db:"id" json:"id"`
	TypeID     string `db:"type_id" json:"typeId"`
	Title      string `db:"title" json:"title"`
	Definition string `db:"definition" json:"-"`
	Plural     string `json:"plural"`
}

func Show(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if !scope.CanManageContent {
		return inertia.Render("dashboard", inertia.Props{"section": "overview"}).WithHeader("Cache-Control", "no-store")
	}
	allowedKeys := make([]any, 0, len(scope.AllowedTypes))
	for key := range scope.AllowedTypes {
		allowedKeys = append(allowedKeys, key)
	}
	types := db.Table("post_types").Join("type_revisions", "type_revisions.id", "=", "post_types.active_id").
		WhereColumn("type_revisions.type_id", "=", "post_types.id").WhereEq("post_types.status", "active")
	if scope.AllowedTypes != nil {
		if len(allowedKeys) == 0 {
			return inertia.Render("dashboard", inertia.Props{"section": "overview", "overview": inertia.Props{"activeTypes": 0, "drafts": 0, "trashed": 0, "recent": []recentEntry{}}}).WithHeader("Cache-Control", "no-store")
		}
		types = types.WhereIn("post_types.type_key", allowedKeys)
	}
	activeTypes, err := types.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	documents := db.Table("documents").Join("post_types", "post_types.id", "=", "documents.type_id").
		Join("type_revisions", "type_revisions.id", "=", "post_types.active_id").
		WhereColumn("type_revisions.type_id", "=", "post_types.id").WhereEq("post_types.status", "active")
	if scope.AllowedTypes != nil {
		documents = documents.WhereIn("post_types.type_key", allowedKeys)
	}
	if scope.OwnContentOnly {
		documents = documents.WhereEq("documents.creator", scope.Actor)
	}
	drafts, err := documents.WhereEq("documents.status", "draft").Count(r)
	if err != nil {
		return web.Fail(err)
	}
	trashed, err := documents.WhereEq("documents.status", "in_trash").Count(r)
	if err != nil {
		return web.Fail(err)
	}
	recent, err := documents.WhereEq("documents.status", "draft").Select("documents.id", "documents.type_id", "documents.title", "type_revisions.definition").OrderByDesc("documents.updated_at").OrderBy("documents.id").Limit(5).Get[recentEntry](r)
	if err != nil {
		return web.Fail(err)
	}
	if recent == nil {
		recent = []recentEntry{}
	}
	for i := range recent {
		var definition struct {
			Plural string `json:"plural"`
		}
		if err := json.Unmarshal([]byte(recent[i].Definition), &definition); err != nil {
			return web.Fail(err)
		}
		recent[i].Plural = definition.Plural
	}
	return inertia.Render("dashboard", inertia.Props{"section": "overview", "overview": inertia.Props{"activeTypes": activeTypes, "drafts": drafts, "trashed": trashed, "recent": recent}}).WithHeader("Cache-Control", "no-store")
}
