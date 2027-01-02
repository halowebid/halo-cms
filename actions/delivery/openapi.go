package delivery

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
)

func GenerateOpenAPI(ctx context.Context, publicOnly bool) ([]byte, error) {
	allTypes, err := posttypes.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(allTypes, func(a, b models.PostType) int {
		if a.Key < b.Key {
			return -1
		}
		if a.Key > b.Key {
			return 1
		}
		return 0
	})

	paths := map[string]any{}
	schemas := map[string]any{
		"ErrorResponse": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"error": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"status":  map[string]any{"type": "integer"},
						"name":    map[string]any{"type": "string"},
						"message": map[string]any{"type": "string"},
						"details": map[string]any{"type": "object"},
					},
					"required": []string{"status", "name", "message"},
				},
			},
			"required": []string{"error"},
		},
		"PaginationMeta": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"page":      map[string]any{"type": "integer"},
				"pageSize":  map[string]any{"type": "integer"},
				"pageCount": map[string]any{"type": "integer"},
				"total":     map[string]any{"type": "integer"},
			},
		},
	}

	for _, pt := range allTypes {
		policy, hasPolicy, err := GetPolicy(ctx, pt.ID)
		if err != nil {
			return nil, err
		}
		if publicOnly && (!hasPolicy || !policy.PublicRead || len(policy.AllowedFields) == 0) {
			continue
		}
		fields := visibleFields(pt, policy, Caller{Anonymous: publicOnly})
		schemaName := posttypes.DeliveryTypeName(pt.Key) + "Document"
		schemas[schemaName] = buildOpenAPIDocumentSchema(pt, fields)

		basePath := "/api/v2/" + pt.Key
		if pt.Kind == "singleton" {
			paths[basePath] = map[string]any{
				"get": map[string]any{
					"operationId": "get_" + pt.Key,
					"summary":     "Read " + pt.Label,
					"responses": map[string]any{
						"200": map[string]any{
							"description": "OK",
							"content": map[string]any{
								"application/json": map[string]any{
									"schema": map[string]any{
										"type": "object",
										"properties": map[string]any{
											"data": map[string]any{"$ref": "#/components/schemas/" + schemaName},
										},
									},
								},
							},
						},
					},
				},
			}
			continue
		}

		paths[basePath] = map[string]any{
			"get": map[string]any{
				"operationId": "list_" + pt.Key,
				"summary":     "List " + pt.Plural,
				"responses": map[string]any{
					"200": map[string]any{
						"description": "OK",
						"content": map[string]any{
							"application/json": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"data": map[string]any{
											"type":  "array",
											"items": map[string]any{"$ref": "#/components/schemas/" + schemaName},
										},
										"meta": map[string]any{
											"type": "object",
											"properties": map[string]any{
												"pagination": map[string]any{"$ref": "#/components/schemas/PaginationMeta"},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		}
		paths[basePath+"/{documentId}"] = map[string]any{
			"get": map[string]any{
				"operationId": "get_" + pt.Key + "_by_id",
				"summary":     "Read " + pt.Label + " by documentId",
				"parameters": []map[string]any{{
					"name":     "documentId",
					"in":       "path",
					"required": true,
					"schema":   map[string]any{"type": "string"},
				}},
				"responses": map[string]any{
					"200": map[string]any{
						"description": "OK",
						"content": map[string]any{
							"application/json": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"data": map[string]any{"$ref": "#/components/schemas/" + schemaName},
									},
								},
							},
						},
					},
				},
			},
		}
	}

	spec := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   "Halo CMS Content Delivery API",
			"version": "2.0.0",
		},
		"paths": paths,
		"components": map[string]any{
			"schemas": schemas,
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{
					"type":   "http",
					"scheme": "bearer",
				},
			},
		},
	}
	// Go's encoding/json marshals map keys in sorted order, guaranteeing deterministic output.
	return json.MarshalIndent(spec, "", "  ")
}

func buildOpenAPIDocumentSchema(pt models.PostType, fields []models.Field) map[string]any {
	props := map[string]any{
		"documentId":       map[string]any{"type": "string"},
		"publishedAt":      map[string]any{"type": "string", "format": "date-time"},
		"firstPublishedAt": map[string]any{"type": "string", "format": "date-time"},
	}
	if len(pt.Locales) > 0 {
		props["locale"] = map[string]any{"type": "string"}
	}
	for _, f := range fields {
		props[f.Key] = openAPIFieldSchema(f)
	}
	return map[string]any{
		"type":       "object",
		"properties": props,
		"required":   []string{"documentId"},
	}
}

func openAPIFieldSchema(f models.Field) map[string]any {
	switch f.Kind {
	case "boolean":
		return map[string]any{"type": []string{"boolean", "null"}}
	case "float":
		return map[string]any{"type": []string{"number", "null"}, "format": "double"}
	case "integer":
		return map[string]any{"type": []string{"integer", "null"}}
	case "money":
		return map[string]any{
			"type": []string{"object", "null"},
			"properties": map[string]any{
				"amount":   map[string]any{"type": "string"},
				"currency": map[string]any{"type": "string"},
			},
		}
	case "datetime":
		return map[string]any{
			"type": []string{"object", "null"},
			"properties": map[string]any{
				"value":    map[string]any{"type": "string"},
				"timezone": map[string]any{"type": "string"},
			},
		}
	case "repeater", "flexible", "multiselect", "checkbox_group":
		return map[string]any{"type": []string{"array", "null"}}
	case "group", "json", "richtext", "map", "measurement":
		return map[string]any{"type": []string{"object", "null"}}
	default:
		return map[string]any{"type": []string{"string", "null"}}
	}
}
