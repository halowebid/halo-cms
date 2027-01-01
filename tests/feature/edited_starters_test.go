package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestEditedStarterPrivateEntries(t *testing.T) {
	for _, key := range []string{"blog_post", "shop_product", "review", "faq", "event"} {
		t.Run(key, func(t *testing.T) {
			client := tests.New(t)
			var definition models.PostType
			client.Get(postTypesPath + "/create").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("starters", func(starters []starterProps) bool {
					for _, starter := range starters {
						if starter.Key == key {
							definition = starter.Definition
							return true
						}
					}
					return false
				}).Etc()
			})
			client.AssertDatabaseEmpty("post_types").AssertDatabaseEmpty("type_revisions")
			original := definition.Key
			definition.Key = "local_" + definition.Key
			definition.Fields[0].Label = "Local heading"
			for _, field := range definition.Fields {
				if field.Kind == "relation" && field.Constraints.TargetTypeKey == original {
					field.Constraints.TargetTypeKey = definition.Key
				}
			}
			definition.Fields = append(definition.Fields, models.Field{Key: "staff_note", Label: "Staff note", Kind: "text", Required: true})
			fields, err := json.Marshal(definition.Fields)
			if err != nil {
				t.Fatal(err)
			}
			client.Post(postTypesPath, url.Values{"starterKey": {key}, "label": {"Local " + definition.Label}, "plural": {"Local " + definition.Plural}, "key": {definition.Key}, "kind": {definition.Kind}, "fieldsJson": {string(fields)}}).AssertValid()
			types, err := posttypes.List(client.Context())
			if err != nil {
				t.Fatal(err)
			}
			var saved models.PostType
			linked := map[string]string{}
			for _, pt := range types {
				if pt.ActiveID != "" || pt.CandidateID == "" {
					t.Fatalf("expected inactive draft: %s", pt.Key)
				}
				if pt.Key == definition.Key {
					saved = pt
				} else {
					linked[pt.Key] = pt.CandidateID
				}
			}
			if saved.ID == "" || saved.Label != "Local "+definition.Label || saved.Plural != "Local "+definition.Plural || len(saved.Fields) != len(definition.Fields) {
				t.Fatal("saved starter does not match edits")
			}
			base := "/dashboard/content/" + saved.ID
			client.Get(base + "/create").AssertStatus(404)
			client.AssertDatabaseEmpty("documents")
			revisions, err := json.Marshal(linked)
			if err != nil {
				t.Fatal(err)
			}
			client.Post(postTypesPath+"/"+saved.ID+"/activations", url.Values{"candidateId": {saved.CandidateID}, "linkedRevisionsJson": {string(revisions)}}).AssertValid()
			client.Get(base+"/create").AssertOK().AssertProp("postType.fields.0.label", "Local heading")
			client.AssertDatabaseEmpty("documents")
			values := map[string]interface{}{}
			seen := map[string]bool{}
			for _, field := range saved.Fields {
				if field.ID == "" || seen[field.ID] {
					t.Fatal("missing or duplicate field ID")
				}
				seen[field.ID] = true
				if !field.Required {
					continue
				}
				switch field.Kind {
				case "text":
					values[field.ID] = "Private " + field.Key
				case "richtext":
					values[field.ID] = starterArticle("Private text")
				case "money":
					values[field.ID] = map[string]string{"amount": "10.00", "currency": "USD"}
				case "integer":
					values[field.ID] = 3
				case "datetime":
					values[field.ID] = map[string]string{"value": "2026-09-01T10:00", "timezone": "UTC"}
				default:
					t.Fatalf("missing input for %s", field.Key)
				}
			}
			raw, err := json.Marshal(values)
			if err != nil {
				t.Fatal(err)
			}
			var id string
			client.Post(base, url.Values{"schemaRevision": {saved.CandidateID}, "operationId": {"private-starter-" + key}, "changesJson": {string(raw)}, "clearJson": {"[]"}}).AssertValid().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entry", func(entry models.Entry) bool { id = entry.ID; return id != "" && entry.PublishedID == "" }).Etc()
			})
			note := saved.Fields[len(saved.Fields)-1]
			client.NewBrowser().Get(base+"/"+id+"/edit").AssertOK().AssertProp("entry.values."+note.ID, "Private staff_note")
			client.Get("/content/" + saved.Key + "/" + id).AssertStatus(404)
			client.Get("/api/v2/" + saved.Key).AssertStatus(403).AssertDontSee("Private staff_note")
			client.AssertDatabaseCount("documents", 1)
		})
	}
}
