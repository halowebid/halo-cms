package aiassist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
)

var ErrProviderUnavailable = errors.New("no AI provider is configured")

type Provider interface {
	ProposeFields(ctx context.Context, prompt string) (SchemaProposal, error)
	TranslateStrings(ctx context.Context, sourceLocale, targetLocale string, texts map[string]string) (map[string]string, error)
}

type SchemaProposal struct {
	Label  string         `json:"label"`
	Plural string         `json:"plural"`
	Key    string         `json:"key"`
	Kind   string         `json:"kind"`
	Fields []models.Field `json:"fields"`
}

// ProposeSchema validates an AI proposal against standard post-type rules without mutating any schema (X08).
func ProposeSchema(ctx context.Context, provider Provider, prompt string) (SchemaProposal, error) {
	if provider == nil {
		return SchemaProposal{}, ErrProviderUnavailable
	}
	proposal, err := provider.ProposeFields(ctx, prompt)
	if err != nil {
		return SchemaProposal{}, err
	}
	if proposal.Kind == "" {
		proposal.Kind = "collection"
	}
	candidateFields := make([]models.Field, len(proposal.Fields))
	copy(candidateFields, proposal.Fields)
	for i := range candidateFields {
		if candidateFields[i].ID == "" {
			id, err := nanoid.New()
			if err != nil {
				return SchemaProposal{}, err
			}
			candidateFields[i].ID = id
		}
	}
	if err := posttypes.ValidateDefinition(proposal.Label, proposal.Plural, proposal.Key, proposal.Kind, candidateFields); err != nil {
		return SchemaProposal{}, err
	}
	return proposal, nil
}

// TranslateDraft translates localized text fields into a target locale draft while preserving non-text values and order (X07, B43).
// It never publishes and rejects stale writes if the target draft changed since expectedTargetDraft.
func TranslateDraft(
	ctx context.Context,
	provider Provider,
	scope models.AccessScope,
	typeID, docID, targetLocale, expectedTargetDraft string,
) (string, error) {
	if provider == nil {
		return "", ErrProviderUnavailable
	}
	if !scope.CanManageContent && !scope.FullAdmin {
		return "", models.ErrForbidden
	}
	pt, err := posttypes.Get(ctx, typeID, true)
	if err != nil {
		return "", err
	}
	if len(pt.Locales) == 0 || !slices.Contains(pt.Locales, targetLocale) || targetLocale == pt.DefaultLocale {
		return "", &models.ValidationError{
			Message: "Select a valid non-default target locale.",
			Fields:  map[string][]string{"targetLocale": {"Choose one of the post type's target locales."}},
		}
	}
	sourceEntry, err := entries.Get(ctx, scope, typeID, docID, pt.DefaultLocale)
	if err != nil {
		return "", err
	}
	targetEntry, err := entries.Get(ctx, scope, typeID, docID, targetLocale)
	if err != nil {
		return "", err
	}
	// B43: If the editor modified the target translation while a suggestion was pending, refuse to overwrite.
	if targetEntry.DraftID != expectedTargetDraft {
		return "", fmt.Errorf("%w: target translation was edited concurrently", models.ErrConflict)
	}

	toTranslate := map[string]string{}
	collectTranslatableStrings(pt.Fields, sourceEntry.Values, "", toTranslate)
	translated, err := provider.TranslateStrings(ctx, pt.DefaultLocale, targetLocale, toTranslate)
	if err != nil {
		return "", err
	}

	// Build target localized payload preserving booleans, numbers, enums, relations, media, and repeater row order.
	changes := map[string]any{}
	for _, f := range pt.Fields {
		if !f.Localized {
			continue
		}
		raw, ok := sourceEntry.Values[f.ID]
		if !ok {
			continue
		}
		changes[f.ID] = applyTranslations(f, raw, f.ID, translated)
	}

	rawChanges, err := json.Marshal(changes)
	if err != nil {
		return "", err
	}
	opID, err := nanoid.New()
	if err != nil {
		return "", err
	}
	return entries.Write(ctx, scope, typeID, docID, "update", entries.Input{
		SchemaRevision: pt.ActiveID,
		ExpectedDraft:  expectedTargetDraft,
		OperationID:    "ai-tr-" + opID,
		Locale:         targetLocale,
		ChangesJSON:    string(rawChanges),
		ClearJSON:      "[]",
	})
}

func collectTranslatableStrings(fields []models.Field, values map[string]json.RawMessage, prefix string, dst map[string]string) {
	for _, f := range fields {
		if prefix == "" && !f.Localized {
			continue
		}
		raw, ok := values[f.ID]
		if !ok || len(raw) == 0 || string(raw) == "null" {
			continue
		}
		path := f.ID
		if prefix != "" {
			path = prefix + "." + f.ID
		}
		switch f.Kind {
		case "text", "textarea":
			var s string
			if json.Unmarshal(raw, &s) == nil && s != "" {
				dst[path] = s
			}
		case "group":
			var nested map[string]json.RawMessage
			if json.Unmarshal(raw, &nested) == nil {
				collectTranslatableStrings(f.Fields, nested, path, dst)
			}
		case "repeater":
			var rows []struct {
				ID     string                     `json:"id"`
				Values map[string]json.RawMessage `json:"values"`
			}
			if json.Unmarshal(raw, &rows) == nil {
				for i, r := range rows {
					collectTranslatableStrings(f.Fields, r.Values, fmt.Sprintf("%s[%d]", path, i), dst)
				}
			}
		case "flexible":
			var blocks []struct {
				ID     string                     `json:"id"`
				Layout string                     `json:"layout"`
				Values map[string]json.RawMessage `json:"values"`
			}
			if json.Unmarshal(raw, &blocks) == nil {
				byLayout := map[string][]models.Field{}
				for _, l := range f.Layouts {
					byLayout[l.Key] = l.Fields
				}
				for i, b := range blocks {
					if lf, ok := byLayout[b.Layout]; ok {
						collectTranslatableStrings(lf, b.Values, fmt.Sprintf("%s[%d]", path, i), dst)
					}
				}
			}
		}
	}
}

func applyTranslations(f models.Field, raw json.RawMessage, path string, translated map[string]string) any {
	switch f.Kind {
	case "text", "textarea":
		if t, ok := translated[path]; ok {
			return t
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
	case "group":
		var nested map[string]json.RawMessage
		if json.Unmarshal(raw, &nested) == nil {
			out := map[string]any{}
			for _, child := range f.Fields {
				if cv, ok := nested[child.ID]; ok {
					out[child.ID] = applyTranslations(child, cv, path+"."+child.ID, translated)
				}
			}
			return out
		}
	case "repeater":
		var rows []struct {
			ID     string                     `json:"id"`
			Values map[string]json.RawMessage `json:"values"`
		}
		if json.Unmarshal(raw, &rows) == nil {
			out := make([]map[string]any, 0, len(rows))
			for i, r := range rows {
				// Generate fresh row IDs for the new locale while preserving exact order and non-text fields.
				newID, _ := nanoid.New()
				rowVals := map[string]any{}
				for _, child := range f.Fields {
					if cv, ok := r.Values[child.ID]; ok {
						rowVals[child.ID] = applyTranslations(child, cv, fmt.Sprintf("%s[%d].%s", path, i, child.ID), translated)
					}
				}
				out = append(out, map[string]any{"id": newID, "values": rowVals})
			}
			return out
		}
	case "flexible":
		var blocks []struct {
			ID     string                     `json:"id"`
			Layout string                     `json:"layout"`
			Values map[string]json.RawMessage `json:"values"`
		}
		if json.Unmarshal(raw, &blocks) == nil {
			byLayout := map[string][]models.Field{}
			for _, l := range f.Layouts {
				byLayout[l.Key] = l.Fields
			}
			out := make([]map[string]any, 0, len(blocks))
			for i, b := range blocks {
				newID, _ := nanoid.New()
				blockVals := map[string]any{}
				if lf, ok := byLayout[b.Layout]; ok {
					for _, child := range lf {
						if cv, ok := b.Values[child.ID]; ok {
							blockVals[child.ID] = applyTranslations(child, cv, fmt.Sprintf("%s[%d].%s", path, i, child.ID), translated)
						}
					}
				}
				out = append(out, map[string]any{"id": newID, "layout": b.Layout, "values": blockVals})
			}
			return out
		}
	}
	var generic any
	_ = json.Unmarshal(raw, &generic)
	return generic
}
