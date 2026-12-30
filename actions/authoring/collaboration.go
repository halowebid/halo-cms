package authoring

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

const collabSessionTTL = 5 * time.Minute

type anchoredCommentRow struct {
	ID         string    `db:"id"`
	DocumentID string    `db:"document_id"`
	Locale     string    `db:"locale"`
	FieldID    string    `db:"field_id"`
	AnchorID   string    `db:"anchor_id"`
	QuoteText  *string   `db:"quote_text"`
	Placed     bool      `db:"placed"`
	Author     string    `db:"author"`
	Body       string    `db:"body"`
	Resolved   bool      `db:"resolved"`
	CreatedAt  time.Time `db:"created_at"`
}

type suggestionRow struct {
	ID           string    `db:"id"`
	DocumentID   string    `db:"document_id"`
	Locale       string    `db:"locale"`
	FieldID      string    `db:"field_id"`
	AnchorID     string    `db:"anchor_id"`
	BaseRevision string    `db:"base_revision"`
	Kind         string    `db:"kind"`
	OriginalText string    `db:"original_text"`
	ProposedText string    `db:"proposed_text"`
	Status       string    `db:"status"`
	Author       string    `db:"author"`
	ResolvedBy   string    `db:"resolved_by"`
	CreatedAt    time.Time `db:"created_at"`
	UpdatedAt    time.Time `db:"updated_at"`
}

type collabSessionRow struct {
	ID           string    `db:"id"`
	DocumentID   string    `db:"document_id"`
	Locale       string    `db:"locale"`
	FieldID      string    `db:"field_id"`
	Actor        string    `db:"actor"`
	Subject      string    `db:"subject"`
	Role         string    `db:"role"`
	BaseRevision string    `db:"base_revision"`
	CursorPath   string    `db:"cursor_path"`
	ExpiresAt    time.Time `db:"expires_at"`
	Revoked      bool      `db:"revoked"`
}

type AnchoredCommentInput struct {
	DocumentID string
	Locale     string
	FieldID    string
	AnchorID   string
	QuoteText  string
	Body       string
}

type SuggestionInput struct {
	DocumentID   string
	Locale       string
	FieldID      string
	AnchorID     string
	BaseRevision string
	Kind         string
	OriginalText string
	ProposedText string
}

type JoinCollabInput struct {
	DocumentID   string
	Locale       string
	FieldID      string
	Role         string
	BaseRevision string
	CursorPath   string
}

func AddAnchoredComment(ctx context.Context, scope models.AccessScope, input AnchoredCommentInput) (models.EditorialComment, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.EditorialComment{}, models.ErrForbidden
	}
	body := strings.TrimSpace(input.Body)
	if body == "" || len(body) > 2000 {
		return models.EditorialComment{}, &models.ValidationError{
			Message: "Comment body is required.",
			Fields:  map[string][]string{"body": {"Enter a note up to 2000 characters."}},
		}
	}
	id, err := nanoid.New()
	if err != nil {
		return models.EditorialComment{}, err
	}
	now := date.Now(ctx).UTC()
	quote := strings.TrimSpace(input.QuoteText)
	var quoteVal any
	if quote != "" {
		quoteVal = quote
	}
	if err := db.Table("editorial_comments").Insert(ctx, db.Values{
		"id":          id,
		"document_id": input.DocumentID,
		"locale":      input.Locale,
		"field_id":    strings.TrimSpace(input.FieldID),
		"anchor_id":   strings.TrimSpace(input.AnchorID),
		"quote_text":  quoteVal,
		"placed":      true,
		"author":      scope.Actor,
		"body":        body,
		"resolved":    false,
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		return models.EditorialComment{}, err
	}
	return models.EditorialComment{
		ID:         id,
		DocumentID: input.DocumentID,
		Locale:     input.Locale,
		FieldID:    strings.TrimSpace(input.FieldID),
		AnchorID:   strings.TrimSpace(input.AnchorID),
		QuoteText:  quote,
		Placed:     true,
		Author:     scope.Actor,
		Body:       body,
		Resolved:   false,
		CreatedAt:  now.Format(time.RFC3339),
	}, nil
}

func ListAnchoredComments(ctx context.Context, documentID, locale string) ([]models.EditorialComment, error) {
	rows, err := db.Table("editorial_comments").
		Select("id", "document_id", "locale", "field_id", "anchor_id", "quote_text", "placed", "author", "body", "resolved", "created_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		OrderBy("created_at").OrderBy("id").
		Get[anchoredCommentRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.EditorialComment, 0, len(rows))
	for _, r := range rows {
		q := ""
		if r.QuoteText != nil {
			q = *r.QuoteText
		}
		out = append(out, models.EditorialComment{
			ID:         r.ID,
			DocumentID: r.DocumentID,
			Locale:     r.Locale,
			FieldID:    r.FieldID,
			AnchorID:   r.AnchorID,
			QuoteText:  q,
			Placed:     r.Placed,
			Author:     r.Author,
			Body:       r.Body,
			Resolved:   r.Resolved,
			CreatedAt:  r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

// ReconcileCommentAnchors marks anchored comments as unplaced when their anchored block or exact phrase disappears,
// rather than attaching to an identical phrase elsewhere in the document.
func ReconcileCommentAnchors(ctx context.Context, documentID, locale, fieldID string, rawLexical json.RawMessage) (int, error) {
	var doc entries.LexicalDocument
	if err := json.Unmarshal(rawLexical, &doc); err != nil {
		return 0, err
	}
	anchors := map[string]string{}
	allText := collectAnchorsAndText(doc.Root, anchors)
	rows, err := db.Table("editorial_comments").
		Select("id", "document_id", "locale", "field_id", "anchor_id", "quote_text", "placed", "author", "body", "resolved", "created_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		WhereEq("field_id", fieldID).
		Get[anchoredCommentRow](ctx)
	if err != nil {
		return 0, err
	}
	unplacedCount := 0
	now := date.Now(ctx).UTC()
	for _, r := range rows {
		if !r.Placed {
			unplacedCount++
			continue
		}
		quote := ""
		if r.QuoteText != nil {
			quote = strings.TrimSpace(*r.QuoteText)
		}
		stillValid := true
		if r.AnchorID != "" {
			anchoredText, ok := anchors[r.AnchorID]
			if !ok {
				stillValid = false
			} else if quote != "" && !strings.Contains(anchoredText, quote) {
				stillValid = false
			}
		} else if quote != "" {
			// Require unambiguous single occurrence if only quote_text was recorded.
			if strings.Count(allText, quote) != 1 {
				stillValid = false
			}
		}
		if !stillValid {
			if _, err := db.Table("editorial_comments").WhereEq("id", r.ID).Update(ctx, db.Values{
				"placed":     false,
				"updated_at": now,
			}); err != nil {
				return unplacedCount, err
			}
			unplacedCount++
		}
	}
	return unplacedCount, nil
}

func collectAnchorsAndText(node entries.LexicalNode, anchors map[string]string) string {
	var b strings.Builder
	var walk func(entries.LexicalNode) string
	walk = func(n entries.LexicalNode) string {
		var local strings.Builder
		if n.Type == "text" || n.Type == "code-highlight" {
			local.WriteString(n.Text)
		}
		for _, c := range n.Children {
			local.WriteString(walk(c))
		}
		txt := local.String()
		if n.Anchor != "" {
			anchors[n.Anchor] = txt
		}
		if n.ItemID != "" {
			anchors[n.ItemID] = txt
		}
		if n.TabID != "" {
			anchors[n.TabID] = txt
		}
		return txt
	}
	b.WriteString(walk(node))
	return b.String()
}

var validSuggestionKinds = []string{"insert", "replace", "delete", "note"}

func CreateSuggestion(ctx context.Context, scope models.AccessScope, input SuggestionInput) (models.EditorialSuggestion, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.EditorialSuggestion{}, models.ErrForbidden
	}
	kind := strings.TrimSpace(input.Kind)
	if !slices.Contains(validSuggestionKinds, kind) {
		return models.EditorialSuggestion{}, &models.ValidationError{
			Message: "Unsupported suggestion kind.",
			Fields:  map[string][]string{"kind": {"Kind must be insert, replace, delete, or note."}},
		}
	}
	if strings.TrimSpace(input.OriginalText) == "" && strings.TrimSpace(input.ProposedText) == "" {
		return models.EditorialSuggestion{}, &models.ValidationError{
			Message: "Suggestion text is required.",
			Fields:  map[string][]string{"proposedText": {"Provide original or proposed text."}},
		}
	}
	id, err := nanoid.New()
	if err != nil {
		return models.EditorialSuggestion{}, err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("editorial_suggestions").Insert(ctx, db.Values{
		"id":            id,
		"document_id":   input.DocumentID,
		"locale":        input.Locale,
		"field_id":      strings.TrimSpace(input.FieldID),
		"anchor_id":     strings.TrimSpace(input.AnchorID),
		"base_revision": strings.TrimSpace(input.BaseRevision),
		"kind":          kind,
		"original_text": input.OriginalText,
		"proposed_text": input.ProposedText,
		"status":        "open",
		"author":        scope.Actor,
		"resolved_by":   "",
		"created_at":    now,
		"updated_at":    now,
	}); err != nil {
		return models.EditorialSuggestion{}, err
	}
	return models.EditorialSuggestion{
		ID:           id,
		DocumentID:   input.DocumentID,
		Locale:       input.Locale,
		FieldID:      strings.TrimSpace(input.FieldID),
		AnchorID:     strings.TrimSpace(input.AnchorID),
		BaseRevision: strings.TrimSpace(input.BaseRevision),
		Kind:         kind,
		OriginalText: input.OriginalText,
		ProposedText: input.ProposedText,
		Status:       "open",
		Author:       scope.Actor,
		CreatedAt:    now.Format(time.RFC3339),
		UpdatedAt:    now.Format(time.RFC3339),
	}, nil
}

func ListSuggestions(ctx context.Context, documentID, locale string) ([]models.EditorialSuggestion, error) {
	rows, err := db.Table("editorial_suggestions").
		Select("id", "document_id", "locale", "field_id", "anchor_id", "base_revision", "kind", "original_text", "proposed_text", "status", "author", "resolved_by", "created_at", "updated_at").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		OrderBy("created_at").OrderBy("id").
		Get[suggestionRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.EditorialSuggestion, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.EditorialSuggestion{
			ID:           r.ID,
			DocumentID:   r.DocumentID,
			Locale:       r.Locale,
			FieldID:      r.FieldID,
			AnchorID:     r.AnchorID,
			BaseRevision: r.BaseRevision,
			Kind:         r.Kind,
			OriginalText: r.OriginalText,
			ProposedText: r.ProposedText,
			Status:       r.Status,
			Author:       r.Author,
			ResolvedBy:   r.ResolvedBy,
			CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:    r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

func ResolveSuggestion(ctx context.Context, scope models.AccessScope, documentID, suggestionID, decision string) (models.EditorialSuggestion, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.EditorialSuggestion{}, models.ErrForbidden
	}
	var status string
	switch strings.TrimSpace(decision) {
	case "accept", "accepted":
		status = "accepted"
	case "reject", "rejected":
		status = "rejected"
	default:
		return models.EditorialSuggestion{}, &models.ValidationError{
			Message: "Unsupported suggestion decision.",
			Fields:  map[string][]string{"decision": {"Decision must be accept or reject."}},
		}
	}
	row, err := db.Table("editorial_suggestions").
		Select("id", "document_id", "locale", "field_id", "anchor_id", "base_revision", "kind", "original_text", "proposed_text", "status", "author", "resolved_by", "created_at", "updated_at").
		WhereEq("id", suggestionID).
		WhereEq("document_id", documentID).
		First[suggestionRow](ctx)
	if db.IsNotFound(err) {
		return models.EditorialSuggestion{}, models.ErrNotFound
	}
	if err != nil {
		return models.EditorialSuggestion{}, err
	}
	now := date.Now(ctx).UTC()
	if _, err := db.Table("editorial_suggestions").WhereEq("id", suggestionID).Update(ctx, db.Values{
		"status":      status,
		"resolved_by": scope.Actor,
		"updated_at":  now,
	}); err != nil {
		return models.EditorialSuggestion{}, err
	}
	return models.EditorialSuggestion{
		ID:           row.ID,
		DocumentID:   row.DocumentID,
		Locale:       row.Locale,
		FieldID:      row.FieldID,
		AnchorID:     row.AnchorID,
		BaseRevision: row.BaseRevision,
		Kind:         row.Kind,
		OriginalText: row.OriginalText,
		ProposedText: row.ProposedText,
		Status:       status,
		Author:       row.Author,
		ResolvedBy:   scope.Actor,
		CreatedAt:    row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:    now.Format(time.RFC3339),
	}, nil
}

func JoinCollabSession(ctx context.Context, scope models.AccessScope, subject string, input JoinCollabInput) (models.CollabSession, error) {
	role := strings.TrimSpace(input.Role)
	if role == "" {
		role = "viewer"
	}
	switch role {
	case "editor":
		if !scope.CanManageContent && !scope.FullAdmin {
			return models.CollabSession{}, models.ErrForbidden
		}
	case "viewer":
		if !scope.CanManageContent && !scope.FullAdmin && !scope.CanPublishContent && !scope.CanDesignTypes {
			return models.CollabSession{}, models.ErrForbidden
		}
	default:
		return models.CollabSession{}, &models.ValidationError{
			Message: "Unsupported collaboration role.",
			Fields:  map[string][]string{"role": {"Role must be editor or viewer."}},
		}
	}
	id, err := nanoid.New()
	if err != nil {
		return models.CollabSession{}, err
	}
	now := date.Now(ctx).UTC()
	expires := now.Add(collabSessionTTL)
	if err := db.Table("editorial_collab_sessions").Insert(ctx, db.Values{
		"id":            id,
		"document_id":   input.DocumentID,
		"locale":        input.Locale,
		"field_id":      strings.TrimSpace(input.FieldID),
		"actor":         scope.Actor,
		"subject":       strings.TrimSpace(subject),
		"role":          role,
		"base_revision": strings.TrimSpace(input.BaseRevision),
		"cursor_path":   strings.TrimSpace(input.CursorPath),
		"expires_at":    expires,
		"revoked":       false,
		"created_at":    now,
		"updated_at":    now,
	}); err != nil {
		return models.CollabSession{}, err
	}
	return models.CollabSession{
		ID:           id,
		DocumentID:   input.DocumentID,
		Locale:       input.Locale,
		FieldID:      strings.TrimSpace(input.FieldID),
		Actor:        scope.Actor,
		Subject:      strings.TrimSpace(subject),
		Role:         role,
		BaseRevision: strings.TrimSpace(input.BaseRevision),
		CursorPath:   strings.TrimSpace(input.CursorPath),
		ExpiresAt:    expires.Format(time.RFC3339),
		Revoked:      false,
	}, nil
}

func HeartbeatCollabSession(ctx context.Context, subject, sessionID, cursorPath string) (models.CollabSession, error) {
	row, err := db.Table("editorial_collab_sessions").
		Select("id", "document_id", "locale", "field_id", "actor", "subject", "role", "base_revision", "cursor_path", "expires_at", "revoked").
		WhereEq("id", sessionID).
		First[collabSessionRow](ctx)
	if db.IsNotFound(err) {
		return models.CollabSession{}, models.ErrNotFound
	}
	if err != nil {
		return models.CollabSession{}, err
	}
	now := date.Now(ctx).UTC()
	if row.Revoked || row.Subject != strings.TrimSpace(subject) || now.After(row.ExpiresAt) {
		return models.CollabSession{}, models.ErrForbidden
	}
	expires := now.Add(collabSessionTTL)
	if _, err := db.Table("editorial_collab_sessions").WhereEq("id", sessionID).Update(ctx, db.Values{
		"cursor_path": strings.TrimSpace(cursorPath),
		"expires_at":  expires,
		"updated_at":  now,
	}); err != nil {
		return models.CollabSession{}, err
	}
	return models.CollabSession{
		ID:           row.ID,
		DocumentID:   row.DocumentID,
		Locale:       row.Locale,
		FieldID:      row.FieldID,
		Actor:        row.Actor,
		Subject:      row.Subject,
		Role:         row.Role,
		BaseRevision: row.BaseRevision,
		CursorPath:   strings.TrimSpace(cursorPath),
		ExpiresAt:    expires.Format(time.RFC3339),
		Revoked:      false,
	}, nil
}

func ListActivePresence(ctx context.Context, documentID, locale, fieldID string) ([]models.CollabSession, error) {
	rows, err := db.Table("editorial_collab_sessions").
		Select("id", "document_id", "locale", "field_id", "actor", "subject", "role", "base_revision", "cursor_path", "expires_at", "revoked").
		WhereEq("document_id", documentID).
		WhereEq("locale", locale).
		WhereEq("field_id", fieldID).
		WhereEq("revoked", false).
		OrderBy("id").
		Get[collabSessionRow](ctx)
	if err != nil {
		return nil, err
	}
	now := date.Now(ctx).UTC()
	out := make([]models.CollabSession, 0, len(rows))
	for _, r := range rows {
		if now.After(r.ExpiresAt) {
			continue
		}
		out = append(out, models.CollabSession{
			ID:           r.ID,
			DocumentID:   r.DocumentID,
			Locale:       r.Locale,
			FieldID:      r.FieldID,
			Actor:        r.Actor,
			Subject:      r.Subject,
			Role:         r.Role,
			BaseRevision: r.BaseRevision,
			CursorPath:   r.CursorPath,
			ExpiresAt:    r.ExpiresAt.UTC().Format(time.RFC3339),
			Revoked:      false,
		})
	}
	return out, nil
}

func RevokeCollabSession(ctx context.Context, scope models.AccessScope, documentID, sessionID string) error {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.ErrForbidden
	}
	exists, err := db.Table("editorial_collab_sessions").
		WhereEq("id", sessionID).
		WhereEq("document_id", documentID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrNotFound
	}
	_, err = db.Table("editorial_collab_sessions").WhereEq("id", sessionID).Update(ctx, db.Values{
		"revoked":    true,
		"updated_at": date.Now(ctx).UTC(),
	})
	return err
}

// SubmitCollabEdit enforces editor role and active non-revoked session before converging independent paragraph edits.
func SubmitCollabEdit(ctx context.Context, scope models.AccessScope, subject, documentID, sessionID string, baseParagraphs, currentParagraphs, incomingParagraphs map[string]string) (models.ParagraphMergeResult, error) {
	row, err := db.Table("editorial_collab_sessions").
		Select("id", "document_id", "locale", "field_id", "actor", "subject", "role", "base_revision", "cursor_path", "expires_at", "revoked").
		WhereEq("id", sessionID).
		WhereEq("document_id", documentID).
		First[collabSessionRow](ctx)
	if db.IsNotFound(err) {
		return models.ParagraphMergeResult{}, models.ErrNotFound
	}
	if err != nil {
		return models.ParagraphMergeResult{}, err
	}
	now := date.Now(ctx).UTC()
	if row.Revoked || now.After(row.ExpiresAt) || row.Role != "editor" || row.Subject != strings.TrimSpace(subject) {
		return models.ParagraphMergeResult{}, models.ErrForbidden
	}
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.ParagraphMergeResult{}, models.ErrForbidden
	}
	return MergeParagraphEdits(baseParagraphs, currentParagraphs, incomingParagraphs), nil
}

// MergeParagraphEdits converges independent paragraph changes cleanly while reporting overlapping edits on the same paragraph.
func MergeParagraphEdits(baseParagraphs, currentParagraphs, incomingParagraphs map[string]string) models.ParagraphMergeResult {
	keySet := map[string]bool{}
	for k := range baseParagraphs {
		keySet[k] = true
	}
	for k := range currentParagraphs {
		keySet[k] = true
	}
	for k := range incomingParagraphs {
		keySet[k] = true
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	merged := make(map[string]string, len(keys))
	var conflicts []models.ParagraphConflict
	for _, k := range keys {
		baseVal := baseParagraphs[k]
		currVal := currentParagraphs[k]
		incVal := incomingParagraphs[k]
		currChanged := currVal != baseVal
		incChanged := incVal != baseVal

		switch {
		case !currChanged && !incChanged:
			merged[k] = baseVal
		case currChanged && !incChanged:
			merged[k] = currVal
		case !currChanged && incChanged:
			merged[k] = incVal
		case currVal == incVal:
			merged[k] = currVal
		default:
			merged[k] = currVal
			conflicts = append(conflicts, models.ParagraphConflict{
				ParagraphKey: k,
				BaseText:     baseVal,
				CurrentText:  currVal,
				IncomingText: incVal,
			})
		}
	}
	return models.ParagraphMergeResult{
		Converged: len(conflicts) == 0,
		Merged:    merged,
		Conflicts: conflicts,
	}
}
