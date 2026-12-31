package locales

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var localeCodePattern = regexp.MustCompile(`^[a-z]{2,3}(?:-[A-Za-z0-9]{2,8})*$`)

type localeRow struct {
	Code      string    `db:"code"`
	Name      string    `db:"name"`
	IsDefault bool      `db:"is_default"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

type postTypeRevisionRow struct {
	TypeID      string `db:"type_id"`
	Key         string `db:"type_key"`
	ActiveID    string `db:"active_id"`
	CandidateID string `db:"candidate_id"`
	RevisionID  string `db:"revision_id"`
	Definition  string `db:"definition"`
}

type typeDefinition struct {
	Key           string          `json:"key,omitempty"`
	Singular      string          `json:"singular,omitempty"`
	Plural        string          `json:"plural,omitempty"`
	Description   string          `json:"description,omitempty"`
	Kind          string          `json:"kind,omitempty"`
	RoutePrefix   string          `json:"routePrefix,omitempty"`
	RouteSegment  string          `json:"routeSegment,omitempty"`
	Locales       []string        `json:"locales,omitempty"`
	DefaultLocale string          `json:"defaultLocale,omitempty"`
	Fields        json.RawMessage `json:"fields,omitempty"`
}

func validateCode(code string) (string, error) {
	code = strings.TrimSpace(code)
	if !localeCodePattern.MatchString(code) {
		return "", &models.ValidationError{
			Message: "Enter a valid BCP-47 locale code such as en, fr, or en-US.",
			Fields:  map[string][]string{"code": {"Enter a valid BCP-47 locale code."}},
		}
	}
	return code, nil
}

func toModel(row localeRow) models.Locale {
	return models.Locale{
		Code:      row.Code,
		Name:      row.Name,
		IsDefault: row.IsDefault,
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// List returns all registered locales ordered with the default locale first.
func List(ctx context.Context) ([]models.Locale, error) {
	rows, err := db.Table("cms_locales").
		Select("code", "name", "is_default", "created_at", "updated_at").
		OrderByDesc("is_default").
		OrderBy("code").
		Get[localeRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.Locale, 0, len(rows))
	for _, r := range rows {
		out = append(out, toModel(r))
	}
	return out, nil
}

// DefaultCode returns the current default locale code.
func DefaultCode(ctx context.Context) (string, error) {
	row, err := db.Table("cms_locales").
		Select("code").
		WhereEq("is_default", true).
		First[struct {
		Code string `db:"code"`
	}](ctx)
	if err == nil && row.Code != "" {
		return row.Code, nil
	}
	if err != nil && !db.IsNotFound(err) {
		return "", err
	}
	installed, err := models.InstalledCMS(ctx)
	if err == nil {
		if lang := strings.TrimSpace(installed.Settings().Language); lang != "" {
			return lang, nil
		}
	}
	return "en", nil
}

// Create registers a new locale and optionally designates it as the default locale.
func Create(ctx context.Context, actor, code, name string, makeDefault bool) (models.Locale, error) {
	code, err := validateCode(code)
	if err != nil {
		return models.Locale{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = code
	}
	if len(name) > 80 {
		return models.Locale{}, &models.ValidationError{
			Message: "Locale name must be 80 characters or fewer.",
			Fields:  map[string][]string{"name": {"Keep locale names within 80 characters."}},
		}
	}

	now := date.Now(ctx).UTC()
	var created models.Locale
	err = db.Transaction(ctx, func(ctx context.Context) error {
		exists, err := db.Table("cms_locales").WhereEq("code", code).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			return &models.ValidationError{
				Message: "Locale already exists.",
				Fields:  map[string][]string{"code": {"That locale code is already registered."}},
			}
		}
		anyExisting, err := db.Table("cms_locales").Exists(ctx)
		if err != nil {
			return err
		}
		isDefault := makeDefault || !anyExisting
		if isDefault {
			if _, err := db.Table("cms_locales").Update(ctx, db.Values{
				"is_default": false,
				"updated_at": now,
			}); err != nil {
				return err
			}
		}
		if err := db.Table("cms_locales").Insert(ctx, db.Values{
			"code":       code,
			"name":       name,
			"is_default": isDefault,
			"created_at": now,
			"updated_at": now,
		}); err != nil {
			return err
		}
		if isDefault {
			if err := syncSiteAndTypeDefaults(ctx, code); err != nil {
				return err
			}
		}
		created = models.Locale{
			Code:      code,
			Name:      name,
			IsDefault: isDefault,
			CreatedAt: now.Format(time.RFC3339Nano),
			UpdatedAt: now.Format(time.RFC3339Nano),
		}
		return nil
	})
	if err != nil {
		return models.Locale{}, err
	}
	if strings.TrimSpace(actor) != "" {
		_, _ = auditactions.Record(ctx, "locale.created", actor, "locale", code, map[string]any{
			"name":      name,
			"isDefault": created.IsDefault,
		})
	}
	return created, nil
}

// SetDefault switches the active default locale across cms_locales, site settings,
// and localized post types that include the target locale (D11).
func SetDefault(ctx context.Context, actor, code string) (models.Locale, error) {
	code, err := validateCode(code)
	if err != nil {
		return models.Locale{}, err
	}
	now := date.Now(ctx).UTC()
	var updated models.Locale
	err = db.Transaction(ctx, func(ctx context.Context) error {
		row, err := db.Table("cms_locales").
			Select("code", "name", "is_default", "created_at", "updated_at").
			WhereEq("code", code).
			First[localeRow](ctx)
		if db.IsNotFound(err) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := db.Table("cms_locales").Update(ctx, db.Values{
			"is_default": false,
			"updated_at": now,
		}); err != nil {
			return err
		}
		if _, err := db.Table("cms_locales").WhereEq("code", code).Update(ctx, db.Values{
			"is_default": true,
			"updated_at": now,
		}); err != nil {
			return err
		}
		if err := syncSiteAndTypeDefaults(ctx, code); err != nil {
			return err
		}
		row.IsDefault = true
		row.UpdatedAt = now
		updated = toModel(row)
		return nil
	})
	if err != nil {
		return models.Locale{}, err
	}
	if strings.TrimSpace(actor) != "" {
		_, _ = auditactions.Record(ctx, "locale.default_changed", actor, "locale", code, map[string]any{
			"defaultLocale": code,
		})
	}
	return updated, nil
}

func syncSiteAndTypeDefaults(ctx context.Context, code string) error {
	installed, err := models.InstalledCMS(ctx)
	if err == nil && installed.AuthMode != "" {
		site := installed.Settings()
		if site.Language != code {
			site.Language = code
			if err := site.Update(ctx); err != nil {
				return err
			}
		}
	}
	rows, err := loadCurrentTypeRevisions(ctx)
	if err != nil {
		return err
	}
	seenRev := map[string]bool{}
	for _, r := range rows {
		if seenRev[r.RevisionID] {
			continue
		}
		seenRev[r.RevisionID] = true
		var def map[string]any
		if err := json.Unmarshal([]byte(r.Definition), &def); err != nil {
			continue
		}
		localesList := extractStringSlice(def["locales"])
		if len(localesList) == 0 || !slices.Contains(localesList, code) {
			continue
		}
		if def["defaultLocale"] == code {
			continue
		}
		def["defaultLocale"] = code
		encoded, err := json.Marshal(def)
		if err != nil {
			return err
		}
		if _, err := db.Table("type_revisions").WhereEq("id", r.RevisionID).Update(ctx, db.Values{
			"definition": string(encoded),
		}); err != nil {
			return err
		}
	}
	return nil
}

func loadCurrentTypeRevisions(ctx context.Context) ([]postTypeRevisionRow, error) {
	types, err := db.Table("post_types").
		Select("id", "type_key", "active_id", "candidate_id").
		OrderBy("type_key").
		Get[struct {
		ID          string `db:"id"`
		Key         string `db:"type_key"`
		ActiveID    string `db:"active_id"`
		CandidateID string `db:"candidate_id"`
	}](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]postTypeRevisionRow, 0, len(types)*2)
	for _, pt := range types {
		revIDs := make([]string, 0, 2)
		if pt.ActiveID != "" {
			revIDs = append(revIDs, pt.ActiveID)
		}
		if pt.CandidateID != "" && pt.CandidateID != pt.ActiveID {
			revIDs = append(revIDs, pt.CandidateID)
		}
		for _, revID := range revIDs {
			rev, err := db.Table("type_revisions").
				Select("id", "definition").
				WhereEq("id", revID).
				First[struct {
				ID         string `db:"id"`
				Definition string `db:"definition"`
			}](ctx)
			if err != nil {
				continue
			}
			out = append(out, postTypeRevisionRow{
				TypeID:      pt.ID,
				Key:         pt.Key,
				ActiveID:    pt.ActiveID,
				CandidateID: pt.CandidateID,
				RevisionID:  rev.ID,
				Definition:  rev.Definition,
			})
		}
	}
	return out, nil
}

func extractStringSlice(raw any) []string {
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// PreviewDelete calculates affected post types, variants, links, and surviving locales
// before destructive locale removal, enforcing the default-locale removal guard (D11).
func PreviewDelete(ctx context.Context, code string) (models.LocaleDeleteImpact, error) {
	code, err := validateCode(code)
	if err != nil {
		return models.LocaleDeleteImpact{}, err
	}
	target, err := db.Table("cms_locales").
		Select("code", "name", "is_default").
		WhereEq("code", code).
		First[struct {
		Code      string `db:"code"`
		Name      string `db:"name"`
		IsDefault bool   `db:"is_default"`
	}](ctx)
	if db.IsNotFound(err) {
		return models.LocaleDeleteImpact{}, models.ErrNotFound
	}
	if err != nil {
		return models.LocaleDeleteImpact{}, err
	}

	allLocales, err := List(ctx)
	if err != nil {
		return models.LocaleDeleteImpact{}, err
	}
	surviving := make([]string, 0, len(allLocales))
	for _, l := range allLocales {
		if l.Code != code {
			surviving = append(surviving, l.Code)
		}
	}

	revs, err := loadCurrentTypeRevisions(ctx)
	if err != nil {
		return models.LocaleDeleteImpact{}, err
	}
	seenTypes := map[string]bool{}
	affectedTypes := make([]models.AffectedLocaleType, 0)
	typeDefaultBlocked := false
	for _, r := range revs {
		if seenTypes[r.TypeID] {
			continue
		}
		var def typeDefinition
		if err := json.Unmarshal([]byte(r.Definition), &def); err != nil {
			continue
		}
		if !slices.Contains(def.Locales, code) {
			continue
		}
		seenTypes[r.TypeID] = true
		isTypeDefault := def.DefaultLocale == code
		if isTypeDefault {
			typeDefaultBlocked = true
		}
		name := def.Plural
		if name == "" {
			name = r.Key
		}
		affectedTypes = append(affectedTypes, models.AffectedLocaleType{
			TypeID:    r.TypeID,
			Key:       r.Key,
			Name:      name,
			IsDefault: isTypeDefault,
		})
	}

	variants, err := db.Table("document_variants").
		Select("id").
		WhereEq("locale", code).
		Get[struct {
		ID string `db:"id"`
	}](ctx)
	if err != nil {
		return models.LocaleDeleteImpact{}, err
	}
	variantIDs := make([]string, 0, len(variants))
	for _, v := range variants {
		variantIDs = append(variantIDs, v.ID)
	}

	linkCount := 0
	if len(variantIDs) > 0 {
		contentRevs, err := db.Table("content_revisions").
			Select("id").
			WhereIn("variant_id", variantIDs).
			Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return models.LocaleDeleteImpact{}, err
		}
		revIDs := make([]string, 0, len(contentRevs))
		for _, cr := range contentRevs {
			revIDs = append(revIDs, cr.ID)
		}
		if len(revIDs) > 0 {
			refCount, err := db.Table("revision_references").WhereIn("revision_id", revIDs).Count(ctx)
			if err != nil {
				return models.LocaleDeleteImpact{}, err
			}
			mediaRefCount, err := db.Table("revision_media_references").WhereIn("revision_id", revIDs).Count(ctx)
			if err != nil {
				return models.LocaleDeleteImpact{}, err
			}
			linkCount = int(refCount + mediaRefCount)
		}
	}

	isDefault := target.IsDefault || typeDefaultBlocked
	blockedReason := ""
	if target.IsDefault {
		blockedReason = "Cannot delete the current default locale. Switch the default locale first."
	} else if typeDefaultBlocked {
		blockedReason = "Cannot delete a locale that is still the default locale for a post type."
	}

	return models.LocaleDeleteImpact{
		Code:                 code,
		IsDefault:            isDefault,
		BlockedReason:        blockedReason,
		AffectedTypes:        affectedTypes,
		AffectedVariantCount: len(variantIDs),
		AffectedLinkCount:    linkCount,
		SurvivingLocales:     surviving,
	}, nil
}

// Delete removes a non-default locale and its variants/references inside a transaction (D11).
func Delete(ctx context.Context, actor, code string, confirm bool) (models.LocaleDeleteImpact, error) {
	impact, err := PreviewDelete(ctx, code)
	if err != nil {
		return models.LocaleDeleteImpact{}, err
	}
	if impact.IsDefault || impact.BlockedReason != "" {
		return impact, &models.ValidationError{
			Message: impact.BlockedReason,
			Fields:  map[string][]string{"code": {impact.BlockedReason}},
		}
	}
	if (impact.AffectedVariantCount > 0 || len(impact.AffectedTypes) > 0) && !confirm {
		return impact, &models.ValidationError{
			Message: "Confirm destructive locale removal after reviewing affected types and variants.",
			Fields:  map[string][]string{"confirm": {"Set confirm=true to remove this locale and its variants."}},
		}
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		variants, err := db.Table("document_variants").
			Select("id").
			WhereEq("locale", impact.Code).
			Get[struct {
			ID string `db:"id"`
		}](ctx)
		if err != nil {
			return err
		}
		variantIDs := make([]string, 0, len(variants))
		for _, v := range variants {
			variantIDs = append(variantIDs, v.ID)
		}
		if len(variantIDs) > 0 {
			contentRevs, err := db.Table("content_revisions").
				Select("id").
				WhereIn("variant_id", variantIDs).
				Get[struct {
				ID string `db:"id"`
			}](ctx)
			if err != nil {
				return err
			}
			revIDs := make([]string, 0, len(contentRevs))
			for _, cr := range contentRevs {
				revIDs = append(revIDs, cr.ID)
			}
			if len(revIDs) > 0 {
				if _, err := db.Table("revision_references").WhereIn("revision_id", revIDs).Delete(ctx); err != nil {
					return err
				}
				if _, err := db.Table("revision_media_references").WhereIn("revision_id", revIDs).Delete(ctx); err != nil {
					return err
				}
				if _, err := db.Table("term_assignments").WhereIn("revision_id", revIDs).Delete(ctx); err != nil {
					return err
				}
			}
			if _, err := db.Table("content_revisions").WhereIn("variant_id", variantIDs).Delete(ctx); err != nil {
				return err
			}
			if _, err := db.Table("document_variants").WhereIn("id", variantIDs).Delete(ctx); err != nil {
				return err
			}
		}
		if _, err := db.Table("field_unique_claims").WhereEq("locale", impact.Code).Delete(ctx); err != nil {
			return err
		}

		// Strip removed locale from affected post type definitions, preserving surviving locales.
		revs, err := loadCurrentTypeRevisions(ctx)
		if err != nil {
			return err
		}
		seenRev := map[string]bool{}
		for _, r := range revs {
			if seenRev[r.RevisionID] {
				continue
			}
			seenRev[r.RevisionID] = true
			var def map[string]any
			if err := json.Unmarshal([]byte(r.Definition), &def); err != nil {
				continue
			}
			localesList := extractStringSlice(def["locales"])
			if !slices.Contains(localesList, impact.Code) {
				continue
			}
			nextLocales := make([]string, 0, len(localesList)-1)
			for _, l := range localesList {
				if l != impact.Code {
					nextLocales = append(nextLocales, l)
				}
			}
			def["locales"] = nextLocales
			encoded, err := json.Marshal(def)
			if err != nil {
				return err
			}
			if _, err := db.Table("type_revisions").WhereEq("id", r.RevisionID).Update(ctx, db.Values{
				"definition": string(encoded),
			}); err != nil {
				return err
			}
		}

		_, err = db.Table("cms_locales").WhereEq("code", impact.Code).Delete(ctx)
		return err
	})
	if err != nil {
		return models.LocaleDeleteImpact{}, err
	}

	if strings.TrimSpace(actor) != "" {
		_, _ = auditactions.Record(ctx, "locale.deleted", actor, "locale", impact.Code, map[string]any{
			"affectedTypes":        len(impact.AffectedTypes),
			"affectedVariantCount": impact.AffectedVariantCount,
			"affectedLinkCount":    impact.AffectedLinkCount,
			"survivingLocales":     impact.SurvivingLocales,
		})
	}
	return impact, nil
}
