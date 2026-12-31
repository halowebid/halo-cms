package posttypes

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

func editorPresetRank(c *models.Constraints) (string, int) {
	preset := "article"
	if c != nil && c.EditorPreset != "" {
		preset = c.EditorPreset
	}
	switch preset {
	case "compact":
		return preset, 1
	case "page":
		return preset, 3
	default:
		return "article", 2
	}
}

func presetAllowsNode(preset, nodeType string) bool {
	switch nodeType {
	case "root", "paragraph", "text", "linebreak", "link":
		return true
	case "heading", "list", "listitem", "quote", "code", "code-highlight",
		"table", "tablerow", "tablecell", "image", "callout", "footnote", "toc":
		return preset == "article" || preset == "page"
	case "horizontalrule", "columns", "column", "accordion", "accordionitem",
		"tabs", "tab", "embed", "syncedblock":
		return preset == "page"
	default:
		return false
	}
}

type narrowedRichTextField struct {
	ID         string
	Key        string
	NextPreset string
}

func collectNarrowedRichTextFields(baseFields, nextFields []models.Field, out *[]narrowedRichTextField) {
	nextByID := make(map[string]models.Field, len(nextFields))
	for _, f := range nextFields {
		nextByID[f.ID] = f
	}
	for _, bf := range baseFields {
		nf, ok := nextByID[bf.ID]
		if !ok {
			continue
		}
		if bf.Kind == "richtext" {
			_, baseRank := editorPresetRank(bf.Constraints)
			nextPreset, nextRank := editorPresetRank(nf.Constraints)
			if nextRank < baseRank {
				*out = append(*out, narrowedRichTextField{ID: bf.ID, Key: bf.Key, NextPreset: nextPreset})
			}
		}
		if bf.Kind == "group" || bf.Kind == "repeater" {
			collectNarrowedRichTextFields(bf.Fields, nf.Fields, out)
		}
		if bf.Kind == "flexible" {
			nextLayouts := make(map[string]models.FieldLayout, len(nf.Layouts))
			for _, l := range nf.Layouts {
				nextLayouts[l.ID] = l
			}
			for _, bl := range bf.Layouts {
				if nl, ok := nextLayouts[bl.ID]; ok {
					collectNarrowedRichTextFields(bl.Fields, nl.Fields, out)
				}
			}
		}
	}
}

// checkRichTextPresetNarrowing scans active draft and published revisions so narrowing an editor preset
// identifies incompatible records before activation instead of stripping content on the next save (L01).
func checkRichTextPresetNarrowing(ctx context.Context, typeID string, active, candidate models.PostType) error {
	var narrowed []narrowedRichTextField
	collectNarrowedRichTextFields(active.Fields, candidate.Fields, &narrowed)
	if len(narrowed) == 0 {
		return nil
	}

	type docVariantRevRow struct {
		DocumentID  string `db:"document_id"`
		DraftID     string `db:"draft_id"`
		PublishedID string `db:"published_id"`
	}
	variants, err := db.Table("document_variants as v").
		Join("documents as d", "d.id", "=", "v.document_id").
		WhereEq("d.type_id", typeID).
		Select("v.document_id", "v.draft_id", "v.published_id").
		Get[docVariantRevRow](ctx)
	if err != nil {
		return err
	}
	if len(variants) == 0 {
		return nil
	}

	revToDoc := make(map[string]string, len(variants)*2)
	revIDs := make([]string, 0, len(variants)*2)
	for _, v := range variants {
		if v.DraftID != "" {
			if _, seen := revToDoc[v.DraftID]; !seen {
				revToDoc[v.DraftID] = v.DocumentID
				revIDs = append(revIDs, v.DraftID)
			}
		}
		if v.PublishedID != "" {
			if _, seen := revToDoc[v.PublishedID]; !seen {
				revToDoc[v.PublishedID] = v.DocumentID
				revIDs = append(revIDs, v.PublishedID)
			}
		}
	}
	if len(revIDs) == 0 {
		return nil
	}

	type payloadRow struct {
		ID      string `db:"id"`
		Payload string `db:"payload"`
	}
	revs, err := db.Table("content_revisions").
		Select("id", "payload").
		WhereIn("id", revIDs).
		Get[payloadRow](ctx)
	if err != nil {
		return err
	}

	for _, nf := range narrowed {
		affectedDocs := map[string]bool{}
		firstDisallowed := ""
		for _, rev := range revs {
			var values map[string]any
			if json.Unmarshal([]byte(rev.Payload), &values) != nil {
				continue
			}
			if badNode := findIncompatibleNodeForField(values, nf.ID, nf.NextPreset); badNode != "" {
				affectedDocs[revToDoc[rev.ID]] = true
				if firstDisallowed == "" {
					firstDisallowed = badNode
				}
			}
		}
		if len(affectedDocs) > 0 {
			docIDs := make([]string, 0, len(affectedDocs))
			for id := range affectedDocs {
				docIDs = append(docIDs, id)
			}
			return invalid(fmt.Sprintf(
				"Cannot narrow rich text field %q to %s preset: %d existing record(s) (%s) contain disallowed %q nodes.",
				nf.Key, nf.NextPreset, len(affectedDocs), strings.Join(docIDs, ", "), firstDisallowed,
			))
		}
	}
	return nil
}

func findIncompatibleNodeForField(val any, fieldID, nextPreset string) string {
	switch cur := val.(type) {
	case map[string]any:
		if rawField, ok := cur[fieldID]; ok {
			if bad := findDisallowedLexicalNode(rawField, nextPreset); bad != "" {
				return bad
			}
		}
		for _, child := range cur {
			if bad := findIncompatibleNodeForField(child, fieldID, nextPreset); bad != "" {
				return bad
			}
		}
	case []any:
		for _, item := range cur {
			if bad := findIncompatibleNodeForField(item, fieldID, nextPreset); bad != "" {
				return bad
			}
		}
	}
	return ""
}

func findDisallowedLexicalNode(val any, preset string) string {
	obj, ok := val.(map[string]any)
	if !ok {
		return ""
	}
	if root, hasRoot := obj["root"]; hasRoot {
		return findDisallowedLexicalNode(root, preset)
	}
	if nodeType, ok := obj["type"].(string); ok && nodeType != "" {
		if !presetAllowsNode(preset, nodeType) {
			return nodeType
		}
	}
	if children, ok := obj["children"].([]any); ok {
		for _, child := range children {
			if bad := findDisallowedLexicalNode(child, preset); bad != "" {
				return bad
			}
		}
	}
	return ""
}
