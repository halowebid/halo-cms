package site

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"net/url"
	"path"
	"regexp"
	"strings"
)

func menuRevision(row menuRow) string {
	data, _ := json.Marshal(row)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

type publication struct {
	MenuID    string `db:"menu_id"`
	Version   int    `db:"version"`
	Key       string `db:"key"`
	Name      string `db:"name"`
	ItemsJSON string `db:"items_json"`
}

func latestMenu(ctx context.Context, location, locale string) (publication, error) {
	return db.Table("menu_publications").WhereEq("location", location).WhereEq("locale", locale).OrderByDesc("version").First[publication](ctx)
}

var menuLocale = regexp.MustCompile(`^[a-zA-Z]{2,8}(-[a-zA-Z0-9]{1,8})*$`)

func PublishMenu(ctx context.Context, id, revision, locale string) error {
	if locale != "" && !menuLocale.MatchString(locale) {
		return fmt.Errorf("%w: invalid menu locale", models.ErrInvalid)
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := db.Table("site_menus").WhereEq("id", id).LockForUpdate().First[menuRow](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if revision != menuRevision(row) {
			return fmt.Errorf("%w: review the latest menu before publication", models.ErrInvalid)
		}
		menu, err := decodePublicMenu(row)
		if err != nil {
			return err
		}
		if len(menu.Items) != len(decodeMenu(row).Items) {
			return models.ErrInvalid
		}
		for i, item := range menu.Items {
			target, err := menuTarget(ctx, item.URL, locale, true)
			if err != nil {
				return err
			}
			if target == "" {
				return fmt.Errorf("%w: choose a published menu target", models.ErrInvalid)
			}
			menu.Items[i].URL = target
		}
		raw, err := json.Marshal(menu.Items)
		if err != nil {
			return err
		}
		last, err := latestMenu(ctx, row.Location, locale)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		publicationID, err := nanoid.New()
		if err != nil {
			return err
		}
		return db.Table("menu_publications").Insert(ctx, db.Values{"id": publicationID, "menu_id": id, "key": row.Key, "name": row.Name, "location": row.Location, "locale": locale, "version": last.Version + 1, "items_json": string(raw)})
	})
}

func PublishedMenu(ctx context.Context, location, locale string) (*models.SiteMenu, error) {
	row, err := latestMenu(ctx, location, locale)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	exists, err := db.Table("site_menus").WhereEq("id", row.MenuID).Exists(ctx)
	if err != nil || !exists {
		return nil, err
	}
	menu, err := decodePublicMenu(menuRow{ID: row.MenuID, Key: row.Key, Name: row.Name, Location: location, ItemsJSON: row.ItemsJSON})
	if err != nil {
		return nil, err
	}
	visible := menu.Items[:0]
	for _, item := range menu.Items {
		target, err := menuTarget(ctx, item.URL, locale, false)
		if err != nil {
			return nil, err
		}
		if target != "" {
			item.URL = target
			visible = append(visible, item)
		}
	}
	menu.Items = visible
	return &menu, nil
}

func menuTarget(ctx context.Context, raw, locale string, store bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.IsAbs() {
		site, err := url.Parse(config.From(ctx).App.URL)
		if err != nil {
			return "", err
		}
		if u.Hostname() == "" || !strings.EqualFold(site.Hostname(), u.Hostname()) {
			return raw, nil
		}
		u.Scheme = ""
		u.Host = ""
	}
	if u.Path == "" {
		if !strings.HasPrefix(raw, "#") {
			u.Path = "/"
		} else {
			return raw, nil
		}
	}
	u.Path = path.Clean(u.Path)
	u.RawPath = ""
	if strings.Contains(u.Path, `\`) {
		return "", nil
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if parts[0] == "dashboard" || parts[0] == "auth" || parts[0] == "api" || parts[0] == "setup" || parts[0] == "account" {
		return "", nil
	}
	if parts[0] == "archive" && len(parts) == 3 {
		return localizedMenuURL(u, locale), nil
	}
	if parts[0] != "content" {
		return u.String(), nil
	}
	if len(parts) < 2 || len(parts) > 3 {
		return "", nil
	}
	if len(parts) == 2 {
		_, _, err = entries.ListPublishedByType(ctx, parts[1], locale)
	} else {
		var doc entries.RenderedDocument
		doc, err = entries.GetPublishedBySlug(ctx, parts[1], parts[2], locale)
		if err == nil {
			if store {
				parts[2] = doc.DocumentID
			} else {
				if doc.DocumentID != parts[2] {
					return "", nil
				}
				parts[2] = doc.Slug
			}
		}
	}
	if errors.Is(err, models.ErrNotFound) || errors.Is(err, models.ErrInvalid) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	u.Path = "/" + strings.Join(parts, "/")
	u.RawPath = ""
	return localizedMenuURL(u, locale), nil
}

func localizedMenuURL(u *url.URL, locale string) string {
	q := u.Query()
	q.Del("locale")
	if locale != "" {
		q.Set("locale", locale)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
