package entries

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/db"
	"go.laravel.com/hash"
)

func passwordError(field models.Field, message string) error {
	return &models.ValidationError{Message: "Check the password field.", Fields: models.FieldErrors{field.Key: {message}}}
}

// Passwords belong to the document. Revisions and exports must not contain them.
func savePasswords(ctx context.Context, fields []models.Field, documentID string, changes map[string]json.RawMessage) error {
	for _, field := range fields {
		if field.Kind != "password" {
			continue
		}
		var value string
		if raw, ok := changes[field.ID]; ok && json.Unmarshal(raw, &value) != nil {
			return passwordError(field, "Enter a password.")
		}
		query := db.Table("document_passwords").WhereEq("document_id", documentID).WhereEq("field_id", field.ID)
		if strings.TrimSpace(value) == "" {
			if field.Required {
				exists, err := query.Exists(ctx)
				if err != nil {
					return err
				}
				if !exists {
					return passwordError(field, "Enter a password.")
				}
			}
			continue
		}
		if len(value) > 72 {
			return passwordError(field, "Use at most 72 bytes for the password.")
		}
		if msg := checkTextConstraints(field.Constraints, value); msg != "" {
			return passwordError(field, msg)
		}
		encoded, err := hash.Make(ctx, value)
		if err != nil {
			return err
		}
		id, err := nanoid.New()
		if err != nil {
			return err
		}
		if _, err := query.Delete(ctx); err != nil {
			return err
		}
		if err := db.Table("document_passwords").Insert(ctx, db.Values{"id": id, "document_id": documentID, "field_id": field.ID, "password_hash": encoded}); err != nil {
			return err
		}
	}
	return nil
}

func matchesFingerprint(stored, submitted string) bool {
	if strings.HasPrefix(stored, "$2") {
		return hash.Check(submitted, stored)
	}
	return stored == submitted
}
