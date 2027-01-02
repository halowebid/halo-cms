package feature_test

import (
	"encoding/json"
	"image/color"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestMarkdownFieldPublicationAndDelivery(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	minLength, maxLength := 5, 80
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "body", Label: "Body", Kind: "markdown", Required: true, Constraints: &models.Constraints{MinLength: &minLength, MaxLength: &maxLength, Pattern: `(?s)^# .+`}},
	})
	body := pt.Fields[0].ID
	workspace := "/dashboard/content/" + pt.ID
	auth.WithoutRedirects().Upload("/dashboard/media/assets", url.Values{"name": {"Portrait"}}, webtest.File{Field: "file", Name: "portrait.png", Content: tinyPNG(t, 3, 5, color.RGBA{A: 255})}).AssertStatus(303)
	auth.WithoutRedirects().Upload("/dashboard/media/assets", url.Values{"name": {"Guide"}}, webtest.File{Field: "file", Name: "guide.pdf", Content: []byte("%PDF-1.4\n%%EOF")}).AssertStatus(303)
	auth.Get(workspace + "/create").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("mediaAssets", func(assets []models.MediaAsset) bool {
			found := map[string]bool{}
			for _, asset := range assets {
				found[asset.Name] = asset.URL == "/dashboard/media/assets/"+asset.ID+"/file" && asset.IsImage == (asset.Name == "Portrait")
			}
			return found["Portrait"] && found["Guide"]
		}).Etc()
	})
	for i, value := range []json.RawMessage{[]byte(`"# x"`), []byte(`"no heading"`), []byte(`"# ` + strings.Repeat("x", 79) + `"`), []byte(`{"root":{}}`), []byte(`42`)} {
		payload, err := json.Marshal(map[string]json.RawMessage{body: value})
		if err != nil {
			t.Fatal(err)
		}
		auth.From(workspace+"/create").Post(workspace, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {"markdown-invalid-" + string(rune('a'+i))}, "changesJson": {string(payload)}, "clearJson": {"[]"},
		}).AssertInvalid("form", "body")
	}
	client.AssertDatabaseCount("documents", 0)

	const source = "# Heading\n\nA [link](https://example.com)."
	payload, err := json.Marshal(map[string]string{body: source})
	if err != nil {
		t.Fatal(err)
	}
	auth.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"markdown-valid"}, "changesJson": {string(payload)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").AssertProp("entry.values."+body, source)
	var docID, draftID string
	auth.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})
	auth.Get(workspace+"/"+docID+"/edit").AssertOK().AssertInertia("entries/edit").AssertProp("entry.values."+body, source)
	auth.Post(workspace+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {draftID}, "expectedPublished": {""},
	}).AssertRedirect(workspace + "/" + docID + "/edit")
	auth.Get(workspace+"/"+docID+"/edit").AssertOK().AssertInertia("entries/edit").AssertProp("entry.values."+body, source)
	auth.Post("/dashboard/integrations/delivery-policies", url.Values{
		"typeId": {pt.ID}, "publicRead": {"true"}, "allowedFieldsCsv": {"body"}, "apiVersion": {"1"},
	}).AssertRedirect("/dashboard/integrations")
	client.Get("/api/v2/articles/"+docID).AssertOK().AssertJSONPath("data.body", source)

	pt.Fields[0].Kind = "richtext"
	pt.Fields[0].Constraints = nil
	fields, err := json.Marshal(pt.Fields)
	if err != nil {
		t.Fatal(err)
	}
	designer := postTypesPath + "/" + pt.ID
	auth.From(designer+"/edit").Patch(designer, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"},
		"candidateId": {pt.CandidateID}, "activeId": {pt.CandidateID}, "fieldsJson": {string(fields)},
	}).AssertInvalid("form").AssertInvalidMessage("form", "Existing fields cannot be removed")
	auth.Get(workspace+"/"+docID+"/edit").AssertOK().AssertProp("entry.values."+body, source)
	client.Get("/api/v2/articles/"+docID).AssertOK().AssertJSONPath("data.body", source)
}
