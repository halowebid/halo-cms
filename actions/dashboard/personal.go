package dashboard

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var DefaultWidgetOrder = []string{
	"metrics",
	"recent_updated",
	"recent_published",
	"assigned_reviews",
	"upcoming_releases",
}

type PersonalLayout struct {
	WidgetOrder   []string `json:"widgetOrder"`
	HiddenWidgets []string `json:"hiddenWidgets"`
}

type RecentItem struct {
	ID          string `json:"id"`
	TypeID      string `json:"typeId"`
	Title       string `json:"title"`
	Plural      string `json:"plural"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

type AssignedReviewItem struct {
	DocumentID string `json:"documentId"`
	TypeID     string `json:"typeId"`
	Title      string `json:"title"`
	Locale     string `json:"locale"`
	Stage      string `json:"stage"`
}

type UpcomingReleaseItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ScheduledAt string `json:"scheduledAt,omitempty"`
	Timezone    string `json:"timezone"`
}

type Overview struct {
	ActiveTypes       int64                 `json:"activeTypes"`
	Drafts            int64                 `json:"drafts"`
	Published         int64                 `json:"published"`
	Modified          int64                 `json:"modified"`
	Trashed           int64                 `json:"trashed"`
	Recent            []RecentItem          `json:"recent"`
	RecentlyPublished []RecentItem          `json:"recentlyPublished"`
	AssignedReviews   []AssignedReviewItem  `json:"assignedReviews"`
	UpcomingReleases  []UpcomingReleaseItem `json:"upcomingReleases"`
	PersonalLayout    PersonalLayout        `json:"personalLayout"`
}

type layoutRow struct {
	Subject           string `db:"subject"`
	WidgetOrderJSON   string `db:"widget_order_json"`
	HiddenWidgetsJSON string `db:"hidden_widgets_json"`
}

func GetPersonalLayout(ctx context.Context, subject string) (PersonalLayout, error) {
	subject = strings.TrimSpace(subject)
	def := PersonalLayout{
		WidgetOrder:   append([]string(nil), DefaultWidgetOrder...),
		HiddenWidgets: []string{},
	}
	if subject == "" {
		return def, nil
	}
	row, err := db.Table("cms_dashboard_layouts").
		Select("subject", "widget_order_json", "hidden_widgets_json").
		WhereEq("subject", subject).
		First[layoutRow](ctx)
	if db.IsNotFound(err) {
		return def, nil
	}
	if err != nil {
		return PersonalLayout{}, err
	}
	var order, hidden []string
	_ = json.Unmarshal([]byte(row.WidgetOrderJSON), &order)
	_ = json.Unmarshal([]byte(row.HiddenWidgetsJSON), &hidden)
	order = normalizeWidgetOrder(order)
	if hidden == nil {
		hidden = []string{}
	}
	return PersonalLayout{WidgetOrder: order, HiddenWidgets: hidden}, nil
}

func normalizeWidgetOrder(input []string) []string {
	out := make([]string, 0, len(DefaultWidgetOrder))
	for _, w := range input {
		w = strings.TrimSpace(w)
		if slices.Contains(DefaultWidgetOrder, w) && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	for _, w := range DefaultWidgetOrder {
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func SavePersonalLayout(ctx context.Context, subject string, widgetOrder, hiddenWidgets []string) (PersonalLayout, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return PersonalLayout{}, models.ErrForbidden
	}
	order := normalizeWidgetOrder(widgetOrder)
	hidden := make([]string, 0, len(hiddenWidgets))
	for _, w := range hiddenWidgets {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		if !slices.Contains(DefaultWidgetOrder, w) {
			return PersonalLayout{}, &models.ValidationError{
				Message: "Unknown dashboard widget.",
				Fields:  map[string][]string{"hiddenWidgets": {"Widget " + w + " is not recognized."}},
			}
		}
		if !slices.Contains(hidden, w) {
			hidden = append(hidden, w)
		}
	}
	orderJSON, _ := json.Marshal(order)
	hiddenJSON, _ := json.Marshal(hidden)
	now := date.Now(ctx).UTC()

	exists, err := db.Table("cms_dashboard_layouts").WhereEq("subject", subject).Exists(ctx)
	if err != nil {
		return PersonalLayout{}, err
	}
	if exists {
		if _, err := db.Table("cms_dashboard_layouts").WhereEq("subject", subject).Update(ctx, db.Values{
			"widget_order_json":   string(orderJSON),
			"hidden_widgets_json": string(hiddenJSON),
			"updated_at":          now,
		}); err != nil {
			return PersonalLayout{}, err
		}
	} else {
		if err := db.Table("cms_dashboard_layouts").Insert(ctx, db.Values{
			"subject":             subject,
			"widget_order_json":   string(orderJSON),
			"hidden_widgets_json": string(hiddenJSON),
			"created_at":          now,
			"updated_at":          now,
		}); err != nil {
			return PersonalLayout{}, err
		}
	}
	return PersonalLayout{WidgetOrder: order, HiddenWidgets: hidden}, nil
}

// BuildOverview computes personal dashboard metrics and lists strictly within the caller's authorized types,
// keeping updatedAt distinct from publishedAt and falling back to document ID when title is blank (P03 / Scenario 19).
func BuildOverview(ctx context.Context, scope models.AccessScope, subject string) (Overview, error) {
	layout, err := GetPersonalLayout(ctx, subject)
	if err != nil {
		return Overview{}, err
	}
	ov := Overview{
		Recent:            []RecentItem{},
		RecentlyPublished: []RecentItem{},
		AssignedReviews:   []AssignedReviewItem{},
		UpcomingReleases:  []UpcomingReleaseItem{},
		PersonalLayout:    layout,
	}
	if !scope.CanManageContent {
		return ov, nil
	}
	allowedKeys := make([]any, 0, len(scope.AllowedTypes))
	for key := range scope.AllowedTypes {
		allowedKeys = append(allowedKeys, key)
	}
	if scope.AllowedTypes != nil && len(allowedKeys) == 0 {
		return ov, nil
	}

	typesQ := db.Table("post_types").
		Join("type_revisions", "type_revisions.id", "=", "post_types.active_id").
		WhereColumn("type_revisions.type_id", "=", "post_types.id").
		WhereEq("post_types.status", "active")
	if scope.AllowedTypes != nil {
		typesQ = typesQ.WhereIn("post_types.type_key", allowedKeys)
	}
	activeTypes, err := typesQ.Count(ctx)
	if err != nil {
		return Overview{}, err
	}
	ov.ActiveTypes = int64(activeTypes)

	type docVariantRow struct {
		ID          string     `db:"id"`
		TypeID      string     `db:"type_id"`
		Title       string     `db:"title"`
		Status      string     `db:"status"`
		UpdatedAt   time.Time  `db:"updated_at"`
		Definition  string     `db:"definition"`
		DraftID     *string    `db:"draft_id"`
		PublishedID *string    `db:"published_id"`
		PubTime     *time.Time `db:"pub_time"`
	}
	q := db.Table("documents").
		Join("post_types", "post_types.id", "=", "documents.type_id").
		Join("type_revisions", "type_revisions.id", "=", "post_types.active_id").
		LeftJoin("document_variants", "document_variants.document_id", "=", "documents.id").
		LeftJoin("content_revisions as pub_rev", "pub_rev.id", "=", "document_variants.published_id").
		WhereColumn("type_revisions.type_id", "=", "post_types.id").
		WhereEq("post_types.status", "active")
	if scope.AllowedTypes != nil {
		q = q.WhereIn("post_types.type_key", allowedKeys)
	}
	if scope.OwnContentOnly {
		q = q.WhereEq("documents.creator", scope.Actor)
	}
	rows, err := q.Select(
		"documents.id",
		"documents.type_id",
		"documents.title",
		"documents.status",
		"documents.updated_at",
		"type_revisions.definition",
		"document_variants.draft_id",
		"document_variants.published_id",
		"pub_rev.created_at as pub_time",
	).Get[docVariantRow](ctx)
	if err != nil {
		return Overview{}, err
	}

	type docSummary struct {
		id         string
		typeID     string
		title      string
		plural     string
		status     string
		updatedAt  time.Time
		pubAt      time.Time
		hasPub     bool
		isModified bool
	}
	byDoc := map[string]*docSummary{}
	for _, r := range rows {
		s, ok := byDoc[r.ID]
		if !ok {
			var def struct {
				Plural string `json:"plural"`
			}
			_ = json.Unmarshal([]byte(r.Definition), &def)
			title := strings.TrimSpace(r.Title)
			if title == "" {
				title = r.ID
			}
			s = &docSummary{
				id:        r.ID,
				typeID:    r.TypeID,
				title:     title,
				plural:    def.Plural,
				status:    r.Status,
				updatedAt: r.UpdatedAt.UTC(),
			}
			byDoc[r.ID] = s
		}
		draftID := ""
		if r.DraftID != nil {
			draftID = *r.DraftID
		}
		pubID := ""
		if r.PublishedID != nil {
			pubID = *r.PublishedID
		}
		if pubID != "" {
			s.hasPub = true
			if r.PubTime != nil && r.PubTime.UTC().After(s.pubAt) {
				s.pubAt = r.PubTime.UTC()
			}
			if draftID != "" && draftID != pubID {
				s.isModified = true
			}
		}
	}

	updatedList := make([]*docSummary, 0, len(byDoc))
	publishedList := make([]*docSummary, 0, len(byDoc))
	for _, s := range byDoc {
		if s.status == "in_trash" {
			ov.Trashed++
			continue
		}
		ov.Drafts++
		if s.hasPub {
			if s.isModified {
				ov.Modified++
			} else {
				ov.Published++
			}
			publishedList = append(publishedList, s)
		}
		updatedList = append(updatedList, s)
	}

	sort.Slice(updatedList, func(i, j int) bool {
		if !updatedList[i].updatedAt.Equal(updatedList[j].updatedAt) {
			return updatedList[i].updatedAt.After(updatedList[j].updatedAt)
		}
		return updatedList[i].id < updatedList[j].id
	})
	for i, s := range updatedList {
		if i >= 5 {
			break
		}
		ov.Recent = append(ov.Recent, RecentItem{
			ID:        s.id,
			TypeID:    s.typeID,
			Title:     s.title,
			Plural:    s.plural,
			UpdatedAt: s.updatedAt.Format(time.RFC3339),
		})
	}

	sort.Slice(publishedList, func(i, j int) bool {
		if !publishedList[i].pubAt.Equal(publishedList[j].pubAt) {
			return publishedList[i].pubAt.After(publishedList[j].pubAt)
		}
		return publishedList[i].id < publishedList[j].id
	})
	for i, s := range publishedList {
		if i >= 5 {
			break
		}
		pubStr := ""
		if !s.pubAt.IsZero() {
			pubStr = s.pubAt.Format(time.RFC3339)
		}
		ov.RecentlyPublished = append(ov.RecentlyPublished, RecentItem{
			ID:          s.id,
			TypeID:      s.typeID,
			Title:       s.title,
			Plural:      s.plural,
			PublishedAt: pubStr,
		})
	}

	if subject != "" {
		type assignedRow struct {
			DocumentID string `db:"document_id"`
			TypeID     string `db:"type_id"`
			TypeKey    string `db:"type_key"`
			Title      string `db:"title"`
			Locale     string `db:"locale"`
			Stage      string `db:"stage"`
		}
		assigned, err := db.Table("editorial_reviews as er").
			Join("documents as d", "d.id", "=", "er.document_id").
			Join("post_types as pt", "pt.id", "=", "d.type_id").
			WhereEq("er.assignee", subject).
			Select("er.document_id", "d.type_id", "pt.type_key", "d.title", "er.locale", "er.stage").
			OrderByDesc("er.updated_at").
			Limit(10).
			Get[assignedRow](ctx)
		if err == nil {
			for _, a := range assigned {
				if !scope.CanAccessType(a.TypeKey) {
					continue
				}
				title := strings.TrimSpace(a.Title)
				if title == "" {
					title = a.DocumentID
				}
				ov.AssignedReviews = append(ov.AssignedReviews, AssignedReviewItem{
					DocumentID: a.DocumentID,
					TypeID:     a.TypeID,
					Title:      title,
					Locale:     a.Locale,
					Stage:      a.Stage,
				})
			}
		}
	}

	type releaseRow struct {
		ID          string     `db:"id"`
		Name        string     `db:"name"`
		ScheduledAt *time.Time `db:"scheduled_at"`
		Timezone    string     `db:"timezone"`
	}
	rels, err := db.Table("editorial_releases").
		WhereEq("status", "pending").
		Select("id", "name", "scheduled_at", "timezone").
		OrderBy("scheduled_at").OrderBy("id").
		Limit(5).
		Get[releaseRow](ctx)
	if err == nil {
		for _, rel := range rels {
			sched := ""
			if rel.ScheduledAt != nil {
				sched = rel.ScheduledAt.UTC().Format(time.RFC3339)
			}
			ov.UpcomingReleases = append(ov.UpcomingReleases, UpcomingReleaseItem{
				ID:          rel.ID,
				Name:        rel.Name,
				ScheduledAt: sched,
				Timezone:    rel.Timezone,
			})
		}
	}

	return ov, nil
}
