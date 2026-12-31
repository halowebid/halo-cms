package delivery

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var aliasKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type policyRow struct {
	TypeID            string    `db:"type_id"`
	PublicRead        bool      `db:"public_read"`
	AllowedFieldsJSON string    `db:"allowed_fields_json"`
	PrivateFieldsJSON string    `db:"private_fields_json"`
	APIVersion        int       `db:"api_version"`
	KeyAliasesJSON    string    `db:"key_aliases_json"`
	GraphQLEnabled    bool      `db:"graphql_enabled"`
	UpdatedAt         time.Time `db:"updated_at"`
}

type settingsRow struct {
	ID               string    `db:"id"`
	GraphQLEnabled   bool      `db:"graphql_enabled"`
	OpenAPIPublic    bool      `db:"openapi_public"`
	RecordAPIHistory bool      `db:"record_api_history"`
	MaxPageSize      int       `db:"max_page_size"`
	MaxDepth         int       `db:"max_depth"`
	MaxQueryCost     int       `db:"max_query_cost"`
	UpdatedAt        time.Time `db:"updated_at"`
}

type PolicyInput struct {
	TypeID         string            `json:"typeId"`
	PublicRead     bool              `json:"publicRead"`
	AllowedFields  []string          `json:"allowedFields"`
	PrivateFields  []string          `json:"privateFields"`
	APIVersion     int               `json:"apiVersion"`
	KeyAliases     map[string]string `json:"keyAliases"`
	GraphQLEnabled bool              `json:"graphqlEnabled"`
}

type SettingsInput struct {
	GraphQLEnabled   bool  `json:"graphqlEnabled"`
	OpenAPIPublic    bool  `json:"openapiPublic"`
	RecordAPIHistory *bool `json:"recordApiHistory,omitempty"`
	MaxPageSize      int   `json:"maxPageSize"`
	MaxDepth         int   `json:"maxDepth"`
	MaxQueryCost     int   `json:"maxQueryCost"`
}

const deliverySettingsID = "default"

func GetSettings(ctx context.Context) (models.DeliverySettings, error) {
	row, err := db.Table("cms_delivery_settings").
		Select("id", "graphql_enabled", "openapi_public", "record_api_history", "max_page_size", "max_depth", "max_query_cost", "updated_at").
		WhereEq("id", deliverySettingsID).
		First[settingsRow](ctx)
	if db.IsNotFound(err) {
		return models.DeliverySettings{
			GraphQLEnabled:   false,
			OpenAPIPublic:    false,
			RecordAPIHistory: true,
			MaxPageSize:      100,
			MaxDepth:         4,
			MaxQueryCost:     100,
		}, nil
	}
	if err != nil {
		return models.DeliverySettings{}, err
	}
	return models.DeliverySettings{
		GraphQLEnabled:   row.GraphQLEnabled,
		OpenAPIPublic:    row.OpenAPIPublic,
		RecordAPIHistory: row.RecordAPIHistory,
		MaxPageSize:      clampInt(row.MaxPageSize, 1, 250, 100),
		MaxDepth:         clampInt(row.MaxDepth, 1, 8, 4),
		MaxQueryCost:     clampInt(row.MaxQueryCost, 10, 500, 100),
		UpdatedAt:        row.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func SaveSettings(ctx context.Context, input SettingsInput) (models.DeliverySettings, error) {
	if input.MaxPageSize < 1 || input.MaxPageSize > 250 {
		return models.DeliverySettings{}, &models.ValidationError{
			Message: "Max page size must be between 1 and 250.",
			Fields:  map[string][]string{"maxPageSize": {"Enter a value between 1 and 250."}},
		}
	}
	if input.MaxDepth < 1 || input.MaxDepth > 8 {
		return models.DeliverySettings{}, &models.ValidationError{
			Message: "Max query depth must be between 1 and 8.",
			Fields:  map[string][]string{"maxDepth": {"Enter a value between 1 and 8."}},
		}
	}
	if input.MaxQueryCost < 10 || input.MaxQueryCost > 500 {
		return models.DeliverySettings{}, &models.ValidationError{
			Message: "Max query cost must be between 10 and 500.",
			Fields:  map[string][]string{"maxQueryCost": {"Enter a value between 10 and 500."}},
		}
	}
	now := date.Now(ctx).UTC()
	current, err := GetSettings(ctx)
	if err != nil {
		return models.DeliverySettings{}, err
	}
	recordAPIHistory := current.RecordAPIHistory
	if input.RecordAPIHistory != nil {
		recordAPIHistory = *input.RecordAPIHistory
	}
	exists, err := db.Table("cms_delivery_settings").WhereEq("id", deliverySettingsID).Exists(ctx)
	if err != nil {
		return models.DeliverySettings{}, err
	}
	if exists {
		if _, err := db.Table("cms_delivery_settings").WhereEq("id", deliverySettingsID).Update(ctx, db.Values{
			"graphql_enabled":    input.GraphQLEnabled,
			"openapi_public":     input.OpenAPIPublic,
			"record_api_history": recordAPIHistory,
			"max_page_size":      input.MaxPageSize,
			"max_depth":          input.MaxDepth,
			"max_query_cost":     input.MaxQueryCost,
			"updated_at":         now,
		}); err != nil {
			return models.DeliverySettings{}, err
		}
	} else {
		if err := db.Table("cms_delivery_settings").Insert(ctx, db.Values{
			"id":                 deliverySettingsID,
			"graphql_enabled":    input.GraphQLEnabled,
			"openapi_public":     input.OpenAPIPublic,
			"record_api_history": recordAPIHistory,
			"max_page_size":      input.MaxPageSize,
			"max_depth":          input.MaxDepth,
			"max_query_cost":     input.MaxQueryCost,
			"created_at":         now,
			"updated_at":         now,
		}); err != nil {
			return models.DeliverySettings{}, err
		}
	}
	return GetSettings(ctx)
}

func ListPolicies(ctx context.Context) ([]models.DeliveryPolicy, error) {
	rows, err := db.Table("cms_delivery_policies").
		Select("type_id", "public_read", "allowed_fields_json", "private_fields_json", "api_version", "key_aliases_json", "graphql_enabled", "updated_at").
		OrderBy("type_id").
		Get[policyRow](ctx)
	if err != nil {
		return nil, err
	}
	allTypes, err := posttypes.List(ctx)
	if err != nil {
		return nil, err
	}
	keyByID := make(map[string]string, len(allTypes))
	for _, pt := range allTypes {
		keyByID[pt.ID] = pt.Key
	}
	out := make([]models.DeliveryPolicy, 0, len(rows))
	for _, r := range rows {
		out = append(out, decodePolicyRow(r, keyByID[r.TypeID]))
	}
	return out, nil
}

func GetPolicy(ctx context.Context, typeID string) (models.DeliveryPolicy, bool, error) {
	row, err := db.Table("cms_delivery_policies").
		Select("type_id", "public_read", "allowed_fields_json", "private_fields_json", "api_version", "key_aliases_json", "graphql_enabled", "updated_at").
		WhereEq("type_id", typeID).
		First[policyRow](ctx)
	if db.IsNotFound(err) {
		return models.DeliveryPolicy{
			TypeID:        typeID,
			PublicRead:    false,
			AllowedFields: []string{},
			PrivateFields: []string{},
			APIVersion:    1,
			KeyAliases:    map[string]string{},
		}, false, nil
	}
	if err != nil {
		return models.DeliveryPolicy{}, false, err
	}
	return decodePolicyRow(row, ""), true, nil
}

func SavePolicy(ctx context.Context, input PolicyInput) (models.DeliveryPolicy, error) {
	pt, err := posttypes.Get(ctx, input.TypeID, true)
	if err != nil {
		return models.DeliveryPolicy{}, err
	}
	validKeys := make(map[string]bool, len(pt.Fields))
	for _, f := range pt.Fields {
		validKeys[f.Key] = true
	}
	cleanAllowed := make([]string, 0, len(input.AllowedFields))
	for _, k := range input.AllowedFields {
		k = strings.TrimSpace(k)
		if k != "" && validKeys[k] && !slices.Contains(cleanAllowed, k) {
			cleanAllowed = append(cleanAllowed, k)
		}
	}
	cleanPrivate := make([]string, 0, len(input.PrivateFields))
	for _, k := range input.PrivateFields {
		k = strings.TrimSpace(k)
		if k != "" && validKeys[k] && !slices.Contains(cleanPrivate, k) {
			cleanPrivate = append(cleanPrivate, k)
		}
	}
	// Private fields always win over allowed fields.
	cleanAllowed = slices.DeleteFunc(cleanAllowed, func(k string) bool {
		return slices.Contains(cleanPrivate, k)
	})

	cleanAliases := map[string]string{}
	for oldKey, targetKey := range input.KeyAliases {
		oldKey = strings.TrimSpace(oldKey)
		targetKey = strings.TrimSpace(targetKey)
		if oldKey == "" || targetKey == "" || oldKey == targetKey {
			continue
		}
		_, duplicate := cleanAliases[oldKey]
		if !aliasKeyPattern.MatchString(oldKey) || duplicate || validKeys[oldKey] || !validKeys[targetKey] {
			return models.DeliveryPolicy{}, &models.ValidationError{
				Message: "Invalid public key alias.",
				Fields:  map[string][]string{"keyAliases": {"Map valid alias keys to existing fields on this type."}},
			}
		}
		cleanAliases[oldKey] = targetKey
	}

	apiVersion := input.APIVersion
	if apiVersion < 1 {
		apiVersion = 1
	}
	allowedJSON, _ := json.Marshal(cleanAllowed)
	privateJSON, _ := json.Marshal(cleanPrivate)
	aliasesJSON, _ := json.Marshal(cleanAliases)
	now := date.Now(ctx).UTC()

	exists, err := db.Table("cms_delivery_policies").WhereEq("type_id", pt.ID).Exists(ctx)
	if err != nil {
		return models.DeliveryPolicy{}, err
	}
	if exists {
		if _, err := db.Table("cms_delivery_policies").WhereEq("type_id", pt.ID).Update(ctx, db.Values{
			"public_read":         input.PublicRead,
			"allowed_fields_json": string(allowedJSON),
			"private_fields_json": string(privateJSON),
			"api_version":         apiVersion,
			"key_aliases_json":    string(aliasesJSON),
			"graphql_enabled":     input.GraphQLEnabled,
			"updated_at":          now,
		}); err != nil {
			return models.DeliveryPolicy{}, err
		}
	} else {
		if err := db.Table("cms_delivery_policies").Insert(ctx, db.Values{
			"type_id":             pt.ID,
			"public_read":         input.PublicRead,
			"allowed_fields_json": string(allowedJSON),
			"private_fields_json": string(privateJSON),
			"api_version":         apiVersion,
			"key_aliases_json":    string(aliasesJSON),
			"graphql_enabled":     input.GraphQLEnabled,
			"created_at":          now,
			"updated_at":          now,
		}); err != nil {
			return models.DeliveryPolicy{}, err
		}
	}

	return models.DeliveryPolicy{
		TypeID:         pt.ID,
		TypeKey:        pt.Key,
		PublicRead:     input.PublicRead,
		AllowedFields:  cleanAllowed,
		PrivateFields:  cleanPrivate,
		APIVersion:     apiVersion,
		KeyAliases:     cleanAliases,
		GraphQLEnabled: input.GraphQLEnabled,
		UpdatedAt:      now.Format(time.RFC3339),
	}, nil
}

func decodePolicyRow(r policyRow, typeKey string) models.DeliveryPolicy {
	var allowed, priv []string
	var aliases map[string]string
	_ = json.Unmarshal([]byte(r.AllowedFieldsJSON), &allowed)
	_ = json.Unmarshal([]byte(r.PrivateFieldsJSON), &priv)
	_ = json.Unmarshal([]byte(r.KeyAliasesJSON), &aliases)
	if allowed == nil {
		allowed = []string{}
	}
	if priv == nil {
		priv = []string{}
	}
	if aliases == nil {
		aliases = map[string]string{}
	}
	apiVersion := r.APIVersion
	if apiVersion < 1 {
		apiVersion = 1
	}
	return models.DeliveryPolicy{
		TypeID:         r.TypeID,
		TypeKey:        typeKey,
		PublicRead:     r.PublicRead,
		AllowedFields:  allowed,
		PrivateFields:  priv,
		APIVersion:     apiVersion,
		KeyAliases:     aliases,
		GraphQLEnabled: r.GraphQLEnabled,
		UpdatedAt:      r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func clampInt(val, minVal, maxVal, fallback int) int {
	if val == 0 {
		return fallback
	}
	if val < minVal {
		return minVal
	}
	if val > maxVal {
		return maxVal
	}
	return val
}
