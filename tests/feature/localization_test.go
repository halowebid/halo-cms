package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestFieldLevelLocalizationAndSharedFields(t *testing.T) {
	client := tests.New(t)
	fields := []models.Field{
		{Key: "code", Label: "Product code", Kind: "text", Required: true, Unique: true, Localized: false},
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	}
	fieldsJSON, _ := json.Marshal(fields)
	client.Post(postTypesPath, url.Values{
		"label":         {"Guide"},
		"plural":        {"Guides"},
		"key":           {"guides"},
		"kind":          {"collection"},
		"localesJson":   {`["en","fr"]`},
		"defaultLocale": {"en"},
		"fieldsJson":    {string(fieldsJSON)},
	}).AssertValid()

	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	workspace := "/dashboard/content/" + pt.ID
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	// Creating directly in non-default locale is rejected.
	frFirst, _ := json.Marshal(map[string]any{
		ids["code"]: "G-001", ids["title"]: "Bonjour", ids["slug"]: "bonjour",
	})
	client.From(workspace+"/create").Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"frCreateBlocked000001"}, "locale": {"fr"}, "changesJson": {string(frFirst)}, "clearJson": {"[]"},
	}).AssertInvalid("form")

	// Create default English entry.
	enPayload, _ := json.Marshal(map[string]any{
		ids["code"]: "G-001", ids["title"]: "Welcome", ids["slug"]: "welcome",
	})
	client.Post(workspace, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"enCreateGuide00000001"}, "locale": {"en"}, "changesJson": {string(enPayload)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.locale", "en").
		AssertProp("entry.availableLocales.0", "en")

	var doc models.Entry
	client.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { doc = value; return value.ID != "" }).Etc()
	})

	// Opening French view shows shared code from default locale and empty draftId.
	client.Get(workspace+"/"+doc.ID+"/edit?locale=fr").AssertOK().
		AssertProp("entry.locale", "fr").
		AssertProp("entry.draftId", "").
		AssertProp("entry.values."+ids["code"], "G-001").
		AssertPropMissing("entry.values." + ids["title"])

	// Attempting to edit shared field in French is rejected at that field.
	badSharedEdit, _ := json.Marshal(map[string]any{
		ids["code"]: "G-999", ids["title"]: "Bienvenue", ids["slug"]: "bienvenue",
	})
	client.From(workspace+"/"+doc.ID+"/edit?locale=fr").Patch(workspace+"/"+doc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {""}, "operationId": {"frSharedBlocked000001"}, "locale": {"fr"}, "changesJson": {string(badSharedEdit)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "code")

	// Creating French translation under the same document ID succeeds (even with same slug in fr scope!).
	frPayload, _ := json.Marshal(map[string]any{
		ids["title"]: "Bienvenue", ids["slug"]: "welcome",
	})
	client.Patch(workspace+"/"+doc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {""}, "operationId": {"frTranslateGuide00001"}, "locale": {"fr"}, "changesJson": {string(frPayload)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.id", doc.ID).
		AssertProp("entry.locale", "fr").
		AssertProp("entry.values."+ids["code"], "G-001").
		AssertProp("entry.values."+ids["title"], "Bienvenue").
		AssertProp("entry.values."+ids["slug"], "welcome")

	// Updating shared code in default locale propagates to French without altering French title.
	enSharedUpdate, _ := json.Marshal(map[string]any{ids["code"]: "G-002"})
	client.Patch(workspace+"/"+doc.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "operationId": {"enUpdateShared0000001"}, "locale": {"en"}, "changesJson": {string(enSharedUpdate)}, "clearJson": {"[]"},
	}).AssertValid()

	client.Get(workspace+"/"+doc.ID+"/edit?locale=fr").AssertOK().
		AssertProp("entry.values."+ids["code"], "G-002").
		AssertProp("entry.values."+ids["title"], "Bienvenue")

	// Schema compatibility blocks removing an active locale.
	client.From(postTypesPath+"/"+pt.ID+"/edit").Patch(postTypesPath+"/"+pt.ID, url.Values{
		"label": {"Guide"}, "plural": {"Guides"}, "key": {"guides"}, "kind": {"collection"},
		"localesJson": {`["en"]`}, "defaultLocale": {"en"},
		"candidateId": {pt.CandidateID}, "activeId": {pt.CandidateID}, "fieldsJson": {string(fieldsJSON)},
	}).AssertInvalid("form")
}
