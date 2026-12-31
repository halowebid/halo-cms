package wpmigrations

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"
)

// sanitizeCSVCell neutralizes spreadsheet formula execution prefixes (=, +, -, @, tab, CR) (W40).
func sanitizeCSVCell(value string) string {
	if value == "" {
		return ""
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	default:
		return value
	}
}

// ExportReportCSV serializes a MigrationReport to formula-safe CSV (W40).
func ExportReportCSV(report MigrationReport) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{"source_type", "source_id", "locale", "title", "target_type", "action", "excluded", "mapped_fields", "diagnostics"}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, rec := range report.Records {
		row := []string{
			sanitizeCSVCell(rec.SourceType),
			sanitizeCSVCell(rec.SourceID),
			sanitizeCSVCell(rec.Locale),
			sanitizeCSVCell(rec.Title),
			sanitizeCSVCell(rec.TargetTypeKey),
			sanitizeCSVCell(rec.Action),
			strconv.FormatBool(rec.Excluded),
			strconv.Itoa(rec.MappedFieldCount),
			sanitizeCSVCell(strings.Join(rec.Diagnostics, "; ")),
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
