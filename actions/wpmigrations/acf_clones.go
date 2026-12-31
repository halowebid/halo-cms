package wpmigrations

import (
	"fmt"
	"slices"
	"strings"
)

// ACFCloneField describes a field or clone reference inside an ACF field group (W26).
type ACFCloneField struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Type         string   `json:"type"` // scalar kind or "clone"
	PrefixName   bool     `json:"prefixName,omitempty"`
	CloneTargets []string `json:"cloneTargets,omitempty"` // referenced group keys
}

// ACFCloneGroup represents an ACF field group whose fields may be cloned by other groups.
type ACFCloneGroup struct {
	Key    string          `json:"key"`
	Title  string          `json:"title"`
	Fields []ACFCloneField `json:"fields"`
}

// ExpandedACFField is the concrete flattened field produced by ExpandACFClones.
type ExpandedACFField struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	SourcePath string `json:"sourcePath"`
}

// ExpandACFClones expands ACF clone references into independent prefixed fields
// while rejecting direct or indirect recursive clone definitions with their exact field path (W26).
func ExpandACFClones(groups map[string]ACFCloneGroup, rootFields []ACFCloneField) ([]ExpandedACFField, error) {
	var out []ExpandedACFField
	if err := expandCloneFields(groups, rootFields, "", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func expandCloneFields(
	groups map[string]ACFCloneGroup,
	fields []ACFCloneField,
	namePrefix string,
	activeGroups []string,
	fieldPath []string,
	out *[]ExpandedACFField,
) error {
	for _, field := range fields {
		effectiveName := field.Name
		if namePrefix != "" && field.Name != "" {
			effectiveName = namePrefix + "_" + field.Name
		}
		currentPath := append(slices.Clone(fieldPath), effectiveName)
		if field.Type != "clone" {
			*out = append(*out, ExpandedACFField{
				Key:        field.Key,
				Name:       effectiveName,
				Type:       field.Type,
				SourcePath: strings.Join(currentPath, " -> "),
			})
			continue
		}
		childPrefix := namePrefix
		if field.PrefixName && field.Name != "" {
			childPrefix = effectiveName
		}
		for _, targetGroupKey := range field.CloneTargets {
			if slices.Contains(activeGroups, targetGroupKey) {
				cyclePath := append(slices.Clone(currentPath), targetGroupKey)
				return invalid(fmt.Sprintf("Recursive ACF clone definition detected at field path: %s.", strings.Join(cyclePath, " -> ")))
			}
			group, ok := groups[targetGroupKey]
			if !ok {
				return invalid(fmt.Sprintf("ACF clone target group %q not found at field path: %s.", targetGroupKey, strings.Join(currentPath, " -> ")))
			}
			nextActive := append(slices.Clone(activeGroups), targetGroupKey)
			nextPath := append(slices.Clone(currentPath), targetGroupKey)
			if err := expandCloneFields(groups, group.Fields, childPrefix, nextActive, nextPath, out); err != nil {
				return err
			}
		}
	}
	return nil
}
