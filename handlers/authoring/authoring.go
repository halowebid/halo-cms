package authoring

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	authoringactions "github.com/halowebid/halo-cms/actions/authoring"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/handlers/accounts"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type syncedBlockForm struct {
	Name        string `json:"name"`
	Locale      string `json:"locale"`
	PayloadJSON string `json:"payloadJson"`
}

func (f *syncedBlockForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(120)),
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.PayloadJSON, rule.Max(2<<20)),
	)
}

type detachForm struct {
	PreferDraft bool `json:"preferDraft"`
}

func (f *detachForm) Rules() validation.Rules {
	return validation.For(f)
}

type anchoredCommentForm struct {
	Locale    string `json:"locale"`
	FieldID   string `json:"fieldId"`
	AnchorID  string `json:"anchorId"`
	QuoteText string `json:"quoteText"`
	Body      string `json:"body"`
}

func (f *anchoredCommentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.FieldID, rule.Max(21)),
		rule.Field(&f.AnchorID, rule.Max(64)),
		rule.Field(&f.QuoteText, rule.Max(500)),
		rule.Field(&f.Body, rule.Required, rule.Max(2000)),
	)
}

type suggestionForm struct {
	Locale       string `json:"locale"`
	FieldID      string `json:"fieldId"`
	AnchorID     string `json:"anchorId"`
	BaseRevision string `json:"baseRevision"`
	Kind         string `json:"kind"`
	OriginalText string `json:"originalText"`
	ProposedText string `json:"proposedText"`
}

func (f *suggestionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.FieldID, rule.Max(21)),
		rule.Field(&f.AnchorID, rule.Max(64)),
		rule.Field(&f.BaseRevision, rule.Max(21)),
		rule.Field(&f.Kind, rule.Required, rule.Max(24)),
		rule.Field(&f.OriginalText, rule.Max(4000)),
		rule.Field(&f.ProposedText, rule.Max(4000)),
	)
}

type resolveSuggestionForm struct {
	Decision string `json:"decision"`
}

func (f *resolveSuggestionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Decision, rule.Required, rule.Max(24)))
}

type joinCollabForm struct {
	Locale       string `json:"locale"`
	FieldID      string `json:"fieldId"`
	Role         string `json:"role"`
	BaseRevision string `json:"baseRevision"`
	CursorPath   string `json:"cursorPath"`
}

func (f *joinCollabForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Locale, rule.Max(64)),
		rule.Field(&f.FieldID, rule.Max(21)),
		rule.Field(&f.Role, rule.Max(16)),
		rule.Field(&f.BaseRevision, rule.Max(21)),
		rule.Field(&f.CursorPath, rule.Max(128)),
	)
}

type heartbeatForm struct {
	SessionID  string `json:"sessionId"`
	CursorPath string `json:"cursorPath"`
}

func (f *heartbeatForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SessionID, rule.Required, rule.Max(21)),
		rule.Field(&f.CursorPath, rule.Max(128)),
	)
}

type revokeCollabForm struct {
	SessionID string `json:"sessionId"`
}

func (f *revokeCollabForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.SessionID, rule.Required, rule.Max(21)))
}

type mergeCollabForm struct {
	SessionID    string `json:"sessionId"`
	BaseJSON     string `json:"baseJson"`
	CurrentJSON  string `json:"currentJson"`
	IncomingJSON string `json:"incomingJson"`
}

func (f *mergeCollabForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SessionID, rule.Required, rule.Max(21)),
		rule.Field(&f.BaseJSON, rule.Required, rule.Max(1<<20)),
		rule.Field(&f.CurrentJSON, rule.Required, rule.Max(1<<20)),
		rule.Field(&f.IncomingJSON, rule.Required, rule.Max(1<<20)),
	)
}

type presenceQuery struct {
	Locale  string `json:"locale"`
	FieldID string `json:"fieldId"`
}

func (q *presenceQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Locale, rule.Max(64)),
		rule.Field(&q.FieldID, rule.Max(21)),
	)
}

func isInertiaRequest(r *web.Request) bool {
	return r.Header.Get("X-Inertia") == "true"
}

func IndexSyncedBlocks(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	blocks, err := authoringactions.ListSyncedBlocks(r, scope)
	if err != nil {
		return failure(err)
	}
	if r.IsJSON() || (!isInertiaRequest(r) && strings.Contains(r.Header.Get("Accept"), "application/json")) {
		return web.JSON(map[string]any{"blocks": blocks}).WithHeader("Cache-Control", "no-store")
	}
	return inertia.Render("synced-blocks/index", inertia.Props{
		"blocks": blocks,
	})
}

func StoreSyncedBlock(r *web.Request) *web.Response {
	form, err := r.Validate[syncedBlockForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	block, err := authoringactions.CreateSyncedBlock(r, scope, authoringactions.SyncedBlockInput{
		Name:    form.Name,
		Locale:  form.Locale,
		Payload: json.RawMessage(form.PayloadJSON),
	})
	if err != nil {
		return failure(err)
	}
	if isInertiaRequest(r) {
		return web.Redirect("/dashboard/synced-blocks").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(block).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func UpdateSyncedBlock(r *web.Request) *web.Response {
	form, err := r.Validate[syncedBlockForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	block, err := authoringactions.UpdateSyncedBlock(r, scope, r.PathValue("block"), authoringactions.SyncedBlockInput{
		Name:    form.Name,
		Locale:  form.Locale,
		Payload: json.RawMessage(form.PayloadJSON),
	})
	if err != nil {
		return failure(err)
	}
	if isInertiaRequest(r) {
		return web.Redirect("/dashboard/synced-blocks").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(block).WithHeader("Cache-Control", "no-store")
}

func PublishSyncedBlock(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	block, err := authoringactions.PublishSyncedBlock(r, scope, r.PathValue("block"))
	if err != nil {
		return failure(err)
	}
	if isInertiaRequest(r) {
		return web.Redirect("/dashboard/synced-blocks").WithStatus(http.StatusSeeOther)
	}
	return web.JSON(block).WithHeader("Cache-Control", "no-store")
}

func DetachSyncedBlock(r *web.Request) *web.Response {
	form, err := r.Validate[detachForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	copied, err := authoringactions.DetachSyncedBlock(r, scope, r.PathValue("block"), form.PreferDraft)
	if err != nil {
		return failure(err)
	}
	return web.JSON(map[string]any{"payload": copied}).WithHeader("Cache-Control", "no-store")
}

func StoreAnchoredComment(r *web.Request) *web.Response {
	form, err := r.Validate[anchoredCommentForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	entry, err := entries.Get(r, scope, r.PathValue("type"), r.PathValue("document"), form.Locale)
	if err != nil {
		return failure(err)
	}
	comment, err := authoringactions.AddAnchoredComment(r, scope, authoringactions.AnchoredCommentInput{
		DocumentID: entry.ID,
		Locale:     entry.Locale,
		FieldID:    form.FieldID,
		AnchorID:   form.AnchorID,
		QuoteText:  form.QuoteText,
		Body:       form.Body,
	})
	if err != nil {
		return failure(err)
	}
	return web.JSON(comment).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func IndexSuggestions(r *web.Request) *web.Response {
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	entry, err := entries.Get(r, scope, r.PathValue("type"), r.PathValue("document"), r.URL.Query().Get("locale"))
	if err != nil {
		return failure(err)
	}
	items, err := authoringactions.ListSuggestions(r, entry.ID, entry.Locale)
	if err != nil {
		return failure(err)
	}
	return web.JSON(map[string]any{"suggestions": items}).WithHeader("Cache-Control", "no-store")
}

func StoreSuggestion(r *web.Request) *web.Response {
	form, err := r.Validate[suggestionForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	entry, err := entries.Get(r, scope, r.PathValue("type"), r.PathValue("document"), form.Locale)
	if err != nil {
		return failure(err)
	}
	item, err := authoringactions.CreateSuggestion(r, scope, authoringactions.SuggestionInput{
		DocumentID:   entry.ID,
		Locale:       entry.Locale,
		FieldID:      form.FieldID,
		AnchorID:     form.AnchorID,
		BaseRevision: form.BaseRevision,
		Kind:         form.Kind,
		OriginalText: form.OriginalText,
		ProposedText: form.ProposedText,
	})
	if err != nil {
		return failure(err)
	}
	return web.JSON(item).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func ResolveSuggestion(r *web.Request) *web.Response {
	form, err := r.Validate[resolveSuggestionForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := entries.Get(r, scope, r.PathValue("type"), r.PathValue("document"), ""); err != nil {
		return failure(err)
	}
	item, err := authoringactions.ResolveSuggestion(r, scope, r.PathValue("document"), r.PathValue("suggestion"), form.Decision)
	if err != nil {
		return failure(err)
	}
	return web.JSON(item).WithHeader("Cache-Control", "no-store")
}

func JoinCollab(r *web.Request) *web.Response {
	form, err := r.Validate[joinCollabForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	entry, err := entries.Get(r, scope, r.PathValue("type"), r.PathValue("document"), form.Locale)
	if err != nil {
		return failure(err)
	}
	session, err := authoringactions.JoinCollabSession(r, scope, accounts.Actor(r), authoringactions.JoinCollabInput{
		DocumentID:   entry.ID,
		Locale:       entry.Locale,
		FieldID:      form.FieldID,
		Role:         form.Role,
		BaseRevision: form.BaseRevision,
		CursorPath:   form.CursorPath,
	})
	if err != nil {
		return failure(err)
	}
	return web.JSON(session).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func Presence(r *web.Request) *web.Response {
	query, err := r.Query[presenceQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	entry, err := entries.Get(r, scope, r.PathValue("type"), r.PathValue("document"), query.Locale)
	if err != nil {
		return failure(err)
	}
	sessions, err := authoringactions.ListActivePresence(r, entry.ID, entry.Locale, query.FieldID)
	if err != nil {
		return failure(err)
	}
	return web.JSON(map[string]any{"sessions": sessions}).WithHeader("Cache-Control", "no-store")
}

func Heartbeat(r *web.Request) *web.Response {
	form, err := r.Validate[heartbeatForm]()
	if err != nil {
		return web.Fail(err)
	}
	session, err := authoringactions.HeartbeatCollabSession(r, accounts.Actor(r), form.SessionID, form.CursorPath)
	if err != nil {
		return failure(err)
	}
	return web.JSON(session).WithHeader("Cache-Control", "no-store")
}

func RevokeCollab(r *web.Request) *web.Response {
	form, err := r.Validate[revokeCollabForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := entries.Get(r, scope, r.PathValue("type"), r.PathValue("document"), ""); err != nil {
		return failure(err)
	}
	if err := authoringactions.RevokeCollabSession(r, scope, r.PathValue("document"), form.SessionID); err != nil {
		return failure(err)
	}
	return web.JSON(map[string]any{"revoked": true}).WithHeader("Cache-Control", "no-store")
}

func MergeCollab(r *web.Request) *web.Response {
	form, err := r.Validate[mergeCollabForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope, err := accounts.AccessScope(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := entries.Get(r, scope, r.PathValue("type"), r.PathValue("document"), ""); err != nil {
		return failure(err)
	}
	baseMap := map[string]string{}
	currMap := map[string]string{}
	incMap := map[string]string{}
	if json.Unmarshal([]byte(form.BaseJSON), &baseMap) != nil ||
		json.Unmarshal([]byte(form.CurrentJSON), &currMap) != nil ||
		json.Unmarshal([]byte(form.IncomingJSON), &incMap) != nil {
		return web.Invalid("baseJson", "Provide valid paragraph map JSON.")
	}
	res, err := authoringactions.SubmitCollabEdit(r, scope, accounts.Actor(r), r.PathValue("document"), form.SessionID, baseMap, currMap, incMap)
	if err != nil {
		return failure(err)
	}
	return web.JSON(res).WithHeader("Cache-Control", "no-store")
}

func failure(err error) *web.Response {
	if errors.Is(err, models.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, models.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	var ve *models.ValidationError
	if errors.As(err, &ve) {
		var invalid validation.Errors
		invalid.Add("form", ve.Message)
		for field, messages := range ve.Fields {
			for _, message := range messages {
				invalid.Add(field, message)
			}
		}
		return web.InvalidErrors(invalid)
	}
	return web.Fail(err)
}
