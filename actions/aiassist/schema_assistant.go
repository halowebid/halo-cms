package aiassist

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	auditactions "github.com/halowebid/halo-cms/actions/audit"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var (
	providerMu     sync.RWMutex
	activeProvider Provider
)

// SetProvider registers (or clears with nil) the runtime AI provider used by HTTP handlers.
func SetProvider(p Provider) {
	providerMu.Lock()
	activeProvider = p
	providerMu.Unlock()
}

// ActiveProvider returns the currently registered runtime AI provider, or nil if unavailable.
func ActiveProvider() Provider {
	providerMu.RLock()
	p := activeProvider
	providerMu.RUnlock()
	return p
}

type schemaProposalRow struct {
	ID            string    `db:"id"`
	Prompt        string    `db:"prompt"`
	ProposalJSON  string    `db:"proposal_json"`
	Status        string    `db:"status"`
	CreatedTypeID string    `db:"created_type_id"`
	ErrorMessage  string    `db:"error_message"`
	Actor         string    `db:"actor"`
	ConfirmedBy   string    `db:"confirmed_by"`
	CreatedAt     time.Time `db:"created_at"`
	UpdatedAt     time.Time `db:"updated_at"`
}

func decodeSchemaProposal(r schemaProposalRow) models.PersistedSchemaProposal {
	var prop SchemaProposal
	_ = json.Unmarshal([]byte(r.ProposalJSON), &prop)
	if prop.Fields == nil {
		prop.Fields = []models.Field{}
	}
	return models.PersistedSchemaProposal{
		ID:            r.ID,
		Prompt:        r.Prompt,
		Label:         prop.Label,
		Plural:        prop.Plural,
		Key:           prop.Key,
		Kind:          prop.Kind,
		Fields:        prop.Fields,
		Status:        r.Status,
		CreatedTypeID: r.CreatedTypeID,
		ErrorMessage:  r.ErrorMessage,
		Actor:         r.Actor,
		ConfirmedBy:   r.ConfirmedBy,
		CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:     r.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func validateRelationTargets(ctx context.Context, selfKey string, fields []models.Field) error {
	existingTypes, err := posttypes.List(ctx)
	if err != nil {
		return err
	}
	known := map[string]bool{selfKey: true}
	for _, pt := range existingTypes {
		known[pt.Key] = true
	}
	var walk func(list []models.Field) error
	walk = func(list []models.Field) error {
		for _, f := range list {
			if f.Kind == "relation" {
				if f.Constraints == nil || !known[strings.TrimSpace(f.Constraints.TargetTypeKey)] {
					target := ""
					if f.Constraints != nil {
						target = f.Constraints.TargetTypeKey
					}
					return &models.ValidationError{
						Message: "Proposed relation targets an unknown post type: " + target,
						Fields:  map[string][]string{"fields": {"Relation target post type does not exist: " + target}},
					}
				}
			}
			if len(f.Fields) > 0 {
				if err := walk(f.Fields); err != nil {
					return err
				}
			}
			for _, l := range f.Layouts {
				if err := walk(l.Fields); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(fields)
}

// CreateSchemaProposal generates and validates a schema proposal without mutating any post_types.
// Explicit operator confirmation via ConfirmSchemaProposal is required before schema migration (X08).
func CreateSchemaProposal(ctx context.Context, provider Provider, scope models.AccessScope, prompt string) (models.PersistedSchemaProposal, error) {
	if !scope.CanDesignTypes && !scope.FullAdmin {
		return models.PersistedSchemaProposal{}, models.ErrForbidden
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || len(prompt) > 2000 {
		return models.PersistedSchemaProposal{}, &models.ValidationError{
			Message: "Describe the content type to propose (1-2000 characters).",
			Fields:  map[string][]string{"prompt": {"Enter a schema prompt between 1 and 2000 characters."}},
		}
	}
	proposal, err := ProposeSchema(ctx, provider, prompt)
	if err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	if err := validateRelationTargets(ctx, proposal.Key, proposal.Fields); err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	// Reject duplicate existing type key up front before creating a pending proposal.
	keyExists, err := db.Table("post_types").WhereEq("type_key", proposal.Key).Exists(ctx)
	if err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	if keyExists {
		return models.PersistedSchemaProposal{}, &models.ValidationError{
			Message: "Proposed post type key already exists.",
			Fields:  map[string][]string{"key": {"Type key is already in use: " + proposal.Key}},
		}
	}

	id, err := nanoid.New()
	if err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	rawJSON, err := json.Marshal(proposal)
	if err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("cms_schema_proposals").Insert(ctx, db.Values{
		"id":              id,
		"prompt":          prompt,
		"proposal_json":   string(rawJSON),
		"status":          models.SchemaProposalPending,
		"created_type_id": "",
		"error_message":   "",
		"actor":           scope.Actor,
		"confirmed_by":    "",
		"created_at":      now,
		"updated_at":      now,
	}); err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	return GetSchemaProposal(ctx, id)
}

func ListSchemaProposals(ctx context.Context) ([]models.PersistedSchemaProposal, error) {
	rows, err := db.Table("cms_schema_proposals").
		Select("id", "prompt", "proposal_json", "status", "created_type_id", "error_message", "actor", "confirmed_by", "created_at", "updated_at").
		OrderByDesc("created_at").OrderByDesc("id").
		Get[schemaProposalRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.PersistedSchemaProposal, 0, len(rows))
	for _, r := range rows {
		out = append(out, decodeSchemaProposal(r))
	}
	return out, nil
}

func GetSchemaProposal(ctx context.Context, id string) (models.PersistedSchemaProposal, error) {
	row, err := db.Table("cms_schema_proposals").
		Select("id", "prompt", "proposal_json", "status", "created_type_id", "error_message", "actor", "confirmed_by", "created_at", "updated_at").
		WhereEq("id", id).
		First[schemaProposalRow](ctx)
	if db.IsNotFound(err) {
		return models.PersistedSchemaProposal{}, models.ErrNotFound
	}
	if err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	return decodeSchemaProposal(row), nil
}

// CancelSchemaProposal marks a pending proposal cancelled without touching post_types (X08).
func CancelSchemaProposal(ctx context.Context, scope models.AccessScope, proposalID string) (models.PersistedSchemaProposal, error) {
	if !scope.CanDesignTypes && !scope.FullAdmin {
		return models.PersistedSchemaProposal{}, models.ErrForbidden
	}
	affected, err := db.Table("cms_schema_proposals").
		WhereEq("id", proposalID).
		WhereEq("status", models.SchemaProposalPending).
		Update(ctx, db.Values{
			"status":     models.SchemaProposalCancelled,
			"updated_at": date.Now(ctx).UTC(),
		})
	if err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	if affected == 0 {
		exists, existsErr := db.Table("cms_schema_proposals").WhereEq("id", proposalID).Exists(ctx)
		if existsErr != nil {
			return models.PersistedSchemaProposal{}, existsErr
		}
		if !exists {
			return models.PersistedSchemaProposal{}, models.ErrNotFound
		}
		return models.PersistedSchemaProposal{}, models.ErrConflict
	}
	return GetSchemaProposal(ctx, proposalID)
}

// ConfirmSchemaProposal applies a pending proposal through the ordinary post-type builder
// only after explicit operator confirmation, atomically guarding against double-confirm (X08).
func ConfirmSchemaProposal(ctx context.Context, scope models.AccessScope, proposalID string) (models.PersistedSchemaProposal, error) {
	if !scope.CanDesignTypes && !scope.FullAdmin {
		return models.PersistedSchemaProposal{}, models.ErrForbidden
	}
	prop, err := GetSchemaProposal(ctx, proposalID)
	if err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	if prop.Status != models.SchemaProposalPending {
		return models.PersistedSchemaProposal{}, models.ErrConflict
	}

	// Atomically claim the pending proposal before invoking the builder to prevent races.
	claimed, err := db.Table("cms_schema_proposals").
		WhereEq("id", proposalID).
		WhereEq("status", models.SchemaProposalPending).
		Update(ctx, db.Values{
			"status":       models.SchemaProposalConfirmed,
			"confirmed_by": scope.Actor,
			"updated_at":   date.Now(ctx).UTC(),
		})
	if err != nil {
		return models.PersistedSchemaProposal{}, err
	}
	if claimed == 0 {
		return models.PersistedSchemaProposal{}, models.ErrConflict
	}

	createdTypeID, saveErr := posttypes.Save(ctx, scope.Actor, "", models.PostType{
		Label:  prop.Label,
		Plural: prop.Plural,
		Key:    prop.Key,
		Kind:   prop.Kind,
		Fields: prop.Fields,
	}, "")
	if saveErr != nil {
		// Revert status to failed without leaving any partial post type!
		_, _ = db.Table("cms_schema_proposals").WhereEq("id", proposalID).Update(ctx, db.Values{
			"status":        models.SchemaProposalFailed,
			"error_message": saveErr.Error(),
			"updated_at":    date.Now(ctx).UTC(),
		})
		return models.PersistedSchemaProposal{}, saveErr
	}

	if _, err := db.Table("cms_schema_proposals").WhereEq("id", proposalID).Update(ctx, db.Values{
		"created_type_id": createdTypeID,
		"updated_at":      date.Now(ctx).UTC(),
	}); err != nil {
		return models.PersistedSchemaProposal{}, err
	}

	if strings.TrimSpace(scope.Actor) != "" {
		_, _ = auditactions.Record(ctx, "ai.schema_proposal.confirmed", scope.Actor, "post_type", createdTypeID, map[string]any{
			"proposalId": proposalID,
			"typeKey":    prop.Key,
		})
	}
	return GetSchemaProposal(ctx, proposalID)
}
