package site

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var menuKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

type menuRow struct {
	ID        string `db:"id"`
	Key       string `db:"key"`
	Name      string `db:"name"`
	Location  string `db:"location"`
	ItemsJSON string `db:"items_json"`
}

type redirectRow struct {
	ID         string `db:"id"`
	SourcePath string `db:"source_path"`
	TargetURL  string `db:"target_url"`
	StatusCode int    `db:"status_code"`
	Enabled    bool   `db:"enabled"`
	Hits       int    `db:"hits"`
	Notes      string `db:"notes"`
}

type SaveMenuInput struct {
	CreateOnly bool
	Key        string
	Name       string
	Location   string
	Items      []models.MenuItem
}

type CreateRedirectInput struct {
	SourcePath string
	TargetURL  string
	StatusCode int
	Notes      string
}

func isSafeURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return true
	}
	if strings.HasPrefix(trimmed, "#") {
		return true
	}
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "mailto:")
}

func NormalizePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	for strings.Contains(trimmed, "//") {
		trimmed = strings.ReplaceAll(trimmed, "//", "/")
	}
	if len(trimmed) > 1 {
		trimmed = strings.TrimRight(trimmed, "/")
	}
	return trimmed
}

func isSafeMenuURL(raw string) bool {
	if raw == "" || raw != strings.TrimSpace(raw) || strings.ContainsAny(raw, "\\\r\n\t") {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil {
		return false
	}
	if parsed.Scheme == "" {
		return parsed.Host == "" && (strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, "#") && len(raw) > 1)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return parsed.Hostname() != "" && parsed.Opaque == ""
	case "mailto":
		return parsed.Opaque != "" && parsed.Host == ""
	default:
		return false
	}
}

func decodePublicMenu(row menuRow) (models.SiteMenu, error) {
	var items []models.MenuItem
	if strings.TrimSpace(row.ItemsJSON) != "" {
		if err := json.Unmarshal([]byte(row.ItemsJSON), &items); err != nil {
			return models.SiteMenu{}, err
		}
	}
	menu := decodeMenu(row)
	menu.Items = make([]models.MenuItem, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Label) != "" && isSafeMenuURL(item.URL) {
			menu.Items = append(menu.Items, item)
		}
	}
	return menu, nil
}

func decodeMenu(row menuRow) models.SiteMenu {
	var items []models.MenuItem
	if strings.TrimSpace(row.ItemsJSON) != "" {
		_ = json.Unmarshal([]byte(row.ItemsJSON), &items)
	}
	if items == nil {
		items = []models.MenuItem{}
	}
	return models.SiteMenu{
		ID:       row.ID,
		Key:      row.Key,
		Name:     row.Name,
		Location: row.Location,
		Items:    items,
	}
}

func ListMenus(ctx context.Context) ([]models.SiteMenu, error) {
	rows, err := db.Table("site_menus").
		Select("id", "key", "name", "location", "items_json").
		OrderBy("location").OrderBy("name").
		Get[menuRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.SiteMenu, 0, len(rows))
	for _, row := range rows {
		menu := decodeMenu(row)
		menu.Revision = menuRevision(row)
		out = append(out, menu)
	}
	return out, nil
}

func SaveMenu(ctx context.Context, in SaveMenuInput) (models.SiteMenu, error) {
	key := strings.ToLower(strings.TrimSpace(in.Key))
	name := strings.TrimSpace(in.Name)
	location := strings.ToLower(strings.TrimSpace(in.Location))
	if location == "" {
		location = "header"
	}
	if !menuKeyPattern.MatchString(key) {
		return models.SiteMenu{}, &models.ValidationError{
			Message: "Check the menu key.",
			Fields:  map[string][]string{"key": {"Use lowercase letters, numbers, hyphens, or underscores starting with a letter."}},
		}
	}
	if name == "" {
		return models.SiteMenu{}, &models.ValidationError{
			Message: "Menu name is required.",
			Fields:  map[string][]string{"name": {"Enter a menu name."}},
		}
	}
	if location != "header" && location != "footer" && location != "custom" {
		return models.SiteMenu{}, &models.ValidationError{
			Message: "Choose a valid menu location.",
			Fields:  map[string][]string{"location": {"Location must be header, footer, or custom."}},
		}
	}

	cleanItems := make([]models.MenuItem, 0, len(in.Items))
	for _, item := range in.Items {
		label := strings.TrimSpace(item.Label)
		target := strings.TrimSpace(item.URL)
		if label == "" && target == "" {
			continue
		}
		if label == "" || !isSafeMenuURL(target) {
			return models.SiteMenu{}, &models.ValidationError{
				Message: "Every menu link needs a label and a safe URL (relative path or http/https/mailto).",
				Fields:  map[string][]string{"itemsJson": {"Invalid menu item label or URL."}},
			}
		}
		itemID := strings.TrimSpace(item.ID)
		if itemID == "" {
			var err error
			itemID, err = nanoid.New()
			if err != nil {
				return models.SiteMenu{}, err
			}
		}
		cleanItems = append(cleanItems, models.MenuItem{
			ID:           itemID,
			Label:        label,
			URL:          target,
			OpenInNewTab: item.OpenInNewTab,
		})
	}

	rawItems, err := json.Marshal(cleanItems)
	if err != nil {
		return models.SiteMenu{}, err
	}
	now := date.Now(ctx).UTC()

	existing, err := db.Table("site_menus").
		Select("id", "key", "name", "location", "items_json").
		WhereEq("key", key).
		First[menuRow](ctx)
	if err == nil {
		if in.CreateOnly {
			return models.SiteMenu{}, models.ErrInvalid
		}
		if _, err := db.Table("site_menus").
			WhereEq("id", existing.ID).
			Update(ctx, db.Values{
				"name":       name,
				"location":   location,
				"items_json": string(rawItems),
				"updated_at": now,
			}); err != nil {
			return models.SiteMenu{}, err
		}
		return models.SiteMenu{
			ID:       existing.ID,
			Key:      key,
			Name:     name,
			Location: location,
			Items:    cleanItems,
		}, nil
	}
	if !db.IsNotFound(err) {
		return models.SiteMenu{}, err
	}

	id, err := nanoid.New()
	if err != nil {
		return models.SiteMenu{}, err
	}
	if err := db.Table("site_menus").Insert(ctx, db.Values{
		"id":         id,
		"key":        key,
		"name":       name,
		"location":   location,
		"items_json": string(rawItems),
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		return models.SiteMenu{}, err
	}
	return models.SiteMenu{
		ID:       id,
		Key:      key,
		Name:     name,
		Location: location,
		Items:    cleanItems,
	}, nil
}

func DeleteMenu(ctx context.Context, id string) error {
	exists, err := db.Table("site_menus").WhereEq("id", id).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrNotFound
	}
	_, err = db.Table("site_menus").WhereEq("id", id).Delete(ctx)
	return err
}

func ListRedirects(ctx context.Context) ([]models.SiteRedirect, error) {
	rows, err := db.Table("site_redirects").
		Select("id", "source_path", "target_url", "status_code", "enabled", "hits", "notes").
		OrderBy("source_path").
		Get[redirectRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.SiteRedirect, 0, len(rows))
	for _, row := range rows {
		out = append(out, models.SiteRedirect{
			ID:         row.ID,
			SourcePath: row.SourcePath,
			TargetURL:  row.TargetURL,
			StatusCode: row.StatusCode,
			Enabled:    row.Enabled,
			Hits:       row.Hits,
			Notes:      row.Notes,
		})
	}
	return out, nil
}

func redirectPath(raw, siteHost string) (string, bool) {
	target, err := url.Parse(raw)
	if err != nil || strings.Contains(raw, `\`) || target.User != nil {
		return "", false
	}
	if target.IsAbs() {
		if (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" {
			return "", false
		}
		if !strings.EqualFold(target.Hostname(), siteHost) {
			return "", true
		}
	} else if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return "", false
	}
	return path.Clean("/" + target.Path), true
}

func checkRedirectChain(ctx context.Context, source, destination, siteHost string) error {
	seen := map[string]bool{source: true}
	for destination != "" {
		if seen[destination] {
			return &models.ValidationError{
				Message: "This redirect would create a loop.",
				Fields:  map[string][]string{"targetUrl": {"Choose a target outside this redirect chain."}},
			}
		}
		seen[destination] = true
		// Include paused rules so that resuming one cannot close a loop.
		row, err := db.Table("site_redirects").Select("target_url").WhereEq("source_path", destination).First[redirectRow](ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		destination, _ = redirectPath(row.TargetURL, siteHost)
	}
	return nil
}

func CreateRedirect(ctx context.Context, in CreateRedirectInput) (models.SiteRedirect, error) {
	source := NormalizePath(in.SourcePath)
	target := strings.TrimSpace(in.TargetURL)
	status := in.StatusCode
	if status == 0 {
		status = http.StatusMovedPermanently
	}
	if source == "" || source == "/" || strings.HasPrefix(source, "/dashboard") || strings.HasPrefix(source, "/auth") || strings.HasPrefix(source, "/setup") {
		return models.SiteRedirect{}, &models.ValidationError{
			Message: "Enter a non-reserved source path starting with /.",
			Fields:  map[string][]string{"sourcePath": {"Source path cannot be empty, /, or an admin/auth path."}},
		}
	}
	site, err := url.Parse(config.From(ctx).App.URL)
	if err != nil {
		return models.SiteRedirect{}, err
	}
	destination, valid := redirectPath(target, site.Hostname())
	if status == http.StatusGone {
		valid = target == ""
	}
	if !valid {
		return models.SiteRedirect{}, &models.ValidationError{
			Message: "Target URL must be a relative path or http/https URL.",
			Fields:  map[string][]string{"targetUrl": {"Enter a valid relative path or http/https URL."}},
		}
	}
	if err := checkRedirectChain(ctx, source, destination, site.Hostname()); err != nil {
		return models.SiteRedirect{}, err
	}
	if status != http.StatusMovedPermanently && status != http.StatusFound && status != http.StatusTemporaryRedirect && status != http.StatusPermanentRedirect && status != http.StatusGone {
		return models.SiteRedirect{}, &models.ValidationError{
			Message: "Choose a supported redirect status code (301, 302, 307, 308, or 410).",
			Fields:  map[string][]string{"statusCode": {"Unsupported redirect status code."}},
		}
	}
	dup, err := db.Table("site_redirects").WhereEq("source_path", source).Exists(ctx)
	if err != nil {
		return models.SiteRedirect{}, err
	}
	if dup {
		return models.SiteRedirect{}, &models.ValidationError{
			Message: "A redirect for that source path already exists.",
			Fields:  map[string][]string{"sourcePath": {"Source path already has a redirect."}},
		}
	}

	id, err := nanoid.New()
	if err != nil {
		return models.SiteRedirect{}, err
	}
	now := date.Now(ctx).UTC()
	notes := strings.TrimSpace(in.Notes)
	if err := db.Table("site_redirects").Insert(ctx, db.Values{
		"id":          id,
		"source_path": source,
		"target_url":  target,
		"status_code": status,
		"enabled":     true,
		"hits":        0,
		"notes":       notes,
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		return models.SiteRedirect{}, err
	}

	return models.SiteRedirect{
		ID:         id,
		SourcePath: source,
		TargetURL:  target,
		StatusCode: status,
		Enabled:    true,
		Hits:       0,
		Notes:      notes,
	}, nil
}

// RecordSlugRedirect creates or updates a single-hop 301 redirect from oldPath to newPath and
// collapses any existing redirects pointing to oldPath so multi-rename chains always resolve in one hop (B15).
func RecordSlugRedirect(ctx context.Context, oldPath, newPath string) error {
	oldNorm := NormalizePath(oldPath)
	newNorm := NormalizePath(newPath)
	if oldNorm == "" || newNorm == "" || oldNorm == newNorm || oldNorm == "/" {
		return nil
	}
	if strings.HasPrefix(oldNorm, "/dashboard") || strings.HasPrefix(oldNorm, "/auth") || strings.HasPrefix(oldNorm, "/setup") || strings.HasPrefix(oldNorm, "/api") {
		return nil
	}
	now := date.Now(ctx).UTC()
	return db.Transaction(ctx, func(ctx context.Context) error {
		// Remove any redirect originating at the newly active path so reverting a slug never loops.
		if _, err := db.Table("site_redirects").WhereEq("source_path", newNorm).Delete(ctx); err != nil {
			return err
		}
		// Collapse chains: any prior redirect targeting oldNorm now points directly to newNorm.
		if _, err := db.Table("site_redirects").
			WhereEq("target_url", oldNorm).
			Update(ctx, db.Values{"target_url": newNorm, "updated_at": now}); err != nil {
			return err
		}
		exists, err := db.Table("site_redirects").WhereEq("source_path", oldNorm).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			_, err = db.Table("site_redirects").WhereEq("source_path", oldNorm).Update(ctx, db.Values{
				"target_url":  newNorm,
				"status_code": http.StatusMovedPermanently,
				"enabled":     true,
				"updated_at":  now,
			})
			return err
		}
		id, err := nanoid.New()
		if err != nil {
			return err
		}
		return db.Table("site_redirects").Insert(ctx, db.Values{
			"id":          id,
			"source_path": oldNorm,
			"target_url":  newNorm,
			"status_code": http.StatusMovedPermanently,
			"enabled":     true,
			"hits":        0,
			"notes":       "Automatic slug change redirect",
			"created_at":  now,
			"updated_at":  now,
		})
	})
}

func ToggleRedirect(ctx context.Context, id string, enabled bool) error {
	exists, err := db.Table("site_redirects").WhereEq("id", id).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrNotFound
	}
	_, err = db.Table("site_redirects").
		WhereEq("id", id).
		Update(ctx, db.Values{"enabled": enabled, "updated_at": date.Now(ctx).UTC()})
	return err
}

func DeleteRedirect(ctx context.Context, id string) error {
	exists, err := db.Table("site_redirects").WhereEq("id", id).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrNotFound
	}
	_, err = db.Table("site_redirects").WhereEq("id", id).Delete(ctx)
	return err
}

func MatchRedirect(ctx context.Context, rawPath string) (string, int, bool, error) {
	normalized := NormalizePath(rawPath)
	if normalized == "" || normalized == "/" {
		return "", 0, false, nil
	}
	row, err := db.Table("site_redirects").
		Select("id", "source_path", "target_url", "status_code", "enabled", "hits", "notes").
		WhereEq("source_path", normalized).
		WhereEq("enabled", true).
		First[redirectRow](ctx)
	if db.IsNotFound(err) {
		return "", 0, false, nil
	}
	if err != nil {
		return "", 0, false, err
	}
	_, _ = db.Table("site_redirects").
		WhereEq("id", row.ID).
		Update(ctx, db.Values{"hits": row.Hits + 1, "updated_at": date.Now(ctx).UTC()})
	code := row.StatusCode
	if code == 0 {
		code = http.StatusMovedPermanently
	}
	return row.TargetURL, code, true, nil
}

func ListPublishedPaths(ctx context.Context) ([]string, error) {
	types, err := posttypes.List(ctx)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, pt := range types {
		if pt.ActiveID == "" {
			continue
		}
		pt, err = posttypes.Get(ctx, pt.ID, true)
		if err != nil {
			return nil, err
		}
		locales := pt.Locales
		if len(locales) == 0 {
			locales = []string{""}
		}
		for _, locale := range locales {
			slugs, err := entries.PublishedSlugs(ctx, pt, locale)
			if err != nil {
				return nil, err
			}
			collection := "/content/" + url.PathEscape(pt.Key)
			if len(slugs) > 0 {
				paths = append(paths, LocalizedPath(collection, locale, pt.DefaultLocale))
			}
			for _, slug := range slugs {
				paths = append(paths, LocalizedPath(collection+"/"+url.PathEscape(slug), locale, pt.DefaultLocale))
			}
		}
	}
	return paths, nil
}
