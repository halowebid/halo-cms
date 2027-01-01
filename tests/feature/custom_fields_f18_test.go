package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestCustomFieldRegistrationAndNativeValidation(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	manifest := models.PluginManifest{ManifestVersion: 1, ID: "editor-tools", Name: "Editor tools", Version: "1.0.0", SDK: "^1.0.0", Contributes: models.PluginContributions{CustomFields: []models.PluginCustomField{{Key: "score", Label: "Review score", ValueType: "integer"}}}}
	if _, err := plugins.Register(ctx, manifest, "", admin.ID); err != nil {
		t.Fatal(err)
	}
	enable := func(enabled bool) {
		t.Helper()
		if _, err := plugins.SetEnabled(ctx, manifest.ID, enabled, false, false); err != nil {
			t.Fatal(err)
		}
	}
	definition := func(kind, key string) url.Values {
		return url.Values{"label": {"Review"}, "plural": {"Reviews"}, "key": {"reviews"}, "kind": {"collection"}, "fieldsJson": {fmt.Sprintf(`[{"key":"rating","label":"Rating","kind":%q,"customField":{"pluginId":"editor-tools","key":%q}}]`, kind, key)}}
	}
	auth.From(postTypesPath+"/create").Post(postTypesPath, definition("integer", "score")).AssertInvalid("form")
	enable(true)
	auth.Get(postTypesPath+"/create").AssertProp("customFields.0.key", "score").AssertProp("customFields.0.valueType", "integer")
	auth.From(postTypesPath+"/create").Post(postTypesPath, definition("integer", "unknown")).AssertInvalid("form")
	auth.From(postTypesPath+"/create").Post(postTypesPath, definition("text", "score")).AssertInvalid("form")
	auth.Post(postTypesPath, definition("integer", "score")).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(v models.PostType) bool { pt = v; return v.Key == "reviews" }).Etc()
	})
	if len(pt.Fields) != 1 {
		t.Fatal("missing registered field")
	}
	designer := postTypesPath + "/" + pt.ID
	activation := url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}
	enable(false)
	auth.From(designer+"/edit").Post(designer+"/activations", activation).AssertInvalid("form")
	enable(true)
	auth.Post(designer+"/activations", activation).AssertValid()
	auth.Get(designer+"/edit").AssertProp("postType.fields.0.customField.pluginId", manifest.ID).AssertProp("customFields.0.label", "Review score")
	unbind := definition("integer", "score")
	unbind.Set("candidateId", pt.CandidateID)
	unbind.Set("activeId", pt.CandidateID)
	unbind.Set("fieldsJson", fmt.Sprintf(`[{"id":%q,"key":"rating","label":"Rating","kind":"integer"}]`, pt.Fields[0].ID))
	auth.From(designer+"/edit").Patch(designer, unbind).AssertInvalidMessage("form", "An active custom field binding cannot change.")
	base := "/dashboard/content/" + pt.ID
	form := func(op, value string) url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {op}, "changesJson": {fmt.Sprintf(`{"%s":%s}`, pt.Fields[0].ID, value)}, "clearJson": {"[]"}}
	}
	auth.From(base+"/create").Post(base, form("custom-bad-score", `"five"`)).AssertInvalid("form", "rating")
	var id string
	auth.Post(base, form("custom-good-score", "5")).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.id", func(v string) bool { id = v; return id != "" }).Etc()
	})
	enable(false)
	auth.Get(base+"/"+id+"/edit").AssertProp("entry.values."+pt.Fields[0].ID, 5)
}
