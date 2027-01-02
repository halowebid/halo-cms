package entries

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
)

type BulkInput struct {
	Action           string           `json:"action"`
	Locale           string           `json:"locale"`
	DocumentIDs      []string         `json:"documentIds"`
	ExpectedVersions map[string]int64 `json:"expectedVersions"`
}

type BulkItemOutcome struct {
	DocumentID string `json:"documentId"`
	Status     string `json:"status"`
	Reason     string `json:"reason,omitempty"`
}

type BulkResult struct {
	Action    string            `json:"action"`
	Total     int               `json:"total"`
	Succeeded int               `json:"succeeded"`
	Failed    int               `json:"failed"`
	Outcomes  []BulkItemOutcome `json:"outcomes"`
}

// BulkExecute applies an ordinary bulk action row-by-row with independent outcomes (D07).
// It enforces per-row permissions and publish gates rather than bypassing policy or applying release atomicity.
func BulkExecute(ctx context.Context, scope models.AccessScope, typeID string, input BulkInput) (BulkResult, error) {
	action := strings.TrimSpace(input.Action)
	switch action {
	case "publish", "unpublish":
		if !scope.CanPublishContent && !scope.FullAdmin {
			return BulkResult{}, models.ErrForbidden
		}
	case "trash", "restore":
		if !scope.CanManageContent && !scope.FullAdmin {
			return BulkResult{}, models.ErrForbidden
		}
	default:
		return BulkResult{}, &models.ValidationError{
			Message: "Unsupported bulk action.",
			Fields:  map[string][]string{"action": {"Action must be publish, unpublish, trash, or restore."}},
		}
	}
	if len(input.DocumentIDs) == 0 || len(input.DocumentIDs) > 100 {
		return BulkResult{}, &models.ValidationError{
			Message: "Select between 1 and 100 entries for a bulk action.",
			Fields:  map[string][]string{"documentIds": {"Provide 1 to 100 document IDs."}},
		}
	}
	if input.ExpectedVersions != nil {
		for _, rawID := range input.DocumentIDs {
			id := strings.TrimSpace(rawID)
			if id == "" {
				continue
			}
			if _, ok := input.ExpectedVersions[id]; !ok {
				return BulkResult{}, &models.ValidationError{
					Message: "Provide an expected version for each entry.",
					Fields:  map[string][]string{"expectedVersions": {"Provide an expected version for each document ID."}},
				}
			}
		}
	}
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return BulkResult{}, err
	}
	if !scope.CanAccessType(pt.Key) {
		return BulkResult{}, models.ErrForbidden
	}
	locale := strings.TrimSpace(input.Locale)
	if len(pt.Locales) > 0 && locale == "" {
		locale = pt.DefaultLocale
	}

	seen := map[string]bool{}
	res := BulkResult{
		Action:   action,
		Outcomes: make([]BulkItemOutcome, 0, len(input.DocumentIDs)),
	}
	for _, rawID := range input.DocumentIDs {
		docID := strings.TrimSpace(rawID)
		if docID == "" || seen[docID] {
			continue
		}
		seen[docID] = true
		res.Total++

		entry, err := Get(ctx, scope, typeID, docID, locale)
		if err != nil {
			res.Failed++
			res.Outcomes = append(res.Outcomes, BulkItemOutcome{
				DocumentID: docID,
				Status:     bulkErrorStatus(err),
				Reason:     err.Error(),
			})
			continue
		}

		if input.ExpectedVersions != nil {
			version, err := strconv.ParseInt(entry.Version, 10, 64)
			if err != nil || version != input.ExpectedVersions[docID] {
				res.Failed++
				res.Outcomes = append(res.Outcomes, BulkItemOutcome{
					DocumentID: docID,
					Status:     "stale",
					Reason:     "Entry version does not match the expected version.",
				})
				continue
			}
		}

		mutation := Input{Locale: entry.Locale, SchemaRevision: pt.ActiveID, ExpectedDraft: entry.DraftID, ExpectedVersion: entry.Version}
		publication := PublicationInput{Input: mutation, ExpectedPublished: entry.PublishedID}
		var opErr error
		switch action {
		case "publish":
			opErr = Publish(ctx, scope, typeID, docID, publication)
		case "unpublish":
			opErr = Unpublish(ctx, scope, typeID, docID, "keep_draft", publication)
		case "trash", "restore":
			opID, err := nanoid.New()
			if err != nil {
				return res, err
			}
			mutation.OperationID = "bulk-" + opID
			_, opErr = Write(ctx, scope, typeID, docID, action, mutation)
		}

		if opErr != nil {
			res.Failed++
			res.Outcomes = append(res.Outcomes, BulkItemOutcome{
				DocumentID: docID,
				Status:     bulkErrorStatus(opErr),
				Reason:     opErr.Error(),
			})
			continue
		}
		res.Succeeded++
		res.Outcomes = append(res.Outcomes, BulkItemOutcome{
			DocumentID: docID,
			Status:     "ok",
		})
	}
	return res, nil
}

func bulkErrorStatus(err error) string {
	switch {
	case errors.Is(err, models.ErrConflict):
		return "stale"
	case errors.Is(err, models.ErrForbidden):
		return "denied"
	case errors.Is(err, models.ErrNotFound):
		return "not_found"
	default:
		return "invalid"
	}
}

type FillLocalePreview struct {
	SourceLocale        string                     `json:"sourceLocale"`
	TargetLocale        string                     `json:"targetLocale"`
	Values              map[string]json.RawMessage `json:"values"`
	ExcludedTargets     []string                   `json:"excludedTargets,omitempty"`
	SkippedUniqueFields []string                   `json:"skippedUniqueFields,omitempty"`
}

// FillFromLocale builds an unsaved localized draft copy from another locale (D09).
// It regenerates embedded component row IDs, matches relations by stable document identity,
// excludes inaccessible relation targets, and never persists until the author saves.
func FillFromLocale(ctx context.Context, scope models.AccessScope, typeID, docID, sourceLocale, targetLocale string) (FillLocalePreview, error) {
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return FillLocalePreview{}, err
	}
	if !scope.CanAccessType(pt.Key) {
		return FillLocalePreview{}, models.ErrForbidden
	}
	sourceLocale = strings.TrimSpace(sourceLocale)
	targetLocale = strings.TrimSpace(targetLocale)
	if len(pt.Locales) == 0 || !slices.Contains(pt.Locales, sourceLocale) || !slices.Contains(pt.Locales, targetLocale) || sourceLocale == targetLocale {
		return FillLocalePreview{}, &models.ValidationError{
			Message: "Select two distinct enabled locales.",
			Fields:  map[string][]string{"sourceLocale": {"Provide distinct enabled source and target locales."}},
		}
	}
	sourceEntry, err := Get(ctx, scope, typeID, docID, sourceLocale)
	if err != nil {
		return FillLocalePreview{}, err
	}

	preview := FillLocalePreview{
		SourceLocale: sourceLocale,
		TargetLocale: targetLocale,
		Values:       map[string]json.RawMessage{},
	}
	for _, field := range pt.Fields {
		if !scope.CanAccessField(pt.Key, field.Key) {
			continue
		}
		raw, ok := sourceEntry.Values[field.ID]
		if !ok || len(raw) == 0 {
			continue
		}
		if field.Unique {
			preview.SkippedUniqueFields = append(preview.SkippedUniqueFields, field.Key)
			continue
		}
		copied, excluded := cloneLocalizedFieldValue(scope, field, raw)
		preview.ExcludedTargets = append(preview.ExcludedTargets, excluded...)
		if len(copied) > 0 {
			preview.Values[field.ID] = copied
		}
	}
	return preview, nil
}

func cloneLocalizedFieldValue(scope models.AccessScope, field models.Field, raw json.RawMessage) (json.RawMessage, []string) {
	switch field.Kind {
	case "relation":
		targetKey := ""
		if field.Constraints != nil {
			targetKey = field.Constraints.TargetTypeKey
		}
		if targetKey != "" && !scope.CanAccessType(targetKey) {
			var one string
			if json.Unmarshal(raw, &one) == nil && one != "" {
				return nil, []string{one}
			}
			var many []string
			if json.Unmarshal(raw, &many) == nil && len(many) > 0 {
				return nil, many
			}
			return nil, nil
		}
		return append(json.RawMessage(nil), raw...), nil
	case "repeater", "flexible":
		var rows []map[string]any
		if err := json.Unmarshal(raw, &rows); err != nil {
			return append(json.RawMessage(nil), raw...), nil
		}
		var excluded []string
		cloned := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			nextRow := make(map[string]any, len(row))
			for k, v := range row {
				nextRow[k] = v
			}
			if freshID, err := nanoid.New(); err == nil {
				nextRow["id"] = freshID
			}
			subFields := field.Fields
			if field.Kind == "flexible" {
				layoutKey, _ := row["layout"].(string)
				for _, l := range field.Layouts {
					if l.Key == layoutKey {
						subFields = l.Fields
						break
					}
				}
			}
			if valsMap, ok := row["values"].(map[string]any); ok {
				nextVals := make(map[string]any, len(valsMap))
				for _, sf := range subFields {
					sv, exists := valsMap[sf.ID]
					if !exists {
						continue
					}
					encodedSub, _ := json.Marshal(sv)
					clonedSub, subExcl := cloneLocalizedFieldValue(scope, sf, encodedSub)
					excluded = append(excluded, subExcl...)
					if len(clonedSub) > 0 {
						var decoded any
						if json.Unmarshal(clonedSub, &decoded) == nil {
							nextVals[sf.ID] = decoded
						}
					}
				}
				nextRow["values"] = nextVals
			}
			cloned = append(cloned, nextRow)
		}
		encoded, err := json.Marshal(cloned)
		if err != nil {
			return nil, excluded
		}
		return json.RawMessage(encoded), excluded
	default:
		return append(json.RawMessage(nil), raw...), nil
	}
}
