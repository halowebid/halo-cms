package site

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
)

type WordPressClassicMenuItem struct {
	ID       string
	ParentID string
	Type     string
	ObjectID string
	Title    string
	URL      string
	Target   string
}

func ConvertWordPressClassicNavigation(items []WordPressClassicMenuItem, publishedURLs map[string]string) ([]models.MenuItem, error) {
	knownIDs := make(map[string]bool, len(items))
	for _, item := range items {
		if id := strings.TrimSpace(item.ID); id != "" {
			knownIDs[id] = true
		}
	}
	result := make([]models.MenuItem, 0, len(items))
	for _, item := range items {
		parentID := strings.TrimSpace(item.ParentID)
		if parentID != "" && parentID != "0" {
			if !knownIDs[parentID] {
				return nil, navigationImportError(fmt.Sprintf("Menu item %q references missing parent %q.", strings.TrimSpace(item.Title), parentID))
			}
			return nil, navigationImportError("Nested menu items are not supported.")
		}
		if item.Target != "" && item.Target != "_self" && item.Target != "_blank" {
			return nil, navigationImportError("Unsupported link target.")
		}
		target := item.URL
		switch item.Type {
		case "custom":
		case "post_type":
			var ok bool
			target, ok = publishedURLs[item.ObjectID]
			if item.ObjectID == "" || !ok {
				return nil, navigationImportError("Document has no published URL.")
			}
		default:
			return nil, navigationImportError("Unsupported classic menu item type.")
		}
		converted, err := importedMenuItem(item.Title, target, item.Target == "_blank")
		if err != nil {
			return nil, err
		}
		result = append(result, converted)
	}
	return result, nil
}

var wordpressBlockComment = regexp.MustCompile(`(?s)<!--\s*(/?)wp:([a-z0-9-]+(?:/[a-z0-9-]+)?)(.*?)-->`)

type wordpressNavigationLink struct {
	Label         string          `json:"label"`
	URL           string          `json:"url"`
	Kind          string          `json:"kind"`
	ID            json.RawMessage `json:"id"`
	OpensInNewTab bool            `json:"opensInNewTab"`
}

func ConvertWordPressBlockNavigation(content string, publishedURLs map[string]string) ([]models.MenuItem, error) {
	result := make([]models.MenuItem, 0)
	stack := make([]string, 0, 2)
	last := 0
	wrapperSeen := false
	matches := wordpressBlockComment.FindAllStringSubmatchIndex(content, -1)
	if len(matches) == 0 && strings.TrimSpace(content) != "" {
		return nil, navigationImportError("No navigation blocks found.")
	}
	for _, match := range matches {
		if strings.Contains(content[last:match[0]], "<!-- wp:") || strings.Contains(content[last:match[0]], "<!-- /wp:") {
			return nil, navigationImportError("Malformed block comment.")
		}
		closing := content[match[2]:match[3]] == "/"
		name := strings.TrimPrefix(content[match[4]:match[5]], "core/")
		attrs := strings.TrimSpace(content[match[6]:match[7]])
		selfClosing := strings.HasSuffix(attrs, "/")
		if selfClosing {
			attrs = strings.TrimSpace(strings.TrimSuffix(attrs, "/"))
		}
		last = match[1]
		if closing {
			if attrs != "" || len(stack) == 0 || stack[len(stack)-1] != name {
				return nil, navigationImportError("Invalid block nesting.")
			}
			stack = stack[:len(stack)-1]
			continue
		}
		switch name {
		case "navigation":
			if wrapperSeen || len(stack) != 0 || len(result) != 0 || selfClosing {
				return nil, navigationImportError("Invalid navigation wrapper.")
			}
			if attrs != "" && !json.Valid([]byte(attrs)) {
				return nil, navigationImportError("Invalid navigation attributes.")
			}
			wrapperSeen = true
			stack = append(stack, name)
		case "navigation-link":
			if len(stack) > 1 || len(stack) == 1 && stack[0] != "navigation" || wrapperSeen && len(stack) == 0 {
				return nil, navigationImportError("Nested navigation links are not supported.")
			}
			var link wordpressNavigationLink
			if attrs == "" || json.Unmarshal([]byte(attrs), &link) != nil {
				return nil, navigationImportError("Invalid navigation link attributes.")
			}
			target := link.URL
			switch link.Kind {
			case "custom":
			case "post-type":
				id := strings.TrimSpace(string(link.ID))
				if strings.HasPrefix(id, "\"") {
					if json.Unmarshal(link.ID, &id) != nil {
						return nil, navigationImportError("Invalid document ID.")
					}
				}
				if _, err := strconv.ParseUint(id, 10, 64); err != nil || id == "0" {
					return nil, navigationImportError("Invalid document ID.")
				}
				var ok bool
				target, ok = publishedURLs[id]
				if !ok {
					return nil, navigationImportError("Document has no published URL.")
				}
			default:
				return nil, navigationImportError("Unsupported navigation link kind.")
			}
			item, err := importedMenuItem(link.Label, target, link.OpensInNewTab)
			if err != nil {
				return nil, err
			}
			result = append(result, item)
			if !selfClosing {
				stack = append(stack, name)
			}
		default:
			return nil, navigationImportError("Unsupported navigation block.")
		}
	}
	if len(stack) != 0 || strings.Contains(content[last:], "<!-- wp:") || strings.Contains(content[last:], "<!-- /wp:") {
		return nil, navigationImportError("Invalid or incomplete navigation blocks.")
	}
	return result, nil
}

func importedMenuItem(label, target string, newTab bool) (models.MenuItem, error) {
	label = strings.TrimSpace(label)
	target = strings.TrimSpace(target)
	if label == "" || !isSafeMenuURL(target) {
		return models.MenuItem{}, navigationImportError("Every menu link needs a label and a safe URL.")
	}
	id, err := nanoid.New()
	if err != nil {
		return models.MenuItem{}, err
	}
	return models.MenuItem{ID: id, Label: label, URL: target, OpenInNewTab: newTab}, nil
}

func navigationImportError(message string) error {
	return fmt.Errorf("%w: %s", models.ErrInvalid, message)
}
