package audit

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/observability"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type auditRow struct {
	ID           string    `db:"id"`
	Event        string    `db:"event"`
	Actor        string    `db:"actor"`
	ResourceType string    `db:"resource_type"`
	ResourceID   string    `db:"resource_id"`
	DetailsJSON  *string   `db:"details_json"`
	CreatedAt    time.Time `db:"created_at"`
}

type Filter struct {
	Actor  string
	Event  string
	From   string
	To     string
	Cutoff string
	Cursor string
	Limit  int
}

type parsedCursor struct {
	CreatedAt time.Time
	ID        string
	Cutoff    time.Time
}

func Record(ctx context.Context, event, actor, resourceType, resourceID string, details map[string]any) (models.AuditEntry, error) {
	event = strings.TrimSpace(event)
	actor = strings.TrimSpace(actor)
	if event == "" || actor == "" {
		return models.AuditEntry{}, &models.ValidationError{
			Message: "Audit event and actor are required.",
			Fields:  map[string][]string{"event": {"Provide event and actor."}},
		}
	}
	id, err := nanoid.New()
	if err != nil {
		return models.AuditEntry{}, err
	}
	now := date.Now(ctx).UTC()
	var rawDetails any
	if len(details) > 0 {
		encoded, err := json.Marshal(details)
		if err != nil {
			return models.AuditEntry{}, err
		}
		decoder := json.NewDecoder(bytes.NewReader(encoded))
		decoder.UseNumber()
		var decoded map[string]any
		if err := decoder.Decode(&decoded); err != nil {
			return models.AuditEntry{}, err
		}
		details = observability.RedactMap(decoded)
		encoded, err = json.Marshal(details)
		if err != nil {
			return models.AuditEntry{}, err
		}
		rawDetails = string(encoded)
	}
	if err := db.Table("cms_audit_logs").Insert(ctx, db.Values{
		"id":            id,
		"event":         event,
		"actor":         actor,
		"resource_type": strings.TrimSpace(resourceType),
		"resource_id":   strings.TrimSpace(resourceID),
		"details_json":  rawDetails,
		"created_at":    now,
	}); err != nil {
		return models.AuditEntry{}, err
	}
	return models.AuditEntry{
		ID:           id,
		Event:        event,
		Actor:        actor,
		ResourceType: strings.TrimSpace(resourceType),
		ResourceID:   strings.TrimSpace(resourceID),
		Details:      details,
		CreatedAt:    now.Format(time.RFC3339Nano),
	}, nil
}

func encodeCursor(ts time.Time, id string, cutoff time.Time) string {
	payload := fmt.Sprintf("%d|%s|%d", ts.UTC().UnixNano(), id, cutoff.UTC().UnixNano())
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func decodeCursor(raw string) (parsedCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return parsedCursor{}, &models.ValidationError{
			Message: "Invalid continuation cursor.",
			Fields:  map[string][]string{"cursor": {"Continuation cursor is malformed."}},
		}
	}
	parts := strings.Split(string(decoded), "|")
	if len(parts) != 3 || parts[1] == "" {
		return parsedCursor{}, &models.ValidationError{
			Message: "Invalid continuation cursor.",
			Fields:  map[string][]string{"cursor": {"Continuation cursor is malformed."}},
		}
	}
	tsNano, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || tsNano <= 0 {
		return parsedCursor{}, &models.ValidationError{
			Message: "Invalid continuation cursor.",
			Fields:  map[string][]string{"cursor": {"Continuation cursor timestamp is invalid."}},
		}
	}
	cutoffNano, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || cutoffNano <= 0 {
		return parsedCursor{}, &models.ValidationError{
			Message: "Invalid continuation cursor.",
			Fields:  map[string][]string{"cursor": {"Continuation cursor cutoff is invalid."}},
		}
	}
	return parsedCursor{
		CreatedAt: time.Unix(0, tsNano).UTC(),
		ID:        parts[1],
		Cutoff:    time.Unix(0, cutoffNano).UTC(),
	}, nil
}

func Search(ctx context.Context, filter Filter) (models.AuditPage, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	cutoff := date.Now(ctx).UTC()
	if strings.TrimSpace(filter.Cutoff) != "" {
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(filter.Cutoff))
		if err != nil {
			return models.AuditPage{}, &models.ValidationError{
				Message: "Invalid cutoff timestamp.",
				Fields:  map[string][]string{"cutoff": {"Use RFC3339 format."}},
			}
		}
		cutoff = parsed.UTC()
	}

	var cur *parsedCursor
	if strings.TrimSpace(filter.Cursor) != "" {
		c, err := decodeCursor(filter.Cursor)
		if err != nil {
			return models.AuditPage{}, err
		}
		cur = &c
		cutoff = c.Cutoff
	}

	var fromTime, toTime time.Time
	if strings.TrimSpace(filter.From) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(filter.From))
		if err != nil {
			return models.AuditPage{}, &models.ValidationError{
				Message: "Invalid start date.",
				Fields:  map[string][]string{"from": {"Use RFC3339 format."}},
			}
		}
		fromTime = parsed.UTC()
	}
	if strings.TrimSpace(filter.To) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(filter.To))
		if err != nil {
			return models.AuditPage{}, &models.ValidationError{
				Message: "Invalid end date.",
				Fields:  map[string][]string{"to": {"Use RFC3339 format."}},
			}
		}
		toTime = parsed.UTC()
	}

	q := db.Table("cms_audit_logs").
		Select("id", "event", "actor", "resource_type", "resource_id", "details_json", "created_at").
		OrderBy("created_at").OrderBy("id")
	if a := strings.TrimSpace(filter.Actor); a != "" {
		q = q.WhereEq("actor", a)
	}
	if ev := strings.TrimSpace(filter.Event); ev != "" {
		q = q.WhereEq("event", ev)
	}
	rows, err := q.Get[auditRow](ctx)
	if err != nil {
		return models.AuditPage{}, err
	}

	filtered := make([]auditRow, 0, len(rows))
	for _, r := range rows {
		ts := r.CreatedAt.UTC()
		if ts.After(cutoff) {
			continue
		}
		if !fromTime.IsZero() && ts.Before(fromTime) {
			continue
		}
		if !toTime.IsZero() && ts.After(toTime) {
			continue
		}
		if cur != nil {
			if ts.Before(cur.CreatedAt) || (ts.Equal(cur.CreatedAt) && r.ID <= cur.ID) {
				continue
			}
		}
		filtered = append(filtered, r)
	}

	done := len(filtered) <= limit
	if !done {
		filtered = filtered[:limit]
	}

	items := make([]models.AuditEntry, 0, len(filtered))
	for _, r := range filtered {
		var details map[string]any
		if r.DetailsJSON != nil && *r.DetailsJSON != "" {
			decoder := json.NewDecoder(strings.NewReader(*r.DetailsJSON))
			decoder.UseNumber()
			if decoder.Decode(&details) == nil {
				details = observability.RedactMap(details)
			} else {
				details = nil
			}
		}
		items = append(items, models.AuditEntry{
			ID:           r.ID,
			Event:        r.Event,
			Actor:        r.Actor,
			ResourceType: r.ResourceType,
			ResourceID:   r.ResourceID,
			Details:      details,
			CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}

	nextCursor := ""
	if !done && len(filtered) > 0 {
		last := filtered[len(filtered)-1]
		nextCursor = encodeCursor(last.CreatedAt, last.ID, cutoff)
	}

	return models.AuditPage{
		Items:      items,
		Cutoff:     cutoff.Format(time.RFC3339Nano),
		NextCursor: nextCursor,
		Done:       done,
	}, nil
}

func safeCSVCell(val string) string {
	if val == "" {
		return ""
	}
	switch val[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + val
	default:
		return val
	}
}

func ExportCSVPart(ctx context.Context, filter Filter) ([]byte, models.AuditPage, error) {
	page, err := Search(ctx, filter)
	if err != nil {
		return nil, models.AuditPage{}, err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"id", "created_at", "event", "actor", "resource_type", "resource_id", "details_json"})
	for _, item := range page.Items {
		detailsStr := ""
		if len(item.Details) > 0 {
			raw, _ := json.Marshal(item.Details)
			detailsStr = string(raw)
		}
		_ = w.Write([]string{
			safeCSVCell(item.ID),
			safeCSVCell(item.CreatedAt),
			safeCSVCell(item.Event),
			safeCSVCell(item.Actor),
			safeCSVCell(item.ResourceType),
			safeCSVCell(item.ResourceID),
			safeCSVCell(detailsStr),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, models.AuditPage{}, err
	}
	return buf.Bytes(), page, nil
}

// PruneOlderThan removes expired audit rows independently of content revision history (D15).
func PruneOlderThan(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays < 1 || retentionDays > 3650 {
		return 0, &models.ValidationError{
			Message: "Retention days must be between 1 and 3650.",
			Fields:  map[string][]string{"retentionDays": {"Enter a value between 1 and 3650 days."}},
		}
	}
	threshold := date.Now(ctx).UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	return db.Table("cms_audit_logs").Where("created_at", "<", threshold).Delete(ctx)
}
