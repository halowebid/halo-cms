package posttypes

import (
	"context"
	"encoding/json"

	"github.com/halowebid/halo-cms/models"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/db"
)

const projectionBatchSize = 64

type ProjectionBatch struct {
	TypeID   string
	SchemaID string
	Limit    int
}

// ProjectRevision stores only fields in this schema. Read permissions still apply at delivery.
func ProjectRevision(ctx context.Context, pt models.PostType, revisionID string, values map[string]json.RawMessage) error {
	projected := make(map[string]json.RawMessage, len(pt.Fields))
	for _, field := range pt.Fields {
		if raw, ok := values[field.ID]; ok {
			projected[field.ID] = raw
		}
	}
	payload, err := json.Marshal(projected)
	if err != nil {
		return err
	}
	id, err := gonanoid.New()
	if err != nil {
		return err
	}
	return db.Table("revision_projections").Insert(ctx, db.Values{"id": id, "schema_id": pt.ActiveID, "revision_id": revisionID, "payload": string(payload)})
}

// The missing revision IDs are the checkpoint. A new Nano ID can sort before the last batch.
func projectMissing(ctx context.Context, pt models.PostType, limit int) (int, error) {
	done := db.Table("revision_projections").Select("revision_id").WhereEq("schema_id", pt.ActiveID)
	rows, err := db.Table("content_revisions").
		Join("document_variants", "document_variants.id", "=", "content_revisions.variant_id").
		Join("documents", "documents.id", "=", "document_variants.document_id").
		WhereEq("documents.type_id", pt.ID).WhereNotIn("content_revisions.id", done).
		Select("content_revisions.id", "content_revisions.payload").OrderBy("content_revisions.id").Limit(limit).
		Get[struct {
		ID      string `db:"id"`
		Payload string `db:"payload"`
	}](ctx)
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		var values map[string]json.RawMessage
		if err := json.Unmarshal([]byte(row.Payload), &values); err != nil {
			return 0, err
		}
		if err := ProjectRevision(ctx, pt, row.ID, values); err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}

func BuildProjectionBatch(ctx context.Context, batch ProjectionBatch) (int, error) {
	if batch.Limit < 1 || batch.Limit > projectionBatchSize || batch.SchemaID == "" {
		return 0, invalid("Invalid projection batch.")
	}
	count := 0
	err := db.Transaction(ctx, func(ctx context.Context) error {
		row, err := db.Table("post_types").WhereEq("id", batch.TypeID).LockForUpdate().First[typeRow](ctx)
		if err != nil {
			return err
		}
		if batch.SchemaID != row.CandidateID && batch.SchemaID != row.ActiveID {
			return invalid("The definition changed. Reload and try again.")
		}
		pt, err := fromRow(ctx, row, batch.SchemaID == row.ActiveID)
		if err != nil {
			return err
		}
		pt.ActiveID = batch.SchemaID
		count, err = projectMissing(ctx, pt, batch.Limit)
		return err
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func prepareProjections(ctx context.Context, batch ProjectionBatch) error {
	for {
		n, err := BuildProjectionBatch(ctx, batch)
		if err != nil || n < batch.Limit {
			return err
		}
	}
}

// RebuildProjections regenerates disposable delivery data after a snapshot restore.
func RebuildProjections(ctx context.Context) error {
	types, err := ListActive(ctx)
	if err != nil {
		return err
	}
	for _, pt := range types {
		if _, err := db.Table("revision_projections").WhereEq("schema_id", pt.ActiveID).Delete(ctx); err != nil {
			return err
		}
		if err := prepareProjections(ctx, ProjectionBatch{TypeID: pt.ID, SchemaID: pt.ActiveID, Limit: projectionBatchSize}); err != nil {
			return err
		}
	}
	return nil
}
