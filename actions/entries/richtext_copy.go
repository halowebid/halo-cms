package entries

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	nanoid "github.com/matoous/go-nanoid/v2"
)

// ValidateSyncedBlockGraph rejects direct or indirect synced-block reference cycles
// (e.g., blockA -> blockB -> blockA) before persisting or rendering (L20).
func ValidateSyncedBlockGraph(rootBlockID string, raw json.RawMessage, resolver func(blockID, pinnedRevision string) (json.RawMessage, error)) error {
	var stack []string
	if strings.TrimSpace(rootBlockID) != "" {
		stack = []string{strings.TrimSpace(rootBlockID)}
	}
	return walkSyncedBlockGraph(raw, stack, resolver)
}

func walkSyncedBlockGraph(raw json.RawMessage, active []string, resolver func(blockID, pinnedRevision string) (json.RawMessage, error)) error {
	var doc LexicalDocument
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Root.Type != "root" {
		return invalid("Invalid rich text document.")
	}
	var walk func(LexicalNode) error
	walk = func(n LexicalNode) error {
		if n.Type == "syncedblock" {
			id := strings.TrimSpace(n.BlockID)
			if id != "" {
				if slices.Contains(active, id) {
					cyclePath := append(slices.Clone(active), id)
					return invalid("Circular synced block reference detected: " + strings.Join(cyclePath, " -> "))
				}
				if resolver != nil {
					nestedRaw, err := resolver(id, n.PinnedRevision)
					if err == nil && len(nestedRaw) > 0 {
						nextActive := append(slices.Clone(active), id)
						if err := walkSyncedBlockGraph(nestedRaw, nextActive, resolver); err != nil {
							return err
						}
					}
				}
			}
		}
		for _, child := range n.Children {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(doc.Root)
}

// SanitizeLexicalForCrossSiteCopy prepares a Lexical document for copying to another site:
// regenerates fresh local IDs (anchors, tabs, accordion items, remapped footnotes), validates
// asset references against destination-permitted asset IDs, strips cross-site synced blocks
// and internal dashboard links, and returns explicit diagnostics for stripped items (L05).
func SanitizeLexicalForCrossSiteCopy(raw json.RawMessage, allowedAssetIDs map[string]bool) (json.RawMessage, []string, error) {
	var doc LexicalDocument
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Root.Type != "root" {
		return nil, nil, invalid("Invalid rich text document.")
	}

	noteIDMap := map[string]string{}
	var diagnostics []string

	freshID := func(prefix string) (string, error) {
		id, err := nanoid.New(8)
		if err != nil {
			return "", err
		}
		return prefix + "_" + id, nil
	}

	var sanitizeNode func(LexicalNode) (*LexicalNode, error)
	sanitizeNode = func(n LexicalNode) (*LexicalNode, error) {
		switch n.Type {
		case "syncedblock":
			diagnostics = append(diagnostics, fmt.Sprintf("Removed cross-site synced block reference %q.", n.BlockID))
			return nil, nil
		case "image":
			assetID := strings.TrimSpace(n.AssetID)
			if assetID != "" && !allowedAssetIDs[assetID] {
				diagnostics = append(diagnostics, fmt.Sprintf("Removed inaccessible cross-site image asset %q.", assetID))
				return nil, nil
			}
		case "heading":
			if strings.TrimSpace(n.Anchor) != "" {
				suffix, err := nanoid.New(6)
				if err != nil {
					return nil, err
				}
				n.Anchor = slugifyAnchor(n.Anchor) + "-" + strings.ToLower(suffix)
			}
		case "accordionitem":
			id, err := freshID("acc")
			if err != nil {
				return nil, err
			}
			n.ItemID = id
		case "tab":
			id, err := freshID("tab")
			if err != nil {
				return nil, err
			}
			n.TabID = id
		case "footnote":
			orig := strings.TrimSpace(n.NoteID)
			if orig != "" {
				mapped, ok := noteIDMap[orig]
				if !ok {
					id, err := freshID("fn")
					if err != nil {
						return nil, err
					}
					noteIDMap[orig] = id
					mapped = id
				}
				n.NoteID = mapped
			}
		case "link":
			u := strings.TrimSpace(n.URL)
			if strings.HasPrefix(u, "/dashboard/") || strings.HasPrefix(u, "/api/") {
				diagnostics = append(diagnostics, fmt.Sprintf("Stripped internal administrative link %q.", u))
				n.URL = ""
			}
		}

		if len(n.Children) > 0 {
			cleanChildren := make([]LexicalNode, 0, len(n.Children))
			for _, child := range n.Children {
				sanitized, err := sanitizeNode(child)
				if err != nil {
					return nil, err
				}
				if sanitized != nil {
					cleanChildren = append(cleanChildren, *sanitized)
				}
			}
			// If an administrative link was stripped, unwrap its safe text children.
			if n.Type == "link" && n.URL == "" {
				if len(cleanChildren) == 0 {
					return nil, nil
				}
				return &LexicalNode{Type: "paragraph", Version: 1, Children: cleanChildren}, nil
			}
			n.Children = cleanChildren
		}
		return &n, nil
	}

	rootCopy, err := sanitizeNode(doc.Root)
	if err != nil {
		return nil, nil, err
	}
	outDoc := LexicalDocument{Root: *rootCopy}
	encoded, err := json.Marshal(outDoc)
	if err != nil {
		return nil, nil, err
	}
	return encoded, diagnostics, nil
}
