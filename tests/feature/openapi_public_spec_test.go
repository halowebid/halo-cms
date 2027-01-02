package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestOpenAPIA17PublicSpecMatchesDeliveryAndPolicy(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Guide", "Guides", "guides", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "secret", Label: "Secret", Kind: "text"},
	})
	fieldIDs := map[string]string{}
	for _, field := range pt.Fields {
		fieldIDs[field.Key] = field.ID
	}
	values, err := json.Marshal(map[string]string{fieldIDs["title"]: "Public guide", fieldIDs["secret"]: "Private note"})
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"openapi-guide"},
		"changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()
	var documentID, draftID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { documentID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})
	auth.Post("/dashboard/content/"+pt.ID+"/"+documentID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {draftID}, "expectedPublished": {""},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + documentID + "/edit")

	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID: pt.ID, PublicRead: true, AllowedFields: []string{"title"}, PrivateFields: []string{"secret"}, APIVersion: 1,
	}); err != nil {
		t.Fatal(err)
	}
	client.Get("/api/openapi.json").AssertStatus(http.StatusUnauthorized)
	if _, err := delivery.SaveSettings(client.Context(), delivery.SettingsInput{
		OpenAPIPublic: true, MaxPageSize: 50, MaxDepth: 4, MaxQueryCost: 100,
	}); err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Authorization", "Bearer invalid").Get("/api/openapi.json").AssertStatus(http.StatusUnauthorized)
	response := client.Get("/api/openapi.json").AssertOK().AssertHeader("Cache-Control", "no-store")
	if response.Body != client.Get("/api/openapi.json").AssertOK().Body {
		t.Fatal("public specification changed without input changes")
	}
	offline, err := delivery.GenerateOpenAPI(client.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		OpenAPI    string                                `json:"openapi"`
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(response.Body), &spec); err != nil {
		t.Fatal(err)
	}
	var fromHTTP, fromOffline interface{}
	if err := json.Unmarshal([]byte(response.Body), &fromHTTP); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(offline, &fromOffline); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromHTTP, fromOffline) {
		t.Fatal("HTTP and offline public specifications differ")
	}
	if spec.OpenAPI != "3.1.0" {
		t.Fatalf("unexpected OpenAPI version: %q", spec.OpenAPI)
	}
	for path, operations := range spec.Paths {
		if strings.HasPrefix(path, "/dashboard/") || strings.HasPrefix(path, "/api/admin") {
			t.Errorf("public spec exposes administrative path %q", path)
		}
		for method := range operations {
			if method != "get" {
				t.Errorf("public spec exposes %s %s", method, path)
			}
		}
	}
	if _, ok := spec.Paths["/api/v2/guides"]["get"]; !ok {
		t.Fatal("missing guide list path")
	}
	if _, ok := spec.Paths["/api/v2/guides/{documentId}"]["get"]; !ok {
		t.Fatal("missing guide detail path")
	}
	properties := spec.Components.Schemas["GuidesDocument"].Properties
	if _, ok := properties["title"]; !ok {
		t.Fatalf("missing public title schema: schemas=%v properties=%v", spec.Components.Schemas, properties)
	}
	if _, ok := properties["secret"]; ok {
		t.Fatal("private field in public schema")
	}
	for _, field := range []string{"publishedAt", "firstPublishedAt"} {
		var schema struct {
			Type   string `json:"type"`
			Format string `json:"format"`
		}
		if err := json.Unmarshal(properties[field], &schema); err != nil {
			t.Fatalf("invalid %s schema: %v", field, err)
		}
		if schema.Type != "string" || schema.Format != "date-time" {
			t.Errorf("invalid %s schema: %+v", field, schema)
		}
	}
	var body struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	result := client.Get("/api/v2/guides/" + documentID).AssertOK()
	if err := json.Unmarshal([]byte(result.Body), &body); err != nil {
		t.Fatal(err)
	}
	if string(body.Data["title"]) != `"Public guide"` {
		t.Fatalf("unexpected public title: %s", body.Data["title"])
	}
	for _, field := range []string{"publishedAt", "firstPublishedAt"} {
		if _, ok := body.Data[field]; !ok {
			t.Errorf("delivery field %q missing from published document", field)
		}
	}
	for field := range body.Data {
		if _, ok := properties[field]; !ok {
			t.Errorf("delivery field %q missing from schema", field)
		}
	}
	if _, ok := body.Data["secret"]; ok {
		t.Fatal("private field in public response")
	}
	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID: pt.ID, PublicRead: false, AllowedFields: []string{"title"}, PrivateFields: []string{"secret"}, APIVersion: 1,
	}); err != nil {
		t.Fatal(err)
	}
	client.Get("/api/v2/guides/" + documentID).AssertStatus(http.StatusForbidden)
	if strings.Contains(client.Get("/api/openapi.json").AssertOK().Body, "/api/v2/guides") {
		t.Fatal("spec still exposes guide after public access was revoked")
	}
}
