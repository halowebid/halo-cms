package entries

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
)

type Input struct {
	SchemaRevision  string
	ExpectedDraft   string
	ExpectedVersion string `json:",omitempty"`
	OperationID     string
	Locale          string
	ChangesJSON     string
	ClearJSON       string
	// SkipHistory prunes the immediately superseded draft/published snapshot
	// when API revision history recording is disabled (D14).
	SkipHistory bool
}

type document struct {
	ID      string `db:"id"`
	Title   string `db:"title"`
	Status  string `db:"status"`
	Creator string `db:"creator"`
}

type variant struct {
	ID                string     `db:"id"`
	Locale            string     `db:"locale"`
	DraftID           string     `db:"draft_id"`
	TrashedDraftID    string     `db:"trashed_draft_id"`
	PublishedID       string     `db:"published_id"`
	SharedPublishedID string     `db:"shared_published_id"`
	PublishedAt       *time.Time `db:"published_at"`
	FirstPublishedAt  *time.Time `db:"first_published_at"`
	Version           int        `db:"version"`
}

func formatOptionalTime(ts *time.Time) string {
	if ts == nil {
		return ""
	}
	return ts.UTC().Format(time.RFC3339Nano)
}

func publicationState(draftID, publishedID string) string {
	if publishedID == "" {
		return "draft"
	}
	if publishedID == draftID {
		return "published"
	}
	return "modified"
}

type revision struct {
	Payload string `db:"payload"`
}
type operationResult struct {
	Fingerprint string `db:"fingerprint"`
	DocumentID  string `db:"document_id"`
}
type typeState struct {
	Generation int `db:"generation"`
}

func invalid(message string) error  { return fmt.Errorf("%w: %s", models.ErrInvalid, message) }
func conflict(message string) error { return fmt.Errorf("%w: %s", models.ErrConflict, message) }

func defaultLocaleFor(pt models.PostType) string {
	if len(pt.Locales) > 0 {
		return pt.DefaultLocale
	}
	return ""
}

func resolveLocale(pt models.PostType, requested string) (string, bool, error) {
	if len(pt.Locales) == 0 {
		if requested != "" {
			return "", false, invalid("This post type does not support locales.")
		}
		return "", true, nil
	}
	if requested == "" {
		return pt.DefaultLocale, true, nil
	}
	if !slices.Contains(pt.Locales, requested) {
		return "", false, invalid("Unsupported locale.")
	}
	return requested, requested == pt.DefaultLocale, nil
}

func matchingDocuments(scope models.AccessScope, pt models.PostType, search, status string) *db.Query {
	query := db.Table("documents").WhereEq("documents.type_id", pt.ID)
	if scope.OwnContentOnly {
		query = query.WhereEq("documents.creator", scope.Actor)
	}
	if status == "draft" || status == "in_trash" {
		query = query.WhereEq("documents.status", status)
	}
	if search != "" {
		if !scope.CanReadDocumentTitle(pt) {
			return nil
		}
		if !scope.ForOtherCreators().CanReadDocumentTitle(pt) {
			query = query.WhereEq("documents.creator", scope.Actor)
		}
		query = query.Where("documents.title", "like", "%"+search+"%")
	}
	return query
}

func List(ctx context.Context, scope models.AccessScope, typeID, search, status string, page int) ([]models.Entry, bool, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return nil, false, err
	}
	scope, allowed := scope.ForContentAction(pt.Key, "read")
	if !allowed {
		return nil, false, models.ErrForbidden
	}
	if page < 1 {
		page = 1
	}
	if page > 1000000 {
		return nil, false, invalid("Page is too large.")
	}
	query := matchingDocuments(scope, pt, search, status)
	if query == nil {
		return []models.Entry{}, false, nil
	}
	rows, err := query.OrderByDesc("updated_at").OrderBy("id").Offset((page - 1) * 20).Limit(21).Get[document](ctx)
	if err != nil {
		return nil, false, err
	}
	more := len(rows) > 20
	if more {
		rows = rows[:20]
	}
	defLocale := defaultLocaleFor(pt)
	result := make([]models.Entry, 0, len(rows))
	for _, row := range rows {
		rowScope := scope.ForCreator(row.Creator)
		if !rowScope.CanReadDocumentTitle(pt) {
			row.Title = ""
		}
		if !rowScope.CanAccessLocale(pt.Key, defLocale) {
			result = append(result, models.Entry{ID: row.ID, Status: row.Status, Values: map[string]json.RawMessage{}})
			continue
		}
		v, err := findVariant(ctx, row.ID, defLocale)
		if err != nil {
			return nil, false, err
		}
		result = append(result, models.Entry{
			ID:               row.ID,
			Title:            row.Title,
			Status:           row.Status,
			Locale:           defLocale,
			DraftID:          v.DraftID,
			Version:          strconv.Itoa(v.Version),
			PublishedID:      v.PublishedID,
			PublishedAt:      formatOptionalTime(v.PublishedAt),
			FirstPublishedAt: formatOptionalTime(v.FirstPublishedAt),
			PublicationState: publicationState(v.DraftID, v.PublishedID),
			Values:           map[string]json.RawMessage{},
		})
	}
	return result, more, nil
}

func findDocument(ctx context.Context, typeID, id string) (document, error) {
	row, err := db.Table("documents").WhereEq("type_id", typeID).WhereEq("id", id).First[document](ctx)
	if db.IsNotFound(err) {
		return row, models.ErrNotFound
	}
	return row, err
}

func findVariant(ctx context.Context, id, locale string) (variant, error) {
	row, err := db.Table("document_variants").WhereEq("document_id", id).WhereEq("locale", locale).First[variant](ctx)
	if db.IsNotFound(err) {
		return row, models.ErrNotFound
	}
	return row, err
}

func listVariants(ctx context.Context, id string) ([]variant, error) {
	return db.Table("document_variants").WhereEq("document_id", id).OrderBy("locale").Get[variant](ctx)
}

func Get(ctx context.Context, scope models.AccessScope, typeID, id, requestedLocale string) (models.Entry, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return models.Entry{}, err
	}
	scope, allowed := scope.ForContentAction(pt.Key, "read")
	if !allowed {
		return models.Entry{}, models.ErrForbidden
	}
	row, err := findDocument(ctx, typeID, id)
	if err != nil {
		return models.Entry{}, err
	}
	if scope.OwnContentOnly && row.Creator != scope.Actor {
		return models.Entry{}, models.ErrNotFound
	}
	return hydrateEntry(ctx, pt, scope, row, requestedLocale)
}

func FindSingleton(ctx context.Context, scope models.AccessScope, typeID, requestedLocale string) (models.Entry, bool, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return models.Entry{}, false, err
	}
	scope, allowed := scope.ForContentAction(pt.Key, "read")
	if !allowed {
		return models.Entry{}, false, models.ErrForbidden
	}
	row, err := db.Table("documents").WhereEq("type_id", typeID).WhereEq("slot", "singleton").First[document](ctx)
	if db.IsNotFound(err) {
		return models.Entry{}, false, nil
	}
	if err != nil {
		return models.Entry{}, false, err
	}
	if scope.OwnContentOnly && row.Creator != scope.Actor {
		return models.Entry{}, false, models.ErrNotFound
	}
	entry, err := hydrateEntry(ctx, pt, scope, row, requestedLocale)
	if err != nil {
		return models.Entry{}, false, err
	}
	return entry, true, nil
}

func hydrateEntry(ctx context.Context, pt models.PostType, scope models.AccessScope, row document, requestedLocale string) (models.Entry, error) {
	scope = scope.ForCreator(row.Creator)
	if !scope.CanReadDocumentTitle(pt) {
		row.Title = ""
	}
	locale, isDefault, err := resolveLocale(pt, requestedLocale)
	if err != nil {
		return models.Entry{}, err
	}
	if locale != "" && !scope.CanAccessLocale(pt.Key, locale) {
		return models.Entry{}, models.ErrForbidden
	}
	defLocale := defaultLocaleFor(pt)
	defVariant, err := findVariant(ctx, row.ID, defLocale)
	if err != nil {
		return models.Entry{}, err
	}
	defValues, err := loadValues(ctx, defVariant)
	if err != nil {
		return models.Entry{}, err
	}
	var available, trashed []string
	if len(pt.Locales) > 0 {
		allVariants, err := listVariants(ctx, row.ID)
		if err != nil {
			return models.Entry{}, err
		}
		for _, item := range allVariants {
			if item.TrashedDraftID != "" && scope.CanAccessLocale(pt.Key, item.Locale) {
				trashed = append(trashed, item.Locale)
			}
			if item.DraftID != "" && scope.CanAccessLocale(pt.Key, item.Locale) {
				available = append(available, item.Locale)
			}
		}
	}
	if isDefault {
		return models.Entry{
			ID:               row.ID,
			Title:            row.Title,
			Status:           row.Status,
			Locale:           locale,
			AvailableLocales: available,
			TrashedLocales:   trashed,
			Version:          strconv.Itoa(defVariant.Version),
			DraftID:          defVariant.DraftID,
			TrashedDraftID:   defVariant.TrashedDraftID,
			PublishedID:      defVariant.PublishedID,
			PublishedAt:      formatOptionalTime(defVariant.PublishedAt),
			FirstPublishedAt: formatOptionalTime(defVariant.FirstPublishedAt),
			PublicationState: publicationState(defVariant.DraftID, defVariant.PublishedID),
			Values:           filterReadableValues(pt, scope, locale, defValues),
		}, nil
	}
	locVariant, err := findVariant(ctx, row.ID, locale)
	if err == nil {
		locValues, loadErr := loadValues(ctx, locVariant)
		if loadErr != nil {
			return models.Entry{}, loadErr
		}
		var fallbackShared map[string]json.RawMessage
		if locVariant.SharedPublishedID != "" {
			fallbackShared, _ = loadRevisionValues(ctx, defVariant.ID, locVariant.SharedPublishedID)
		}
		syncedShared, syncErr := ResolveSharedValuesForLocale(ctx, pt, locale, defVariant.ID, defValues, fallbackShared, false)
		if syncErr != nil {
			return models.Entry{}, syncErr
		}
		merged := mergeSharedAndLocalized(pt.Fields, syncedShared, locValues)
		return models.Entry{
			ID:               row.ID,
			Title:            row.Title,
			Status:           row.Status,
			Locale:           locale,
			AvailableLocales: available,
			TrashedLocales:   trashed,
			Version:          strconv.Itoa(locVariant.Version),
			DraftID:          locVariant.DraftID,
			TrashedDraftID:   locVariant.TrashedDraftID,
			PublishedID:      locVariant.PublishedID,
			PublishedAt:      formatOptionalTime(locVariant.PublishedAt),
			FirstPublishedAt: formatOptionalTime(locVariant.FirstPublishedAt),
			PublicationState: publicationState(locVariant.DraftID, locVariant.PublishedID),
			Values:           filterReadableValues(pt, scope, locale, merged),
		}, nil
	}
	if err != models.ErrNotFound {
		return models.Entry{}, err
	}
	syncedShared, syncErr := ResolveSharedValuesForLocale(ctx, pt, locale, defVariant.ID, defValues, nil, false)
	if syncErr != nil {
		return models.Entry{}, syncErr
	}
	merged := mergeSharedAndLocalized(pt.Fields, syncedShared, nil)
	return models.Entry{
		ID:               row.ID,
		Title:            row.Title,
		Status:           row.Status,
		Locale:           locale,
		AvailableLocales: available,
		TrashedLocales:   trashed,
		DraftID:          "",
		PublicationState: "draft",
		Values:           filterReadableValues(pt, scope, locale, merged),
	}, nil
}

func filterReadableValues(pt models.PostType, scope models.AccessScope, locale string, values map[string]json.RawMessage) map[string]json.RawMessage {
	if scope.FullAdmin {
		return values
	}
	filtered := make(map[string]json.RawMessage, len(values))
	for _, field := range pt.Fields {
		if !scope.CanEditFieldInLocale(pt.Key, field.Key, locale) {
			continue
		}
		if raw, ok := values[field.ID]; ok {
			filtered[field.ID] = raw
		}
	}
	return filtered
}

func FilterPostTypeForScope(pt models.PostType, scope models.AccessScope) models.PostType {
	if scope.FullAdmin || len(scope.DeniedFields) == 0 {
		return pt
	}
	visible := make([]models.Field, 0, len(pt.Fields))
	for _, field := range pt.Fields {
		if scope.CanAccessField(pt.Key, field.Key) {
			visible = append(visible, field)
		}
	}
	pt.Fields = visible
	return pt
}

func mergeSharedAndLocalized(fields []models.Field, sharedSource, localizedSource map[string]json.RawMessage) map[string]json.RawMessage {
	merged := map[string]json.RawMessage{}
	for _, field := range fields {
		if field.Localized {
			if raw, ok := localizedSource[field.ID]; ok {
				merged[field.ID] = raw
			}
		} else if raw, ok := sharedSource[field.ID]; ok {
			merged[field.ID] = raw
		}
	}
	return merged
}

func pickLocalizedValues(fields []models.Field, values map[string]json.RawMessage) map[string]json.RawMessage {
	subset := map[string]json.RawMessage{}
	for _, field := range fields {
		if field.Localized {
			if raw, ok := values[field.ID]; ok {
				subset[field.ID] = raw
			}
		}
	}
	return subset
}

func localizedFieldsOnly(fields []models.Field) []models.Field {
	subset := make([]models.Field, 0, len(fields))
	for _, field := range fields {
		if field.Localized {
			subset = append(subset, field)
		}
	}
	return subset
}

func loadValues(ctx context.Context, v variant) (map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if v.DraftID == "" {
		return values, nil
	}
	r, err := db.Table("content_revisions").WhereEq("id", v.DraftID).WhereEq("variant_id", v.ID).First[revision](ctx)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(r.Payload), &values); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, fmt.Errorf("invalid stored draft payload")
	}
	return values, nil
}

func digest(value []byte) string { sum := sha256.Sum256(value); return hex.EncodeToString(sum[:]) }
func commandFingerprint(actor, typeID, id, operation string, input Input) string {
	data, _ := json.Marshal(struct {
		Actor, TypeID, ID, Operation string
		Input                        Input
	}{actor, typeID, id, operation, input})
	return digest(data)
}

func Write(ctx context.Context, scope models.AccessScope, typeID, id, operation string, input Input) (string, error) {
	actor := scope.Actor
	if actor == "" || input.OperationID == "" || len(input.OperationID) > 255 || len(input.ChangesJSON) > 262144 || len(input.ClearJSON) > 262144 {
		return "", invalid("Invalid write request.")
	}
	if operation != "create" && operation != "update" && operation != "autosave" && operation != "duplicate" && operation != "trash" && operation != "restore" {
		return "", invalid("Invalid operation.")
	}
	if (operation == "create") != (id == "") {
		return "", invalid("Invalid document.")
	}
	keyBytes, _ := json.Marshal([]string{actor, input.OperationID})
	key := digest(keyBytes)
	fingerprint := commandFingerprint(actor, typeID, id, operation, input)
	result := ""
	err := db.Transaction(ctx, func(ctx context.Context) error {
		pt, err := posttypes.Get(ctx, typeID, true)
		if err != nil {
			return err
		}
		var publishScope models.AccessScope
		action := "update"
		switch operation {
		case "create", "duplicate":
			action = "create"
		case "trash", "restore":
			action = "delete"
		}
		if pt.DraftsDisabled && (action == "create" || action == "update") {
			var ok bool
			publishScope, ok = scope.ForContentAction(pt.Key, "publish")
			if !ok || !publishScope.CanPublishContent {
				return models.ErrForbidden
			}
		}
		referenceScope := scope
		scope, allowed := scope.ForContentAction(pt.Key, action)
		if !allowed {
			return models.ErrForbidden
		}
		previous, err := db.Table("entry_operations").WhereEq("id", key).First[operationResult](ctx)
		if err == nil {
			if !matchesFingerprint(previous.Fingerprint, fingerprint) {
				return invalid("Operation ID was already used.")
			}
			if _, err := findDocument(ctx, typeID, previous.DocumentID); err != nil {
				return err
			}
			result = previous.DocumentID
			return nil
		}
		if !db.IsNotFound(err) {
			return err
		}
		if input.SchemaRevision == "" || input.SchemaRevision != pt.ActiveID {
			return conflict("The active schema has changed.")
		}
		state, err := db.Table("post_types").WhereEq("id", typeID).WhereEq("active_id", input.SchemaRevision).First[typeState](ctx)
		if db.IsNotFound(err) {
			return conflict("The active schema has changed.")
		}
		if err != nil {
			return err
		}
		changed, err := db.Table("post_types").WhereEq("id", typeID).WhereEq("active_id", input.SchemaRevision).WhereEq("generation", state.Generation).Update(ctx, db.Values{"generation": state.Generation + 1})
		if err != nil {
			return err
		}
		if changed != 1 {
			return conflict("The active schema has changed.")
		}
		locale, isDefault, err := resolveLocale(pt, input.Locale)
		if err != nil {
			return err
		}
		if publishScope.CanPublishContent && !publishScope.CanAccessLocale(pt.Key, locale) {
			return models.ErrForbidden
		}
		if locale != "" && !scope.CanAccessLocale(pt.Key, locale) {
			return models.ErrForbidden
		}
		if operation == "create" && !isDefault {
			return invalid("Create new entries in the default locale first.")
		}
		defLocale := defaultLocaleFor(pt)
		now := date.Now(ctx).UTC()
		var row document
		var v variant
		creatingLocaleVariant := false
		values := map[string]json.RawMessage{}
		if operation != "create" {
			row, err = findDocument(ctx, typeID, id)
			if err != nil {
				return err
			}
			if (scope.OwnContentOnly || publishScope.OwnContentOnly) && row.Creator != scope.Actor {
				return models.ErrNotFound
			}
			scope = scope.ForCreator(row.Creator)
			if !scope.CanAccessLocale(pt.Key, locale) || (publishScope.CanPublishContent && !publishScope.ForCreator(row.Creator).CanAccessLocale(pt.Key, locale)) {
				return models.ErrNotFound
			}
			defV, err := findVariant(ctx, id, defLocale)
			if err != nil {
				return err
			}
			defValues, err := loadValues(ctx, defV)
			if err != nil {
				return err
			}
			if isDefault || operation == "duplicate" {
				v = defV
				if input.ExpectedDraft == "" || input.ExpectedDraft != v.DraftID {
					return conflict("The draft has changed.")
				}
				values = defValues
			} else {
				locV, err := findVariant(ctx, id, locale)
				if err == models.ErrNotFound {
					if operation == "trash" || operation == "restore" || input.ExpectedDraft != "" {
						return conflict("The draft has changed.")
					}
					creatingLocaleVariant = true
					values = mergeSharedAndLocalized(pt.Fields, defValues, nil)
				} else if err != nil {
					return err
				} else {
					if input.ExpectedDraft == "" || input.ExpectedDraft != locV.DraftID {
						return conflict("The draft has changed.")
					}
					v = locV
					locValues, err := loadValues(ctx, locV)
					if err != nil {
						return err
					}
					values = mergeSharedAndLocalized(pt.Fields, defValues, locValues)
				}
			}
		} else if input.ExpectedDraft != "" {
			return invalid("Invalid draft revision.")
		}
		if operation == "create" || creatingLocaleVariant {
			for _, field := range pt.Fields {
				if field.BooleanDefault != nil && (isDefault || field.Localized) {
					values[field.ID] = json.RawMessage(strconv.FormatBool(*field.BooleanDefault))
				}
			}
		}
		passwords := make(map[string]json.RawMessage)
		// Discard can restore an earlier draft ID. A delayed autosave must not reuse it.
		if operation == "autosave" && v.ID != "" && (input.ExpectedVersion != "" || v.DraftID == v.PublishedID) && input.ExpectedVersion != strconv.Itoa(v.Version) {
			return conflict("The draft changed. Reload before saving.")
		}
		if operation == "create" || operation == "update" || operation == "autosave" {
			values, err = applyChanges(pt, scope, values, input, locale, !isDefault, passwords)
			if err != nil {
				return err
			}
		} else if input.ChangesJSON != "" || input.ClearJSON != "" {
			return invalid("Unexpected field changes.")
		}
		if operation == "create" || operation == "duplicate" {
			if pt.Kind == "singleton" && operation == "duplicate" {
				return invalid("Singleton entries cannot be duplicated.")
			}
			if operation == "duplicate" {
				for _, field := range pt.Fields {
					if field.IsUnique() {
						delete(values, field.ID)
					}
				}
				if err := regenerateNestedIDs(pt.Fields, values); err != nil {
					return err
				}
			}
			newID, err := nanoid.New()
			if err != nil {
				return err
			}
			variantID, err := nanoid.New()
			if err != nil {
				return err
			}
			slot := newID
			if pt.Kind == "singleton" {
				slot = "singleton"
			}
			if pt.Kind == "singleton" {
				_, err := db.Table("documents").WhereEq("type_id", typeID).WhereEq("slot", slot).First[document](ctx)
				if err == nil {
					return invalid("This singleton already has an entry.")
				}
				if !db.IsNotFound(err) {
					return err
				}
			}
			row = document{ID: newID, Title: titleFor(pt.Fields, values), Status: "draft"}
			if err := db.Table("documents").Insert(ctx, db.Values{"id": newID, "type_id": typeID, "slot": slot, "title": row.Title, "status": row.Status, "creator": actor, "created_at": now, "updated_at": now}); err != nil {
				if pt.Kind == "singleton" && db.IsUniqueViolation(err) {
					return invalid("This singleton already has an entry.")
				}
				return err
			}
			v = variant{ID: variantID, Locale: defLocale}
			if err := db.Table("document_variants").Insert(ctx, db.Values{"id": variantID, "document_id": newID, "locale": defLocale, "draft_id": "", "published_id": "", "version": 0}); err != nil {
				return err
			}
			locale = defLocale
			isDefault = true
		}
		if operation == "trash" || operation == "restore" {
			want, next := "draft", "in_trash"
			if operation == "restore" {
				want, next = "in_trash", "draft"
			}
			if row.Status != want {
				return invalid("Entry status has changed.")
			}
			allVariants, err := listVariants(ctx, id)
			if err != nil {
				return err
			}
			publication, canPublish := referenceScope.ForContentAction(pt.Key, "publish")
			publication = publication.ForCreator(row.Creator)
			matched := input.ExpectedVersion == ""
			for _, item := range allVariants {
				if item.Locale == locale && input.ExpectedVersion != "" {
					matched = input.ExpectedVersion == strconv.Itoa(item.Version)
				}
				if !scope.CanAccessLocale(pt.Key, item.Locale) {
					return models.ErrForbidden
				}
				if operation == "trash" && item.PublishedID != "" && referenceScope.HasContentMatrix() {
					if !canPublish || !publication.CanPublishContent || !publication.CanAccessLocale(pt.Key, item.Locale) || (publication.OwnContentOnly && row.Creator != scope.Actor) {
						return models.ErrForbidden
					}
				}
			}
			if !matched {
				return conflict("The entry has changed.")
			}
			count, err := db.Table("documents").WhereEq("id", id).WhereEq("status", want).Update(ctx, db.Values{"status": next, "updated_at": now})
			if err != nil {
				return err
			}
			if count != 1 {
				return invalid("Entry status has changed.")
			}
			// A document status change invalidates confirmations in every locale.
			for _, item := range allVariants {
				changes := db.Values{"version": item.Version + 1}
				if operation == "trash" {
					changes["published_id"] = ""
					changes["published_at"] = nil
				}
				changed, err := db.Table("document_variants").WhereEq("id", item.ID).WhereEq("version", item.Version).Update(ctx, changes)
				if err != nil {
					return err
				}
				if changed != 1 {
					return conflict("The entry has changed.")
				}
			}
			if operation == "trash" {
				if _, err := db.Table("field_unique_claims").WhereEq("document_id", id).Delete(ctx); err != nil {
					return err
				}
			} else {
				for _, item := range allVariants {
					itemValues, err := loadValues(ctx, item)
					if err != nil {
						return err
					}
					claimFields := pt.Fields
					if item.Locale != defLocale {
						claimFields = localizedFieldsOnly(pt.Fields)
					}
					if err := syncUniqueClaims(ctx, typeID, id, item.Locale, claimFields, itemValues); err != nil {
						return err
					}
				}
			}
		} else {
			if row.Status != "draft" {
				return invalid("Restore this entry before editing.")
			}
			if creatingLocaleVariant {
				variantID, err := nanoid.New()
				if err != nil {
					return err
				}
				v = variant{ID: variantID, Locale: locale}
				if err := db.Table("document_variants").Insert(ctx, db.Values{"id": variantID, "document_id": row.ID, "locale": locale, "draft_id": "", "published_id": "", "version": 0}); err != nil {
					return err
				}
			}
			if err := savePasswords(ctx, pt.Fields, row.ID, passwords); err != nil {
				return err
			}
			storedValues := values
			claimFields := pt.Fields
			if !isDefault {
				storedValues = pickLocalizedValues(pt.Fields, values)
				claimFields = localizedFieldsOnly(pt.Fields)
			}
			refs, mediaRefs, err := validateAndCollectReferences(ctx, referenceScope, claimFields, storedValues)
			if err != nil {
				return err
			}
			if err := syncUniqueClaims(ctx, typeID, row.ID, locale, claimFields, storedValues); err != nil {
				return err
			}
			revisionID, err := nanoid.New()
			if err != nil {
				return err
			}
			payload, err := json.Marshal(storedValues)
			if err != nil {
				return err
			}
			if err := db.Table("content_revisions").Insert(ctx, db.Values{"id": revisionID, "variant_id": v.ID, "schema_id": input.SchemaRevision, "parent_id": v.DraftID, "payload": string(payload), "origin": operation, "actor": actor, "created_at": now}); err != nil {
				return err
			}
			if err := posttypes.ProjectRevision(ctx, pt, revisionID, storedValues); err != nil {
				return err
			}
			if err := writeRevisionReferences(ctx, revisionID, row.ID, refs, mediaRefs); err != nil {
				return err
			}
			variantUpdate := db.Values{"draft_id": revisionID, "version": v.Version + 1}
			if pt.DraftsDisabled {
				// On draft-disabled types, every save is immediately live/current (D08).
				variantUpdate["published_id"] = revisionID
				variantUpdate["published_at"] = now
				if v.FirstPublishedAt == nil {
					variantUpdate["first_published_at"] = now
				}
				if !isDefault {
					if defV, defErr := findVariant(ctx, row.ID, defLocale); defErr == nil && defV.DraftID != "" {
						variantUpdate["shared_published_id"] = defV.DraftID
					}
				}
			}
			count, err := db.Table("document_variants").WhereEq("id", v.ID).WhereEq("draft_id", v.DraftID).WhereEq("version", v.Version).Update(ctx, variantUpdate)
			if err != nil {
				return err
			}
			if count != 1 {
				return conflict("The draft has changed.")
			}
			if input.SkipHistory && v.DraftID != "" && v.DraftID != revisionID {
				if err := pruneSupersededRevisionInTx(ctx, v.ID, row.ID, v.DraftID); err != nil {
					return err
				}
			}
			docUpdate := db.Values{"updated_at": now}
			if isDefault {
				docUpdate["title"] = titleFor(pt.Fields, values)
			}
			_, err = db.Table("documents").WhereEq("id", row.ID).Update(ctx, docUpdate)
			if err != nil {
				return err
			}
		}
		result = row.ID
		storedFingerprint := fingerprint
		// A fast digest of a password-bearing request would permit cheap password guesses.
		if len(passwords) > 0 {
			storedFingerprint, err = hash.Make(ctx, fingerprint)
			if err != nil {
				return err
			}
		}
		return db.Table("entry_operations").Insert(ctx, db.Values{"id": key, "fingerprint": storedFingerprint, "document_id": result, "created_at": now})
	})
	if db.IsUniqueViolation(err) {
		previous, lookupErr := db.Table("entry_operations").WhereEq("id", key).First[operationResult](ctx)
		if lookupErr == nil {
			if !matchesFingerprint(previous.Fingerprint, fingerprint) {
				return "", invalid("Operation ID was already used.")
			}
			if _, lookupErr = findDocument(ctx, typeID, previous.DocumentID); lookupErr != nil {
				return "", lookupErr
			}
			return previous.DocumentID, nil
		}
	}
	return result, err
}

// pruneSupersededRevisionInTx deletes an immediately superseded revision snapshot
// when API history recording is disabled, only if no variant pointer references it.
func pruneSupersededRevisionInTx(ctx context.Context, variantID, docID, oldRevID string) error {
	if oldRevID == "" {
		return nil
	}
	variants, err := db.Table("document_variants").
		Select("draft_id", "published_id", "shared_published_id").
		WhereEq("document_id", docID).
		Get[struct {
		DraftID           string `db:"draft_id"`
		PublishedID       string `db:"published_id"`
		SharedPublishedID string `db:"shared_published_id"`
	}](ctx)
	if err != nil {
		return err
	}
	for _, v := range variants {
		if v.DraftID == oldRevID || v.PublishedID == oldRevID || v.SharedPublishedID == oldRevID {
			return nil
		}
	}
	if _, err := db.Table("revision_references").WhereEq("revision_id", oldRevID).Delete(ctx); err != nil {
		return err
	}
	if _, err := db.Table("revision_media_references").WhereEq("revision_id", oldRevID).Delete(ctx); err != nil {
		return err
	}
	_, err = db.Table("content_revisions").WhereEq("id", oldRevID).WhereEq("variant_id", variantID).Delete(ctx)
	return err
}

func syncUniqueClaims(ctx context.Context, typeID, documentID, locale string, fields []models.Field, values map[string]json.RawMessage) error {
	if _, err := db.Table("field_unique_claims").WhereEq("document_id", documentID).WhereEq("locale", locale).Delete(ctx); err != nil {
		return err
	}
	for _, field := range fields {
		if field.Kind == "relation" && field.Constraints != nil && field.Constraints.InverseCardinality == "one" {
			targets, err := relationIDs(field, values[field.ID])
			if err != nil {
				return err
			}
			for _, target := range targets {
				if err := claimValue(ctx, typeID, documentID, locale, field, target); err != nil {
					return err
				}
			}
			continue
		}
		if !field.IsUnique() {
			continue
		}
		normalized, ok := normalizedUniqueValue(field, values[field.ID])
		if !ok {
			continue
		}
		if err := claimValue(ctx, typeID, documentID, locale, field, normalized); err != nil {
			return err
		}
	}
	return nil
}

func claimValue(ctx context.Context, typeID, documentID, locale string, field models.Field, normalized string) error {
	if len(normalized) > 255 {
		normalized = digest([]byte(normalized))
	}
	claimID, err := nanoid.New()
	if err != nil {
		return err
	}
	err = db.Table("field_unique_claims").Insert(ctx, db.Values{
		"id":               claimID,
		"type_id":          typeID,
		"field_id":         field.ID,
		"locale":           locale,
		"normalized_value": normalized,
		"document_id":      documentID,
	})
	if db.IsUniqueViolation(err) {
		return &models.ValidationError{
			Message: "Fix the highlighted fields and try again.",
			Fields:  models.FieldErrors{field.Key: {fmt.Sprintf("%s is already in use.", field.Label)}},
		}
	}
	if err != nil {
		return err
	}
	return nil
}

func titleFor(fields []models.Field, values map[string]json.RawMessage) string {
	var fallback string
	for _, field := range fields {
		if !field.CanSupplyTitle() {
			continue
		}
		var title string
		if json.Unmarshal(values[field.ID], &title) != nil || strings.TrimSpace(title) == "" {
			continue
		}
		if field.Key == "title" || field.Key == "name" {
			return title
		}
		if fallback == "" {
			fallback = title
		}
	}
	return fallback
}

func applyChanges(pt models.PostType, scope models.AccessScope, values map[string]json.RawMessage, input Input, locale string, localizedOnly bool, passwords map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	fields := pt.Fields
	if input.ChangesJSON == "" {
		input.ChangesJSON = "{}"
	}
	if input.ClearJSON == "" {
		input.ClearJSON = "[]"
	}
	decoder := json.NewDecoder(strings.NewReader(input.ChangesJSON))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, invalid("Invalid field changes.")
	}
	changes := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, invalid("Invalid field changes.")
		}
		key, ok := token.(string)
		if !ok {
			return nil, invalid("Invalid field changes.")
		}
		if _, exists := changes[key]; exists {
			return nil, invalid("Duplicate field change.")
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, invalid("Invalid field value.")
		}
		changes[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, invalid("Invalid field changes.")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, invalid("Invalid field changes.")
	}
	var clear []string
	if json.Unmarshal([]byte(input.ClearJSON), &clear) != nil || clear == nil {
		return nil, invalid("Invalid field clears.")
	}
	byID := make(map[string]models.Field, len(fields))
	for _, field := range fields {
		byID[field.ID] = field
	}
	for key, value := range changes {
		field, ok := byID[key]
		if !ok || string(value) == "null" {
			return nil, invalid("Invalid field value.")
		}
		if !scope.CanEditFieldInLocale(pt.Key, field.Key, locale) {
			return nil, models.ErrForbidden
		}
		if field.Kind == "computed" {
			return nil, &models.ValidationError{
				Message: "Fix the highlighted fields and try again.",
				Fields:  models.FieldErrors{field.Key: {"Computed fields are read-only and calculated automatically."}},
			}
		}
		if localizedOnly && !field.Localized {
			return nil, &models.ValidationError{
				Message: "Fix the highlighted fields and try again.",
				Fields:  models.FieldErrors{field.Key: {"Shared fields must be edited in the default locale."}},
			}
		}
		if field.Kind == "password" {
			passwords[key] = value
			continue
		}
		if field.Kind == "relation" && len(value) > 0 && value[0] == '{' {
			resolved, err := relationChanges(field, values[key], value)
			if err != nil {
				return nil, err
			}
			value = resolved
		}
		values[key] = value
	}
	seen := map[string]bool{}
	for _, key := range clear {
		field, ok := byID[key]
		if !ok || seen[key] || field.Kind == "password" {
			return nil, invalid("Invalid field clear.")
		}
		if !scope.CanEditFieldInLocale(pt.Key, field.Key, locale) {
			return nil, models.ErrForbidden
		}
		if field.Kind == "computed" {
			return nil, &models.ValidationError{
				Message: "Fix the highlighted fields and try again.",
				Fields:  models.FieldErrors{field.Key: {"Computed fields are read-only and calculated automatically."}},
			}
		}
		if localizedOnly && !field.Localized {
			return nil, &models.ValidationError{
				Message: "Fix the highlighted fields and try again.",
				Fields:  models.FieldErrors{field.Key: {"Shared fields must be edited in the default locale."}},
			}
		}
		if _, ok := changes[key]; ok {
			return nil, invalid("Field cannot be changed and cleared.")
		}
		seen[key] = true
		delete(values, key)
	}
	fieldErrs := models.FieldErrors{}
	if err := (fieldValidator{draft: !pt.DraftsDisabled}).validateScopeWithLocaleAccess(pt.Key, locale, scope, fields, values, "", fieldErrs, true); err != nil {
		return nil, err
	}
	if len(fieldErrs) > 0 {
		return nil, &models.ValidationError{Message: "Fix the highlighted fields and try again.", Fields: fieldErrs}
	}
	return values, nil
}
