package wpmigrations

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// CSVImportOptions configures W16 CSV snapshot parsing with exact string keys,
// quoted multiline fields, and explicit null marker distinction.
type CSVImportOptions struct {
	Installation  string
	PostType      string
	IDColumn      string
	TitleColumn   string
	SlugColumn    string
	StatusColumn  string
	ContentColumn string
	NullMarker    string // e.g. `\N` or `NULL`; exact cell match becomes nil while `""` stays empty string
}

// ParseCSVSource parses a CSV export into a NormalizedSnapshot while preserving distinct string keys
// (such as "001", "01", and "1"), quoted newlines, and the difference between explicit null and empty text (W16).
func ParseCSVSource(data []byte, opts CSVImportOptions) (NormalizedSnapshot, error) {
	if len(data) == 0 {
		return NormalizedSnapshot{}, invalid("CSV source file is empty.")
	}
	if len(data) > MaxSourceBytes {
		return NormalizedSnapshot{}, invalid("CSV source file exceeds the 16 MiB limit.")
	}
	postType := strings.TrimSpace(opts.PostType)
	if postType == "" {
		postType = "post"
	}
	idCol := strings.TrimSpace(opts.IDColumn)
	if idCol == "" {
		idCol = "id"
	}
	titleCol := strings.TrimSpace(opts.TitleColumn)
	if titleCol == "" {
		titleCol = "title"
	}
	slugCol := strings.TrimSpace(opts.SlugColumn)
	if slugCol == "" {
		slugCol = "slug"
	}
	statusCol := strings.TrimSpace(opts.StatusColumn)
	if statusCol == "" {
		statusCol = "status"
	}
	contentCol := strings.TrimSpace(opts.ContentColumn)
	if contentCol == "" {
		contentCol = "content"
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = 0
	reader.LazyQuotes = false

	headers, err := reader.Read()
	if err == io.EOF {
		return NormalizedSnapshot{}, invalid("CSV source has no header row.")
	}
	if err != nil {
		return NormalizedSnapshot{}, invalid(fmt.Sprintf("Invalid CSV header: %v", err))
	}
	colIndex := make(map[string]int, len(headers))
	for i, h := range headers {
		// Strip UTF-8 BOM from first column if present.
		if i == 0 {
			h = strings.TrimPrefix(h, "\ufeff")
		}
		name := strings.TrimSpace(h)
		if name == "" {
			return NormalizedSnapshot{}, invalid(fmt.Sprintf("CSV column %d has an empty header.", i+1))
		}
		if _, dup := colIndex[name]; dup {
			return NormalizedSnapshot{}, invalid(fmt.Sprintf("Duplicate CSV column header %q.", name))
		}
		colIndex[name] = i
	}
	if _, ok := colIndex[idCol]; !ok {
		return NormalizedSnapshot{}, invalid(fmt.Sprintf("CSV source is missing required key column %q.", idCol))
	}

	snap := NormalizedSnapshot{
		SourceKind:   "csv",
		Installation: opts.Installation,
		Timezone:     "UTC",
		Posts:        []NormalizedPost{},
		Taxonomies:   map[string][]string{},
		CustomTables: map[string][]map[string]any{},
	}
	seenIDs := map[string]bool{}
	rowNum := 1
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return NormalizedSnapshot{}, invalid(fmt.Sprintf("Invalid CSV row %d: %v", rowNum+1, err))
		}
		rowNum++
		// Preserve exact string ID ("001", "01", "1" remain distinct!).
		rawID := record[colIndex[idCol]]
		if rawID == "" || (opts.NullMarker != "" && rawID == opts.NullMarker) {
			return NormalizedSnapshot{}, invalid(fmt.Sprintf("CSV row %d has an empty or null key.", rowNum))
		}
		if seenIDs[rawID] {
			return NormalizedSnapshot{}, invalid(fmt.Sprintf("CSV row %d has duplicate exact key %q.", rowNum, rawID))
		}
		seenIDs[rawID] = true

		post := NormalizedPost{
			ID:     rawID,
			Type:   postType,
			Status: "publish",
			Meta:   map[string]any{},
			Terms:  map[string][]string{},
		}
		for i, rawCell := range record {
			col := strings.TrimSpace(strings.TrimPrefix(headers[i], "\ufeff"))
			isNull := opts.NullMarker != "" && rawCell == opts.NullMarker
			switch col {
			case idCol:
				continue
			case titleCol:
				if !isNull {
					post.Title = rawCell
				}
			case slugCol:
				if !isNull {
					post.Slug = rawCell
				}
			case statusCol:
				if !isNull && strings.TrimSpace(rawCell) != "" {
					post.Status = strings.TrimSpace(rawCell)
				}
			case contentCol:
				if !isNull {
					post.Content = rawCell
				}
			default:
				if isNull {
					// Explicit null marker stored as nil (distinct from empty string "").
					post.Meta[col] = nil
				} else {
					post.Meta[col] = rawCell
				}
			}
		}
		snap.Posts = append(snap.Posts, post)
	}
	return snap, nil
}
