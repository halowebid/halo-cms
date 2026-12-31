package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/db"
)

type Caller struct {
	Anonymous bool
	Token     *models.APIToken
}

type PopulateSpec struct {
	All    bool
	Fields []string
	Nested map[string]PopulateSpec
}

type SortSpec struct {
	Field string
	Desc  bool
}

type PaginationSpec struct {
	HasPage   bool
	Page      int
	PageSize  int
	HasOffset bool
	Start     int
	Limit     int
	WithCount bool
}

type QueryOptions struct {
	Locale            string
	Status            string
	PublicationFilter string
	Fields            []string
	Populate          map[string]PopulateSpec
	Filters           map[string]any
	Sort              []SortSpec
	Pagination        PaginationSpec
}

type PaginationMeta struct {
	Page      int  `json:"page,omitempty"`
	PageSize  int  `json:"pageSize,omitempty"`
	PageCount int  `json:"pageCount,omitempty"`
	Start     *int `json:"start,omitempty"`
	Limit     int  `json:"limit,omitempty"`
	Total     *int `json:"total,omitempty"`
}

type ListResult struct {
	Data       []map[string]any `json:"data"`
	Pagination PaginationMeta   `json:"pagination"`
	APIVersion int              `json:"apiVersion"`
}

type SingleResult struct {
	Data       map[string]any `json:"data"`
	APIVersion int            `json:"apiVersion"`
}

type WriteInput struct {
	Locale string
	Status string
	Data   map[string]json.RawMessage
}

type docRow struct {
	ID      string `db:"id"`
	TypeID  string `db:"type_id"`
	Slot    string `db:"slot"`
	Title   string `db:"title"`
	Status  string `db:"status"`
	Creator string `db:"creator"`
}

type varRow struct {
	ID                string     `db:"id"`
	DocumentID        string     `db:"document_id"`
	Locale            string     `db:"locale"`
	DraftID           string     `db:"draft_id"`
	PublishedID       string     `db:"published_id"`
	SharedPublishedID string     `db:"shared_published_id"`
	PublishedAt       *time.Time `db:"published_at"`
	FirstPublishedAt  *time.Time `db:"first_published_at"`
}

func formatDeliveryTime(ts *time.Time) string {
	if ts == nil {
		return ""
	}
	return ts.UTC().Format(time.RFC3339Nano)
}

type revRow struct {
	ID      string `db:"id"`
	Payload string `db:"payload"`
}

type typeKeyRow struct {
	ID string `db:"id"`
}

func ResolveActiveType(ctx context.Context, typeKey string) (models.PostType, error) {
	row, err := db.Table("post_types").WhereEq("type_key", typeKey).First[typeKeyRow](ctx)
	if db.IsNotFound(err) {
		return models.PostType{}, models.ErrNotFound
	}
	if err != nil {
		return models.PostType{}, err
	}
	return posttypes.Get(ctx, row.ID, true)
}

func authorizeTypeAction(ctx context.Context, caller Caller, pt models.PostType, action, status string) (models.DeliveryPolicy, error) {
	policy, hasPolicy, err := GetPolicy(ctx, pt.ID)
	if err != nil {
		return models.DeliveryPolicy{}, err
	}
	if caller.Anonymous {
		if action != "read" || status == "draft" {
			return models.DeliveryPolicy{}, models.ErrForbidden
		}
		if !hasPolicy || !policy.PublicRead || len(policy.AllowedFields) == 0 {
			return models.DeliveryPolicy{}, models.ErrForbidden
		}
		return policy, nil
	}
	if caller.Token == nil {
		return models.DeliveryPolicy{}, models.ErrForbidden
	}
	if caller.Token.Audience != models.TokenAudienceContent {
		return models.DeliveryPolicy{}, models.ErrForbidden
	}
	if !integrations.TokenAllows(*caller.Token, pt.Key, action) {
		return models.DeliveryPolicy{}, models.ErrForbidden
	}
	if status == "draft" && action == "read" && !integrations.TokenAllows(*caller.Token, pt.Key, "read_draft") {
		return models.DeliveryPolicy{}, models.ErrForbidden
	}
	return policy, nil
}

func visibleFields(pt models.PostType, policy models.DeliveryPolicy, caller Caller) []models.Field {
	privateSet := map[string]bool{}
	for _, k := range policy.PrivateFields {
		privateSet[k] = true
	}
	allowedSet := map[string]bool{}
	for _, k := range policy.AllowedFields {
		allowedSet[k] = true
	}
	out := make([]models.Field, 0, len(pt.Fields))
	for _, f := range pt.Fields {
		if privateSet[f.Key] {
			continue
		}
		if caller.Anonymous && !allowedSet[f.Key] {
			continue
		}
		if len(policy.AllowedFields) > 0 && !allowedSet[f.Key] {
			continue
		}
		out = append(out, f)
	}
	return out
}

func resolveLocaleForType(pt models.PostType, requested string) (string, bool, error) {
	if len(pt.Locales) == 0 {
		if requested != "" {
			return "", false, &models.ValidationError{
				Message: "This post type does not support locales.",
				Fields:  map[string][]string{"locale": {"Omit locale for nonlocalized types."}},
			}
		}
		return "", true, nil
	}
	if requested == "" {
		return pt.DefaultLocale, true, nil
	}
	if !slices.Contains(pt.Locales, requested) {
		return "", false, &models.ValidationError{
			Message: "Unsupported locale.",
			Fields:  map[string][]string{"locale": {"Choose one of the configured locales."}},
		}
	}
	return requested, requested == pt.DefaultLocale, nil
}

func loadVariantValues(ctx context.Context, pt models.PostType, docID, locale string, isDefault, wantDraft bool) (map[string]any, varRow, bool, error) {
	v, err := db.Table("document_variants").
		Select("id", "document_id", "locale", "draft_id", "published_id", "shared_published_id", "published_at", "first_published_at").
		WhereEq("document_id", docID).
		WhereEq("locale", locale).
		First[varRow](ctx)
	if db.IsNotFound(err) {
		return nil, varRow{}, false, nil
	}
	if err != nil {
		return nil, varRow{}, false, err
	}
	revID := v.PublishedID
	if wantDraft {
		revID = v.DraftID
	}
	if revID == "" {
		return nil, v, false, nil
	}
	rev, err := db.Table("content_revisions").Select("id", "payload").WhereEq("id", revID).First[revRow](ctx)
	if err != nil {
		return nil, v, false, err
	}
	vals := map[string]any{}
	if err := json.Unmarshal([]byte(rev.Payload), &vals); err != nil {
		return nil, v, false, err
	}
	if !isDefault {
		defLocale := pt.DefaultLocale
		defV, defErr := db.Table("document_variants").
			Select("id", "document_id", "locale", "draft_id", "published_id", "shared_published_id").
			WhereEq("document_id", docID).
			WhereEq("locale", defLocale).
			First[varRow](ctx)
		if defErr == nil {
			sharedRevID := v.SharedPublishedID
			if wantDraft {
				sharedRevID = defV.DraftID
			}
			if sharedRevID != "" {
				sharedRev, sErr := db.Table("content_revisions").Select("id", "payload").WhereEq("id", sharedRevID).First[revRow](ctx)
				if sErr == nil {
					sharedRaw := map[string]json.RawMessage{}
					if json.Unmarshal([]byte(sharedRev.Payload), &sharedRaw) == nil {
						var fallbackRaw map[string]json.RawMessage
						if wantDraft && v.SharedPublishedID != "" && v.SharedPublishedID != sharedRevID {
							if fbRev, fbErr := db.Table("content_revisions").Select("id", "payload").WhereEq("id", v.SharedPublishedID).First[revRow](ctx); fbErr == nil {
								_ = json.Unmarshal([]byte(fbRev.Payload), &fallbackRaw)
							}
						}
						syncedRaw, syncErr := entries.ResolveSharedValuesForLocale(ctx, pt, locale, defV.ID, sharedRaw, fallbackRaw, !wantDraft)
						if syncErr == nil {
							for _, f := range pt.Fields {
								if !f.Localized {
									if rawVal, ok := syncedRaw[f.ID]; ok {
										var decoded any
										if json.Unmarshal(rawVal, &decoded) == nil {
											vals[f.ID] = decoded
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}
	return vals, v, true, nil
}

func validatePublicationFilter(filter string) error {
	switch strings.TrimSpace(filter) {
	case "", "published", "unmodified", "modified", "draft_only", "never_published":
		return nil
	default:
		return &models.ValidationError{
			Message: "Invalid publicationFilter parameter.",
			Fields:  map[string][]string{"publicationFilter": {"Must be published, unmodified, modified, draft_only, or never_published."}},
		}
	}
}

func validateWriteStatus(raw string) (bool, error) {
	switch strings.TrimSpace(raw) {
	case "", "published":
		return true, nil
	case "draft":
		return false, nil
	default:
		return false, &models.ValidationError{
			Message: "Invalid status parameter.",
			Fields:  map[string][]string{"status": {"Status must be published or draft."}},
		}
	}
}

func matchesPublicationFilter(v varRow, filter string) bool {
	switch filter {
	case "":
		return true
	case "published":
		return v.PublishedID != ""
	case "unmodified":
		return v.PublishedID != "" && v.PublishedID == v.DraftID
	case "modified":
		return v.PublishedID != "" && v.PublishedID != v.DraftID
	case "draft_only", "never_published":
		return v.PublishedID == ""
	default:
		return false
	}
}

type loadedRecord struct {
	docID            string
	locale           string
	publishedAt      string
	firstPublishedAt string
	values           map[string]any
	byKey            map[string]any
}

func List(ctx context.Context, caller Caller, typeKey string, opts QueryOptions) (ListResult, error) {
	settings, err := GetSettings(ctx)
	if err != nil {
		return ListResult{}, err
	}
	status := strings.TrimSpace(opts.Status)
	if status == "" {
		status = "published"
	}
	if status != "published" && status != "draft" {
		return ListResult{}, &models.ValidationError{
			Message: "Invalid status parameter.",
			Fields:  map[string][]string{"status": {"Status must be published or draft."}},
		}
	}
	if err := validatePublicationFilter(opts.PublicationFilter); err != nil {
		return ListResult{}, err
	}
	if opts.Pagination.HasPage && opts.Pagination.HasOffset {
		return ListResult{}, &models.ValidationError{
			Message: "Cannot combine page/pageSize with start/limit pagination.",
			Fields:  map[string][]string{"pagination": {"Use either page/pageSize or start/limit, not both."}},
		}
	}
	pt, err := ResolveActiveType(ctx, typeKey)
	if err != nil {
		return ListResult{}, err
	}
	policy, err := authorizeTypeAction(ctx, caller, pt, "read", status)
	if err != nil {
		return ListResult{}, err
	}
	locale, isDefault, err := resolveLocaleForType(pt, opts.Locale)
	if err != nil {
		return ListResult{}, err
	}
	allowed := visibleFields(pt, policy, caller)
	allowedByKey := make(map[string]models.Field, len(allowed))
	for _, f := range allowed {
		allowedByKey[f.Key] = f
	}
	if err := validateQueryBounds(ctx, caller, pt, allowedByKey, opts, settings); err != nil {
		return ListResult{}, err
	}

	docs, err := db.Table("documents").
		Select("id", "type_id", "slot", "title", "status", "creator").
		WhereEq("type_id", pt.ID).
		WhereEq("status", "draft").
		OrderBy("id").
		Get[docRow](ctx)
	if err != nil {
		return ListResult{}, err
	}

	wantDraft := status == "draft"
	records := make([]loadedRecord, 0, len(docs))
	for _, d := range docs {
		vals, v, ok, err := loadVariantValues(ctx, pt, d.ID, locale, isDefault, wantDraft)
		if err != nil {
			return ListResult{}, err
		}
		if !ok {
			continue
		}
		if !matchesPublicationFilter(v, opts.PublicationFilter) {
			continue
		}
		pubAt := formatDeliveryTime(v.PublishedAt)
		firstPubAt := formatDeliveryTime(v.FirstPublishedAt)
		byKey := map[string]any{"documentId": d.ID}
		if pubAt != "" {
			byKey["publishedAt"] = pubAt
		} else {
			byKey["publishedAt"] = nil
		}
		if firstPubAt != "" {
			byKey["firstPublishedAt"] = firstPubAt
		} else {
			byKey["firstPublishedAt"] = nil
		}
		for _, f := range allowed {
			if val, exists := vals[f.ID]; exists {
				byKey[f.Key] = val
			} else {
				byKey[f.Key] = nil
			}
		}
		if len(opts.Filters) > 0 {
			matched, err := evalFilter(ctx, caller, pt, allowedByKey, byKey, opts.Filters, wantDraft, locale, 0, settings.MaxDepth)
			if err != nil {
				return ListResult{}, err
			}
			if !matched {
				continue
			}
		}
		records = append(records, loadedRecord{
			docID:            d.ID,
			locale:           locale,
			publishedAt:      pubAt,
			firstPublishedAt: firstPubAt,
			values:           vals,
			byKey:            byKey,
		})
	}

	sortRecords(records, allowedByKey, opts.Sort)

	total := len(records)
	meta := PaginationMeta{}
	var startIdx, endIdx int
	if opts.Pagination.HasOffset {
		limit := opts.Pagination.Limit
		if limit <= 0 {
			limit = 25
		}
		if limit > settings.MaxPageSize {
			limit = settings.MaxPageSize
		}
		start := opts.Pagination.Start
		if start < 0 {
			start = 0
		}
		startIdx = min(start, total)
		endIdx = min(startIdx+limit, total)
		meta.Start = &start
		meta.Limit = limit
		if opts.Pagination.WithCount {
			meta.Total = &total
		}
	} else {
		page := opts.Pagination.Page
		if page < 1 {
			page = 1
		}
		pageSize := opts.Pagination.PageSize
		if pageSize <= 0 {
			pageSize = 25
		}
		if pageSize > settings.MaxPageSize {
			pageSize = settings.MaxPageSize
		}
		pageCount := 0
		if total > 0 {
			pageCount = (total + pageSize - 1) / pageSize
		}
		startIdx = min((page-1)*pageSize, total)
		endIdx = min(startIdx+pageSize, total)
		meta.Page = page
		meta.PageSize = pageSize
		if opts.Pagination.WithCount {
			meta.PageCount = pageCount
			meta.Total = &total
		}
	}

	pageSlice := records[startIdx:endIdx]
	out := make([]map[string]any, 0, len(pageSlice))
	for _, rec := range pageSlice {
		projected, err := projectRecord(ctx, caller, pt, allowed, rec, opts.Fields, opts.Populate, wantDraft, locale, 1, settings.MaxDepth)
		if err != nil {
			return ListResult{}, err
		}
		out = append(out, projected)
	}

	return ListResult{
		Data:       out,
		Pagination: meta,
		APIVersion: policy.APIVersion,
	}, nil
}

func GetOne(ctx context.Context, caller Caller, typeKey, documentID string, opts QueryOptions) (SingleResult, error) {
	settings, err := GetSettings(ctx)
	if err != nil {
		return SingleResult{}, err
	}
	status := strings.TrimSpace(opts.Status)
	if status == "" {
		status = "published"
	}
	if status != "published" && status != "draft" {
		return SingleResult{}, &models.ValidationError{
			Message: "Invalid status parameter.",
			Fields:  map[string][]string{"status": {"Status must be published or draft."}},
		}
	}
	if err := validatePublicationFilter(opts.PublicationFilter); err != nil {
		return SingleResult{}, err
	}
	pt, err := ResolveActiveType(ctx, typeKey)
	if err != nil {
		return SingleResult{}, err
	}
	policy, err := authorizeTypeAction(ctx, caller, pt, "read", status)
	if err != nil {
		return SingleResult{}, err
	}
	locale, isDefault, err := resolveLocaleForType(pt, opts.Locale)
	if err != nil {
		return SingleResult{}, err
	}
	allowed := visibleFields(pt, policy, caller)
	allowedByKey := make(map[string]models.Field, len(allowed))
	for _, f := range allowed {
		allowedByKey[f.Key] = f
	}
	if err := validateQueryBounds(ctx, caller, pt, allowedByKey, opts, settings); err != nil {
		return SingleResult{}, err
	}

	var d docRow
	if pt.Kind == "singleton" && documentID == "" {
		d, err = db.Table("documents").
			Select("id", "type_id", "slot", "title", "status", "creator").
			WhereEq("type_id", pt.ID).
			WhereEq("slot", "singleton").
			WhereEq("status", "draft").
			First[docRow](ctx)
	} else {
		d, err = db.Table("documents").
			Select("id", "type_id", "slot", "title", "status", "creator").
			WhereEq("type_id", pt.ID).
			WhereEq("id", documentID).
			WhereEq("status", "draft").
			First[docRow](ctx)
	}
	if db.IsNotFound(err) {
		return SingleResult{}, models.ErrNotFound
	}
	if err != nil {
		return SingleResult{}, err
	}
	wantDraft := status == "draft"
	vals, v, ok, err := loadVariantValues(ctx, pt, d.ID, locale, isDefault, wantDraft)
	if err != nil {
		return SingleResult{}, err
	}
	if !ok || !matchesPublicationFilter(v, opts.PublicationFilter) {
		return SingleResult{}, models.ErrNotFound
	}
	pubAt := formatDeliveryTime(v.PublishedAt)
	firstPubAt := formatDeliveryTime(v.FirstPublishedAt)
	byKey := map[string]any{"documentId": d.ID}
	if pubAt != "" {
		byKey["publishedAt"] = pubAt
	} else {
		byKey["publishedAt"] = nil
	}
	if firstPubAt != "" {
		byKey["firstPublishedAt"] = firstPubAt
	} else {
		byKey["firstPublishedAt"] = nil
	}
	for _, f := range allowed {
		if val, exists := vals[f.ID]; exists {
			byKey[f.Key] = val
		} else {
			byKey[f.Key] = nil
		}
	}
	rec := loadedRecord{
		docID:            d.ID,
		locale:           locale,
		publishedAt:      pubAt,
		firstPublishedAt: firstPubAt,
		values:           vals,
		byKey:            byKey,
	}
	projected, err := projectRecord(ctx, caller, pt, allowed, rec, opts.Fields, opts.Populate, wantDraft, locale, 1, settings.MaxDepth)
	if err != nil {
		return SingleResult{}, err
	}
	return SingleResult{Data: projected, APIVersion: policy.APIVersion}, nil
}

func validateQueryBounds(ctx context.Context, caller Caller, pt models.PostType, allowedByKey map[string]models.Field, opts QueryOptions, settings models.DeliverySettings) error {
	if opts.Pagination.HasPage && opts.Pagination.HasOffset {
		return &models.ValidationError{
			Message: "Cannot combine page/pageSize with start/limit pagination.",
			Fields:  map[string][]string{"pagination": {"Use either page/pageSize or start/limit, not both."}},
		}
	}
	for _, s := range opts.Sort {
		if s.Field == "documentId" || s.Field == "publishedAt" || s.Field == "firstPublishedAt" {
			continue
		}
		if _, ok := allowedByKey[s.Field]; !ok {
			return &models.ValidationError{
				Message: "Sort field is not permitted.",
				Fields:  map[string][]string{"sort": {"Cannot sort by restricted or unknown field: " + s.Field}},
			}
		}
	}
	if err := checkPopulateDepth(opts.Populate, 1, settings.MaxDepth); err != nil {
		return err
	}
	if len(opts.Filters) > 0 {
		if err := validateFilterTree(ctx, caller, pt, allowedByKey, opts.Filters, 0, settings.MaxDepth); err != nil {
			return err
		}
	}
	return nil
}

func checkPopulateDepth(pop map[string]PopulateSpec, depth, maxDepth int) error {
	if len(pop) == 0 {
		return nil
	}
	if depth > maxDepth {
		return &models.ValidationError{
			Message: "Populate depth exceeds the configured limit.",
			Fields:  map[string][]string{"populate": {fmt.Sprintf("Maximum nesting depth is %d.", maxDepth)}},
		}
	}
	for _, spec := range pop {
		if err := checkPopulateDepth(spec.Nested, depth+1, maxDepth); err != nil {
			return err
		}
	}
	return nil
}

func projectRecord(
	ctx context.Context,
	caller Caller,
	pt models.PostType,
	allowed []models.Field,
	rec loadedRecord,
	selectedFields []string,
	populate map[string]PopulateSpec,
	wantDraft bool,
	locale string,
	depth int,
	maxDepth int,
) (map[string]any, error) {
	out := map[string]any{
		"documentId": rec.docID,
	}
	if len(pt.Locales) > 0 {
		out["locale"] = rec.locale
	}
	selectSet := map[string]bool{}
	for _, f := range selectedFields {
		f = strings.TrimSpace(f)
		if f != "" {
			selectSet[f] = true
		}
	}
	if rec.publishedAt != "" && (len(selectSet) == 0 || selectSet["publishedAt"]) {
		out["publishedAt"] = rec.publishedAt
	}
	if rec.firstPublishedAt != "" && (len(selectSet) == 0 || selectSet["firstPublishedAt"]) {
		out["firstPublishedAt"] = rec.firstPublishedAt
	}
	expandAll := false
	if spec, ok := populate["*"]; ok && spec.All {
		expandAll = true
	}

	for _, f := range allowed {
		if f.Kind == "relation" {
			spec, hasSpec := populate[f.Key]
			if !hasSpec && !expandAll {
				continue
			}
			if depth > maxDepth {
				continue
			}
			expanded, permitted, err := expandRelation(ctx, caller, f, rec.byKey[f.Key], spec, wantDraft, locale, depth+1, maxDepth)
			if err != nil {
				return nil, err
			}
			if permitted {
				out[f.Key] = expanded
			}
			continue
		}
		if len(selectSet) > 0 && !selectSet[f.Key] {
			continue
		}
		out[f.Key] = rec.byKey[f.Key]
	}
	return out, nil
}

func expandRelation(
	ctx context.Context,
	caller Caller,
	field models.Field,
	raw any,
	spec PopulateSpec,
	wantDraft bool,
	locale string,
	depth int,
	maxDepth int,
) (any, bool, error) {
	if field.Constraints == nil || field.Constraints.TargetTypeKey == "" {
		return nil, false, nil
	}
	targetPT, err := ResolveActiveType(ctx, field.Constraints.TargetTypeKey)
	if err != nil {
		return nil, false, nil
	}
	status := "published"
	if wantDraft {
		status = "draft"
	}
	targetPolicy, err := authorizeTypeAction(ctx, caller, targetPT, "read", status)
	if err != nil {
		// Enforce nested policy checks: deny unauthorized relation targets without disclosing them.
		return nil, false, nil
	}
	targetAllowed := visibleFields(targetPT, targetPolicy, caller)
	targetLocale := ""
	targetIsDefault := true
	if len(targetPT.Locales) > 0 {
		if slices.Contains(targetPT.Locales, locale) {
			targetLocale = locale
			targetIsDefault = locale == targetPT.DefaultLocale
		} else {
			targetLocale = targetPT.DefaultLocale
		}
	}

	loadOne := func(targetID string) (map[string]any, bool, error) {
		if targetID == "" {
			return nil, false, nil
		}
		d, err := db.Table("documents").
			Select("id", "type_id", "slot", "title", "status", "creator").
			WhereEq("type_id", targetPT.ID).
			WhereEq("id", targetID).
			WhereEq("status", "draft").
			First[docRow](ctx)
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		vals, tv, ok, err := loadVariantValues(ctx, targetPT, d.ID, targetLocale, targetIsDefault, wantDraft)
		if err != nil || !ok {
			return nil, false, err
		}
		tPubAt := formatDeliveryTime(tv.PublishedAt)
		tFirstPubAt := formatDeliveryTime(tv.FirstPublishedAt)
		byKey := map[string]any{"documentId": d.ID}
		for _, tf := range targetAllowed {
			if val, exists := vals[tf.ID]; exists {
				byKey[tf.Key] = val
			} else {
				byKey[tf.Key] = nil
			}
		}
		projected, err := projectRecord(ctx, caller, targetPT, targetAllowed, loadedRecord{
			docID: d.ID, locale: targetLocale, publishedAt: tPubAt, firstPublishedAt: tFirstPubAt, values: vals, byKey: byKey,
		}, spec.Fields, spec.Nested, wantDraft, targetLocale, depth, maxDepth)
		return projected, true, err
	}

	if raw == nil {
		if field.Constraints.Cardinality == "many" {
			return []map[string]any{}, true, nil
		}
		return nil, true, nil
	}
	if s, ok := raw.(string); ok {
		item, found, err := loadOne(s)
		if err != nil || !found {
			return nil, true, err
		}
		return item, true, nil
	}
	if list, ok := raw.([]any); ok {
		items := make([]map[string]any, 0, len(list))
		for _, entry := range list {
			id, _ := entry.(string)
			item, found, err := loadOne(id)
			if err != nil {
				return nil, false, err
			}
			if found {
				items = append(items, item)
			}
		}
		return items, true, nil
	}
	return nil, true, nil
}

var allowedFilterOps = map[string]bool{
	"$eq": true, "$ne": true, "$eqi": true, "$nei": true,
	"$gt": true, "$gte": true, "$lt": true, "$lte": true,
	"$in": true, "$notIn": true,
	"$contains": true, "$containsi": true,
	"$startsWith": true, "$endsWith": true,
	"$between": true, "$null": true, "$notNull": true,
}

func validateFilterTree(ctx context.Context, caller Caller, pt models.PostType, allowedByKey map[string]models.Field, filter map[string]any, depth, maxDepth int) error {
	if depth > maxDepth {
		return &models.ValidationError{
			Message: "Filter nesting exceeds configured depth limit.",
			Fields:  map[string][]string{"filters": {fmt.Sprintf("Maximum filter depth is %d.", maxDepth)}},
		}
	}
	for key, val := range filter {
		switch key {
		case "$and", "$or":
			items, ok := val.([]any)
			if !ok {
				return &models.ValidationError{Message: key + " must be an array.", Fields: map[string][]string{"filters": {"Invalid logical filter."}}}
			}
			for _, item := range items {
				sub, ok := item.(map[string]any)
				if !ok {
					return &models.ValidationError{Message: "Invalid filter clause.", Fields: map[string][]string{"filters": {"Each clause must be an object."}}}
				}
				if err := validateFilterTree(ctx, caller, pt, allowedByKey, sub, depth+1, maxDepth); err != nil {
					return err
				}
			}
		case "$not":
			sub, ok := val.(map[string]any)
			if !ok {
				return &models.ValidationError{Message: "$not must be an object.", Fields: map[string][]string{"filters": {"Invalid $not filter."}}}
			}
			if err := validateFilterTree(ctx, caller, pt, allowedByKey, sub, depth+1, maxDepth); err != nil {
				return err
			}
		default:
			if strings.HasPrefix(key, "$") {
				return &models.ValidationError{Message: "Unsupported filter operator: " + key, Fields: map[string][]string{"filters": {"Unsupported operator."}}}
			}
			if key == "documentId" || key == "publishedAt" || key == "firstPublishedAt" {
				if err := validateOpsMap(val); err != nil {
					return err
				}
				continue
			}
			f, ok := allowedByKey[key]
			if !ok {
				return &models.ValidationError{
					Message: "Filtering on restricted or unknown field is not permitted.",
					Fields:  map[string][]string{"filters": {"Field not permitted: " + key}},
				}
			}
			if f.Kind == "relation" {
				sub, ok := val.(map[string]any)
				if !ok {
					return &models.ValidationError{Message: "Relation filter must be an object.", Fields: map[string][]string{"filters": {"Invalid relation filter."}}}
				}
				if f.Constraints == nil || f.Constraints.TargetTypeKey == "" {
					return &models.ValidationError{Message: "Invalid relation target.", Fields: map[string][]string{"filters": {"Invalid relation."}}}
				}
				targetPT, err := ResolveActiveType(ctx, f.Constraints.TargetTypeKey)
				if err != nil {
					return models.ErrForbidden
				}
				targetPolicy, err := authorizeTypeAction(ctx, caller, targetPT, "read", "published")
				if err != nil {
					return models.ErrForbidden
				}
				targetAllowed := map[string]models.Field{}
				for _, tf := range visibleFields(targetPT, targetPolicy, caller) {
					targetAllowed[tf.Key] = tf
				}
				if err := validateFilterTree(ctx, caller, targetPT, targetAllowed, sub, depth+1, maxDepth); err != nil {
					return err
				}
				continue
			}
			if err := validateOpsMap(val); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateOpsMap(val any) error {
	m, ok := val.(map[string]any)
	if !ok {
		return nil
	}
	for k, v := range m {
		if !allowedFilterOps[k] {
			return &models.ValidationError{
				Message: "Unsupported filter operator: " + k,
				Fields:  map[string][]string{"filters": {"Unsupported operator: " + k}},
			}
		}
		switch k {
		case "$between":
			bounds, ok := v.([]any)
			if !ok || len(bounds) != 2 {
				return &models.ValidationError{
					Message: "$between requires an array of exactly 2 values.",
					Fields:  map[string][]string{"filters": {"$between requires two bounds."}},
				}
			}
		case "$in", "$notIn":
			if _, ok := v.([]any); !ok {
				return &models.ValidationError{
					Message: k + " requires an array of values.",
					Fields:  map[string][]string{"filters": {k + " requires an array."}},
				}
			}
		}
	}
	return nil
}

func evalFilter(ctx context.Context, caller Caller, pt models.PostType, allowedByKey map[string]models.Field, byKey map[string]any, filter map[string]any, wantDraft bool, locale string, depth, maxDepth int) (bool, error) {
	if depth > maxDepth {
		return false, &models.ValidationError{Message: "Filter depth exceeded."}
	}
	for key, cond := range filter {
		switch key {
		case "$and":
			items, _ := cond.([]any)
			for _, item := range items {
				sub, _ := item.(map[string]any)
				ok, err := evalFilter(ctx, caller, pt, allowedByKey, byKey, sub, wantDraft, locale, depth+1, maxDepth)
				if err != nil || !ok {
					return false, err
				}
			}
		case "$or":
			items, _ := cond.([]any)
			anyMatch := false
			for _, item := range items {
				sub, _ := item.(map[string]any)
				ok, err := evalFilter(ctx, caller, pt, allowedByKey, byKey, sub, wantDraft, locale, depth+1, maxDepth)
				if err != nil {
					return false, err
				}
				if ok {
					anyMatch = true
					break
				}
			}
			if !anyMatch {
				return false, nil
			}
		case "$not":
			sub, _ := cond.(map[string]any)
			ok, err := evalFilter(ctx, caller, pt, allowedByKey, byKey, sub, wantDraft, locale, depth+1, maxDepth)
			if err != nil {
				return false, err
			}
			if ok {
				return false, nil
			}
		default:
			if f, ok := allowedByKey[key]; ok && f.Kind == "relation" {
				sub, _ := cond.(map[string]any)
				matched, err := evalRelationFilter(ctx, caller, f, byKey[key], sub, wantDraft, locale, depth+1, maxDepth)
				if err != nil || !matched {
					return false, err
				}
				continue
			}
			if !evalFieldCondition(byKey[key], cond) {
				return false, nil
			}
		}
	}
	return true, nil
}

func evalRelationFilter(ctx context.Context, caller Caller, f models.Field, raw any, sub map[string]any, wantDraft bool, locale string, depth, maxDepth int) (bool, error) {
	if raw == nil || f.Constraints == nil {
		return false, nil
	}
	targetPT, err := ResolveActiveType(ctx, f.Constraints.TargetTypeKey)
	if err != nil {
		return false, nil
	}
	status := "published"
	if wantDraft {
		status = "draft"
	}
	targetPolicy, err := authorizeTypeAction(ctx, caller, targetPT, "read", status)
	if err != nil {
		return false, models.ErrForbidden
	}
	targetAllowed := visibleFields(targetPT, targetPolicy, caller)
	targetAllowedMap := map[string]models.Field{}
	for _, tf := range targetAllowed {
		targetAllowedMap[tf.Key] = tf
	}
	targetLocale := ""
	targetIsDefault := true
	if len(targetPT.Locales) > 0 {
		if slices.Contains(targetPT.Locales, locale) {
			targetLocale = locale
			targetIsDefault = locale == targetPT.DefaultLocale
		} else {
			targetLocale = targetPT.DefaultLocale
		}
	}
	var ids []string
	if s, ok := raw.(string); ok && s != "" {
		ids = []string{s}
	} else if list, ok := raw.([]any); ok {
		for _, item := range list {
			if s, ok := item.(string); ok && s != "" {
				ids = append(ids, s)
			}
		}
	}
	for _, id := range ids {
		liveTarget, existsErr := db.Table("documents").
			WhereEq("id", id).
			WhereEq("type_id", targetPT.ID).
			WhereEq("status", "draft").
			Exists(ctx)
		if existsErr != nil || !liveTarget {
			continue
		}
		vals, _, ok, err := loadVariantValues(ctx, targetPT, id, targetLocale, targetIsDefault, wantDraft)
		if err != nil || !ok {
			continue
		}
		byKey := map[string]any{"documentId": id}
		for _, tf := range targetAllowed {
			byKey[tf.Key] = vals[tf.ID]
		}
		matched, err := evalFilter(ctx, caller, targetPT, targetAllowedMap, byKey, sub, wantDraft, targetLocale, depth, maxDepth)
		if err != nil {
			return false, err
		}
		if matched {
			return true, nil
		}
	}
	return false, nil
}

func comparableScalar(val any) any {
	if m, ok := val.(map[string]any); ok {
		if amt, hasAmt := m["amount"]; hasAmt {
			return amt
		}
	}
	return val
}

func parseRat(val any) (*big.Rat, bool) {
	switch v := comparableScalar(val).(type) {
	case float64:
		return new(big.Rat).SetFloat64(v), true
	case int:
		return new(big.Rat).SetInt64(int64(v)), true
	case int64:
		return new(big.Rat).SetInt64(v), true
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil, false
		}
		r, ok := new(big.Rat).SetString(s)
		return r, ok
	default:
		return nil, false
	}
}

func compareValues(a, b any) int {
	a = comparableScalar(a)
	b = comparableScalar(b)
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	if ra, okA := parseRat(a); okA {
		if rb, okB := parseRat(b); okB {
			return ra.Cmp(rb)
		}
	}
	sa := fmt.Sprintf("%v", a)
	sb := fmt.Sprintf("%v", b)
	return strings.Compare(sa, sb)
}

func evalFieldCondition(val any, cond any) bool {
	ops, ok := cond.(map[string]any)
	if !ok {
		return compareValues(val, cond) == 0
	}
	scalar := comparableScalar(val)
	for op, target := range ops {
		switch op {
		case "$null":
			wantNull := asBool(target)
			isNull := scalar == nil
			if isNull != wantNull {
				return false
			}
		case "$notNull":
			wantNotNull := asBool(target)
			isNotNull := scalar != nil
			if isNotNull != wantNotNull {
				return false
			}
		case "$eq":
			if scalar == nil || compareValues(scalar, target) != 0 {
				return false
			}
		case "$ne":
			if scalar != nil && compareValues(scalar, target) == 0 {
				return false
			}
		case "$eqi":
			if scalar == nil || !strings.EqualFold(fmt.Sprintf("%v", scalar), fmt.Sprintf("%v", target)) {
				return false
			}
		case "$nei":
			if scalar != nil && strings.EqualFold(fmt.Sprintf("%v", scalar), fmt.Sprintf("%v", target)) {
				return false
			}
		case "$gt":
			if scalar == nil || compareValues(scalar, target) <= 0 {
				return false
			}
		case "$gte":
			if scalar == nil || compareValues(scalar, target) < 0 {
				return false
			}
		case "$lt":
			if scalar == nil || compareValues(scalar, target) >= 0 {
				return false
			}
		case "$lte":
			if scalar == nil || compareValues(scalar, target) > 0 {
				return false
			}
		case "$in":
			if scalar == nil || !inList(scalar, target) {
				return false
			}
		case "$notIn":
			if scalar != nil && inList(scalar, target) {
				return false
			}
		case "$contains":
			if scalar == nil || !strings.Contains(fmt.Sprintf("%v", scalar), fmt.Sprintf("%v", target)) {
				return false
			}
		case "$containsi":
			if scalar == nil || !strings.Contains(strings.ToLower(fmt.Sprintf("%v", scalar)), strings.ToLower(fmt.Sprintf("%v", target))) {
				return false
			}
		case "$startsWith":
			if scalar == nil || !strings.HasPrefix(fmt.Sprintf("%v", scalar), fmt.Sprintf("%v", target)) {
				return false
			}
		case "$endsWith":
			if scalar == nil || !strings.HasSuffix(fmt.Sprintf("%v", scalar), fmt.Sprintf("%v", target)) {
				return false
			}
		case "$between":
			bounds, ok := target.([]any)
			if !ok || len(bounds) != 2 || scalar == nil {
				return false
			}
			if compareValues(scalar, bounds[0]) < 0 || compareValues(scalar, bounds[1]) > 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func asBool(val any) bool {
	switch v := val.(type) {
	case bool:
		return v
	case string:
		b, _ := strconv.ParseBool(strings.TrimSpace(v))
		return b
	default:
		return false
	}
}

func inList(val any, list any) bool {
	arr, ok := list.([]any)
	if !ok {
		return false
	}
	for _, item := range arr {
		if compareValues(val, item) == 0 {
			return true
		}
	}
	return false
}

func sortRecords(records []loadedRecord, _ map[string]models.Field, sorts []SortSpec) {
	slices.SortStableFunc(records, func(a, b loadedRecord) int {
		for _, s := range sorts {
			cmp := compareValues(a.byKey[s.Field], b.byKey[s.Field])
			if cmp != 0 {
				if s.Desc {
					return -cmp
				}
				return cmp
			}
		}
		// Always break ties deterministically by documentId.
		return strings.Compare(a.docID, b.docID)
	})
}

func Create(ctx context.Context, caller Caller, typeKey string, input WriteInput) (SingleResult, error) {
	pt, err := ResolveActiveType(ctx, typeKey)
	if err != nil {
		return SingleResult{}, err
	}
	policy, err := authorizeTypeAction(ctx, caller, pt, "create", "draft")
	if err != nil {
		return SingleResult{}, err
	}
	wantPublish, err := validateWriteStatus(input.Status)
	if err != nil {
		return SingleResult{}, err
	}
	if wantPublish && !integrations.TokenAllows(*caller.Token, pt.Key, "publish") {
		return SingleResult{}, models.ErrForbidden
	}
	locale, _, err := resolveLocaleForType(pt, input.Locale)
	if err != nil {
		return SingleResult{}, err
	}
	changes, clears, err := translateWritePayload(pt, policy, input.Data)
	if err != nil {
		return SingleResult{}, err
	}
	scope := tokenWriteScope(caller.Token, pt.Key, wantPublish)
	opID, err := nanoid.New()
	if err != nil {
		return SingleResult{}, err
	}
	changesJSON, _ := json.Marshal(changes)
	clearJSON, _ := json.Marshal(clears)

	settings, err := GetSettings(ctx)
	if err != nil {
		return SingleResult{}, err
	}
	skipHistory := !settings.RecordAPIHistory

	docID, err := entries.Write(ctx, scope, pt.ID, "", "create", entries.Input{
		SchemaRevision: pt.ActiveID,
		OperationID:    "api-" + opID,
		Locale:         locale,
		ChangesJSON:    string(changesJSON),
		ClearJSON:      string(clearJSON),
		SkipHistory:    skipHistory,
	})
	if err != nil {
		return SingleResult{}, err
	}
	if wantPublish {
		entry, err := entries.Get(ctx, scope, pt.ID, docID, locale)
		if err != nil {
			return SingleResult{}, err
		}
		if err := entries.Publish(ctx, scope, pt.ID, docID, entries.PublicationInput{
			ExpectedPublished: entry.PublishedID,
			Input: entries.Input{
				SchemaRevision: pt.ActiveID,
				ExpectedDraft:  entry.DraftID,
				Locale:         locale,
				SkipHistory:    skipHistory,
			},
		}); err != nil {
			return SingleResult{}, err
		}
	}
	readStatus := "published"
	if !wantPublish {
		readStatus = "draft"
	}
	return readAfterWrite(ctx, caller, pt, policy, docID, locale, readStatus)
}

func Update(ctx context.Context, caller Caller, typeKey, documentID string, input WriteInput) (SingleResult, error) {
	pt, err := ResolveActiveType(ctx, typeKey)
	if err != nil {
		return SingleResult{}, err
	}
	policy, err := authorizeTypeAction(ctx, caller, pt, "update", "draft")
	if err != nil {
		return SingleResult{}, err
	}
	wantPublish, err := validateWriteStatus(input.Status)
	if err != nil {
		return SingleResult{}, err
	}
	if wantPublish && !integrations.TokenAllows(*caller.Token, pt.Key, "publish") {
		return SingleResult{}, models.ErrForbidden
	}
	locale, _, err := resolveLocaleForType(pt, input.Locale)
	if err != nil {
		return SingleResult{}, err
	}
	changes, clears, err := translateWritePayload(pt, policy, input.Data)
	if err != nil {
		return SingleResult{}, err
	}
	scope := tokenWriteScope(caller.Token, pt.Key, wantPublish)
	opID, err := nanoid.New()
	if err != nil {
		return SingleResult{}, err
	}
	changesJSON, _ := json.Marshal(changes)
	clearJSON, _ := json.Marshal(clears)

	operation := "update"
	expectedDraft := ""
	if pt.Kind == "singleton" && documentID == "" {
		existing, exists, err := entries.FindSingleton(ctx, scope, pt.ID, locale)
		if err != nil {
			return SingleResult{}, err
		}
		if !exists {
			operation = "create"
		} else {
			if existing.Status == "in_trash" {
				restoreOp, rErr := nanoid.New()
				if rErr != nil {
					return SingleResult{}, rErr
				}
				if _, rErr := entries.Write(ctx, scope, pt.ID, existing.ID, "restore", entries.Input{
					SchemaRevision: pt.ActiveID,
					ExpectedDraft:  existing.DraftID,
					OperationID:    "api-restore-" + restoreOp,
					Locale:         locale,
				}); rErr != nil {
					return SingleResult{}, rErr
				}
				existing, err = entries.Get(ctx, scope, pt.ID, existing.ID, locale)
				if err != nil {
					return SingleResult{}, err
				}
			}
			documentID = existing.ID
			expectedDraft = existing.DraftID
		}
	} else {
		existing, err := entries.Get(ctx, scope, pt.ID, documentID, locale)
		if err != nil {
			return SingleResult{}, err
		}
		expectedDraft = existing.DraftID
	}

	settings, err := GetSettings(ctx)
	if err != nil {
		return SingleResult{}, err
	}
	skipHistory := !settings.RecordAPIHistory

	docID, err := entries.Write(ctx, scope, pt.ID, documentID, operation, entries.Input{
		SchemaRevision: pt.ActiveID,
		ExpectedDraft:  expectedDraft,
		OperationID:    "api-" + opID,
		Locale:         locale,
		ChangesJSON:    string(changesJSON),
		ClearJSON:      string(clearJSON),
		SkipHistory:    skipHistory,
	})
	if err != nil {
		return SingleResult{}, err
	}
	if wantPublish {
		entry, err := entries.Get(ctx, scope, pt.ID, docID, locale)
		if err != nil {
			return SingleResult{}, err
		}
		if err := entries.Publish(ctx, scope, pt.ID, docID, entries.PublicationInput{
			ExpectedPublished: entry.PublishedID,
			Input: entries.Input{
				SchemaRevision: pt.ActiveID,
				ExpectedDraft:  entry.DraftID,
				Locale:         locale,
				SkipHistory:    skipHistory,
			},
		}); err != nil {
			return SingleResult{}, err
		}
	}
	readStatus := "published"
	if !wantPublish {
		readStatus = "draft"
	}
	return readAfterWrite(ctx, caller, pt, policy, docID, locale, readStatus)
}

func Delete(ctx context.Context, caller Caller, typeKey, documentID string) error {
	pt, err := ResolveActiveType(ctx, typeKey)
	if err != nil {
		return err
	}
	if _, err := authorizeTypeAction(ctx, caller, pt, "delete", "draft"); err != nil {
		return err
	}
	scope := tokenWriteScope(caller.Token, pt.Key, true)
	if pt.Kind == "singleton" && documentID == "" {
		existing, exists, err := entries.FindSingleton(ctx, scope, pt.ID, "")
		if err != nil {
			return err
		}
		if !exists {
			return models.ErrNotFound
		}
		documentID = existing.ID
	}
	existing, err := entries.Get(ctx, scope, pt.ID, documentID, "")
	if err != nil {
		return err
	}
	if existing.Status == "in_trash" {
		return models.ErrNotFound
	}
	opID, err := nanoid.New()
	if err != nil {
		return err
	}
	_, err = entries.Write(ctx, scope, pt.ID, documentID, "trash", entries.Input{
		SchemaRevision: pt.ActiveID,
		ExpectedDraft:  existing.DraftID,
		OperationID:    "api-del-" + opID,
		Locale:         existing.Locale,
	})
	return err
}

func readAfterWrite(ctx context.Context, caller Caller, pt models.PostType, policy models.DeliveryPolicy, docID, locale, status string) (SingleResult, error) {
	isDefault := len(pt.Locales) == 0 || locale == pt.DefaultLocale
	vals, v, ok, err := loadVariantValues(ctx, pt, docID, locale, isDefault, status == "draft")
	if err != nil {
		return SingleResult{}, err
	}
	if !ok {
		return SingleResult{}, models.ErrNotFound
	}
	pubAt := formatDeliveryTime(v.PublishedAt)
	firstPubAt := formatDeliveryTime(v.FirstPublishedAt)
	allowed := visibleFields(pt, policy, caller)
	byKey := map[string]any{"documentId": docID}
	for _, f := range allowed {
		if val, exists := vals[f.ID]; exists {
			byKey[f.Key] = val
		} else {
			byKey[f.Key] = nil
		}
	}
	projected, err := projectRecord(ctx, caller, pt, allowed, loadedRecord{
		docID: docID, locale: locale, publishedAt: pubAt, firstPublishedAt: firstPubAt, values: vals, byKey: byKey,
	}, nil, nil, status == "draft", locale, 1, 1)
	if err != nil {
		return SingleResult{}, err
	}
	return SingleResult{Data: projected, APIVersion: policy.APIVersion}, nil
}

func translateWritePayload(pt models.PostType, policy models.DeliveryPolicy, data map[string]json.RawMessage) (map[string]json.RawMessage, []string, error) {
	if data == nil {
		return nil, nil, &models.ValidationError{
			Message: "Request body must include a data object.",
			Fields:  map[string][]string{"data": {"Provide a JSON data object."}},
		}
	}
	byKey := make(map[string]models.Field, len(pt.Fields))
	for _, f := range pt.Fields {
		byKey[f.Key] = f
	}
	privateSet := map[string]bool{}
	for _, k := range policy.PrivateFields {
		privateSet[k] = true
	}

	// Detect conflicting old alias and new canonical key in the same payload (B52).
	resolvedKeys := map[string]string{}
	changes := map[string]json.RawMessage{}
	clears := []string{}
	fieldErrors := models.FieldErrors{}

	for rawKey, rawVal := range data {
		canonical := rawKey
		if _, isField := byKey[rawKey]; !isField {
			if mapped, isAlias := policy.KeyAliases[rawKey]; isAlias {
				canonical = mapped
			}
		}
		field, ok := byKey[canonical]
		if !ok || privateSet[canonical] {
			fieldErrors.Add(rawKey, "Unknown or restricted field.")
			continue
		}
		if previous, conflict := resolvedKeys[canonical]; conflict {
			message := fmt.Sprintf("Conflicting input: cannot supply both %q and %q in the same request.", min(previous, rawKey), max(previous, rawKey))
			return nil, nil, &models.ValidationError{Message: message, Fields: models.FieldErrors{canonical: {message}}}
		}
		resolvedKeys[canonical] = rawKey
		trimmed := strings.TrimSpace(string(rawVal))
		if trimmed == "null" {
			clears = append(clears, field.ID)
			continue
		}
		changes[field.ID] = rawVal
	}
	if len(fieldErrors) > 0 {
		return nil, nil, &models.ValidationError{
			Message: "Invalid fields in data payload.",
			Fields:  fieldErrors,
		}
	}
	return changes, clears, nil
}

func tokenWriteScope(tok *models.APIToken, typeKey string, canPublish bool) models.AccessScope {
	var allowed map[string]bool
	if len(tok.Grants) > 0 {
		if _, wildcard := tok.Grants["*"]; !wildcard {
			allowed = map[string]bool{typeKey: true}
			for tk := range tok.Grants {
				allowed[tk] = true
			}
		}
	}
	return models.AccessScope{
		Actor:             "token:" + tok.ID,
		CanManageContent:  true,
		CanPublishContent: canPublish,
		AllowedTypes:      allowed,
	}
}

func IsValidationError(err error) (*models.ValidationError, bool) {
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		return ve, true
	}
	return nil, false
}
