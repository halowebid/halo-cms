package authoring

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

const maxSyncedBlockDepth = 8

type syncedBlockRow struct {
	ID                string    `db:"id"`
	Name              string    `db:"name"`
	Locale            string    `db:"locale"`
	DraftPayload      string    `db:"draft_payload"`
	PublishedPayload  *string   `db:"published_payload"`
	DraftRevision     string    `db:"draft_revision"`
	PublishedRevision string    `db:"published_revision"`
	Creator           string    `db:"creator"`
	UpdatedAt         time.Time `db:"updated_at"`
}

type SyncedBlockInput struct {
	Name    string          `json:"name"`
	Locale  string          `json:"locale"`
	Payload json.RawMessage `json:"payload"`
}

func toSyncedBlock(row syncedBlockRow) models.SyncedBlock {
	var published json.RawMessage
	if row.PublishedPayload != nil && *row.PublishedPayload != "" {
		published = json.RawMessage(*row.PublishedPayload)
	}
	return models.SyncedBlock{
		ID:                row.ID,
		Name:              row.Name,
		Locale:            row.Locale,
		DraftPayload:      json.RawMessage(row.DraftPayload),
		PublishedPayload:  published,
		DraftRevision:     row.DraftRevision,
		PublishedRevision: row.PublishedRevision,
		Creator:           row.Creator,
		UpdatedAt:         row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func ListSyncedBlocks(ctx context.Context, scope models.AccessScope) ([]models.SyncedBlock, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return nil, models.ErrForbidden
	}
	rows, err := db.Table("editorial_synced_blocks").
		Select("id", "name", "locale", "draft_payload", "published_payload", "draft_revision", "published_revision", "creator", "updated_at").
		OrderBy("name").OrderBy("id").
		Get[syncedBlockRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.SyncedBlock, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSyncedBlock(r))
	}
	return out, nil
}

func GetSyncedBlock(ctx context.Context, scope models.AccessScope, blockID string) (models.SyncedBlock, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.SyncedBlock{}, models.ErrForbidden
	}
	row, err := db.Table("editorial_synced_blocks").
		Select("id", "name", "locale", "draft_payload", "published_payload", "draft_revision", "published_revision", "creator", "updated_at").
		WhereEq("id", blockID).
		First[syncedBlockRow](ctx)
	if db.IsNotFound(err) {
		return models.SyncedBlock{}, models.ErrNotFound
	}
	if err != nil {
		return models.SyncedBlock{}, err
	}
	return toSyncedBlock(row), nil
}

func CreateSyncedBlock(ctx context.Context, scope models.AccessScope, input SyncedBlockInput) (models.SyncedBlock, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.SyncedBlock{}, models.ErrForbidden
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 120 {
		return models.SyncedBlock{}, &models.ValidationError{
			Message: "Synced block name is required.",
			Fields:  map[string][]string{"name": {"Enter a name up to 120 characters."}},
		}
	}
	if err := entries.ValidateLexicalDocument("page", input.Payload); err != nil {
		return models.SyncedBlock{}, err
	}
	id, err := nanoid.New()
	if err != nil {
		return models.SyncedBlock{}, err
	}
	revID, err := nanoid.New()
	if err != nil {
		return models.SyncedBlock{}, err
	}
	if err := checkSyncedBlockCycles(ctx, id, input.Payload, map[string]bool{id: true}, 0); err != nil {
		return models.SyncedBlock{}, err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("editorial_synced_blocks").Insert(ctx, db.Values{
		"id":                 id,
		"name":               name,
		"locale":             strings.TrimSpace(input.Locale),
		"draft_payload":      string(input.Payload),
		"published_payload":  nil,
		"draft_revision":     revID,
		"published_revision": "",
		"creator":            scope.Actor,
		"created_at":         now,
		"updated_at":         now,
	}); err != nil {
		return models.SyncedBlock{}, err
	}
	return GetSyncedBlock(ctx, scope, id)
}

// UpdateSyncedBlock updates only the draft revision; published parents stay pinned until republished.
func UpdateSyncedBlock(ctx context.Context, scope models.AccessScope, blockID string, input SyncedBlockInput) (models.SyncedBlock, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return models.SyncedBlock{}, models.ErrForbidden
	}
	existing, err := GetSyncedBlock(ctx, scope, blockID)
	if err != nil {
		return models.SyncedBlock{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = existing.Name
	}
	if len(name) > 120 {
		return models.SyncedBlock{}, &models.ValidationError{
			Message: "Synced block name is too long.",
			Fields:  map[string][]string{"name": {"Enter a name up to 120 characters."}},
		}
	}
	payload := input.Payload
	if len(payload) == 0 {
		payload = existing.DraftPayload
	}
	if err := entries.ValidateLexicalDocument("page", payload); err != nil {
		return models.SyncedBlock{}, err
	}
	if err := checkSyncedBlockCycles(ctx, blockID, payload, map[string]bool{blockID: true}, 0); err != nil {
		return models.SyncedBlock{}, err
	}
	revID, err := nanoid.New()
	if err != nil {
		return models.SyncedBlock{}, err
	}
	now := date.Now(ctx).UTC()
	if _, err := db.Table("editorial_synced_blocks").WhereEq("id", blockID).Update(ctx, db.Values{
		"name":           name,
		"draft_payload":  string(payload),
		"draft_revision": revID,
		"updated_at":     now,
	}); err != nil {
		return models.SyncedBlock{}, err
	}
	return GetSyncedBlock(ctx, scope, blockID)
}

func PublishSyncedBlock(ctx context.Context, scope models.AccessScope, blockID string) (models.SyncedBlock, error) {
	if !scope.CanPublishContent && !scope.FullAdmin {
		return models.SyncedBlock{}, models.ErrForbidden
	}
	block, err := GetSyncedBlock(ctx, scope, blockID)
	if err != nil {
		return models.SyncedBlock{}, err
	}
	if err := entries.ValidateLexicalDocument("page", block.DraftPayload); err != nil {
		return models.SyncedBlock{}, err
	}
	if err := checkSyncedBlockCycles(ctx, blockID, block.DraftPayload, map[string]bool{blockID: true}, 0); err != nil {
		return models.SyncedBlock{}, err
	}
	now := date.Now(ctx).UTC()
	if _, err := db.Table("editorial_synced_blocks").WhereEq("id", blockID).Update(ctx, db.Values{
		"published_payload":  string(block.DraftPayload),
		"published_revision": block.DraftRevision,
		"updated_at":         now,
	}); err != nil {
		return models.SyncedBlock{}, err
	}
	return GetSyncedBlock(ctx, scope, blockID)
}

// ResolveSyncedBlock enforces access revocation and cycle detection on every resolution, even for pinned revisions.
func ResolveSyncedBlock(ctx context.Context, scope models.AccessScope, blockID, pinnedRevision string, forPublic bool, visited map[string]bool) (json.RawMessage, string, error) {
	if visited == nil {
		visited = map[string]bool{}
	}
	if visited[blockID] {
		return nil, "", &models.ValidationError{
			Message: "Synchronized block cycle detected.",
			Fields:  map[string][]string{"blockId": {fmt.Sprintf("Synchronized block %s creates a reference cycle.", blockID)}},
		}
	}
	if len(visited) >= maxSyncedBlockDepth {
		return nil, "", &models.ValidationError{
			Message: "Synchronized block nesting depth exceeded.",
			Fields:  map[string][]string{"blockId": {"Nested synchronized blocks exceed maximum expansion depth."}},
		}
	}
	if !forPublic && !scope.CanManageContent && !scope.FullAdmin {
		return nil, "", models.ErrForbidden
	}
	row, err := db.Table("editorial_synced_blocks").
		Select("id", "name", "locale", "draft_payload", "published_payload", "draft_revision", "published_revision", "creator", "updated_at").
		WhereEq("id", blockID).
		First[syncedBlockRow](ctx)
	if db.IsNotFound(err) {
		return nil, "", models.ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	var payload json.RawMessage
	var rev string
	if forPublic {
		if row.PublishedRevision == "" || row.PublishedPayload == nil || *row.PublishedPayload == "" {
			return nil, "", models.ErrNotFound
		}
		if pinnedRevision != "" && pinnedRevision != row.PublishedRevision {
			// A published parent remains pinned to its approved revision; mismatch signals stale pin unless explicitly updated.
			return json.RawMessage(*row.PublishedPayload), pinnedRevision, nil
		}
		payload = json.RawMessage(*row.PublishedPayload)
		rev = row.PublishedRevision
	} else {
		if pinnedRevision != "" && pinnedRevision == row.PublishedRevision && row.PublishedPayload != nil && *row.PublishedPayload != "" {
			payload = json.RawMessage(*row.PublishedPayload)
			rev = row.PublishedRevision
		} else {
			payload = json.RawMessage(row.DraftPayload)
			rev = row.DraftRevision
		}
	}
	nextVisited := make(map[string]bool, len(visited)+1)
	for k, v := range visited {
		nextVisited[k] = v
	}
	nextVisited[blockID] = true
	for _, nestedID := range entries.CollectSyncedBlockIDs(payload) {
		if _, _, err := ResolveSyncedBlock(ctx, scope, nestedID, "", forPublic, nextVisited); err != nil {
			return nil, "", err
		}
	}
	return payload, rev, nil
}

// DetachSyncedBlock returns an independent local Lexical copy with no remaining reference to the shared block.
func DetachSyncedBlock(ctx context.Context, scope models.AccessScope, blockID string, preferDraft bool) (json.RawMessage, error) {
	if !scope.CanManageContent && !scope.FullAdmin {
		return nil, models.ErrForbidden
	}
	payload, _, err := ResolveSyncedBlock(ctx, scope, blockID, "", !preferDraft, nil)
	if err != nil {
		return nil, err
	}
	var doc entries.LexicalDocument
	if err := json.Unmarshal(payload, &doc); err != nil {
		return nil, err
	}
	copied, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(copied), nil
}

func checkSyncedBlockCycles(ctx context.Context, currentID string, payload json.RawMessage, path map[string]bool, depth int) error {
	if depth >= maxSyncedBlockDepth {
		return &models.ValidationError{
			Message: "Synchronized block nesting exceeds maximum depth.",
			Fields:  map[string][]string{"payload": {"Reduce synchronized block nesting depth."}},
		}
	}
	for _, refID := range entries.CollectSyncedBlockIDs(payload) {
		if path[refID] {
			return &models.ValidationError{
				Message: "Synchronized block cycle detected.",
				Fields:  map[string][]string{"payload": {fmt.Sprintf("Synchronized block %s cannot reference %s in a cycle.", currentID, refID)}},
			}
		}
		row, err := db.Table("editorial_synced_blocks").
			Select("id", "draft_payload").
			WhereEq("id", refID).
			First[struct {
			ID           string `db:"id"`
			DraftPayload string `db:"draft_payload"`
		}](ctx)
		if db.IsNotFound(err) {
			return &models.ValidationError{
				Message: "Referenced synchronized block does not exist.",
				Fields:  map[string][]string{"payload": {fmt.Sprintf("Synchronized block %s was not found.", refID)}},
			}
		}
		if err != nil {
			return err
		}
		nextPath := make(map[string]bool, len(path)+1)
		for k, v := range path {
			nextPath[k] = v
		}
		nextPath[refID] = true
		if err := checkSyncedBlockCycles(ctx, refID, json.RawMessage(row.DraftPayload), nextPath, depth+1); err != nil {
			return err
		}
	}
	return nil
}
