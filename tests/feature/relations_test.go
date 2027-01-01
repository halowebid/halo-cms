package feature_test

import (
	"encoding/json"
	"errors"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/webtest"
)

func TestRelationFieldsAndInverseReferences(t *testing.T) {
	client := tests.New(t)

	// 1. Create and activate Authors post type.
	authorFields, _ := json.Marshal([]models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	client.Post(postTypesPath, url.Values{
		"label": {"Author"}, "plural": {"Authors"}, "key": {"authors"}, "kind": {"collection"}, "fieldsJson": {string(authorFields)},
	}).AssertValid()
	var authorType models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { authorType = value; return value.ID != "" }).Etc()
	})
	client.Post(postTypesPath+"/"+authorType.ID+"/activations", url.Values{
		"candidateId": {authorType.CandidateID}, "activeId": {""},
	}).AssertValid()

	authorWorkspace := "/dashboard/content/" + authorType.ID
	authorNameID := authorType.Fields[0].ID
	for i, name := range []string{"Ada Lovelace", "Grace Hopper"} {
		payload, _ := json.Marshal(map[string]any{authorNameID: name})
		client.Post(authorWorkspace, url.Values{
			"schemaRevision": {authorType.CandidateID},
			"operationId":    {"createAuthor00000000" + string(rune('1'+i))},
			"changesJson":    {string(payload)},
			"clearJson":      {"[]"},
		}).AssertValid()
	}
	var authors []models.Entry
	client.Get(authorWorkspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(value []models.Entry) bool { authors = value; return len(value) == 2 }).Etc()
	})
	ada, grace := authors[0], authors[1]
	if ada.Title != "Ada Lovelace" {
		ada, grace = authors[1], authors[0]
	}

	// 2. Create and activate Articles post type with single and many relations to authors.
	intPtr := func(v int) *int { return &v }
	articleFields, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "lead_author", Label: "Lead author", Kind: "relation", Required: true, Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one", InverseKey: "articles", InverseCardinality: "many"}},
		{Key: "co_authors", Label: "Co-authors", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "many", InverseKey: "contribution", InverseCardinality: "one", MaxItems: intPtr(2)}},
		{Key: "featured", Label: "Featured author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one", InverseKey: "feature", InverseCardinality: "one"}},
		{Key: "contributors", Label: "Contributors", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "many", InverseKey: "contributions", InverseCardinality: "many"}},
	})
	client.Post(postTypesPath, url.Values{
		"localesJson": {`["en","fr"]`}, "defaultLocale": {"en"},
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(articleFields)},
	}).AssertValid()
	var articleType models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types", func(list []models.PostType) bool {
			for _, item := range list {
				if item.Key == "articles" {
					articleType = item
					return true
				}
			}
			return false
		}).Etc()
	})
	client.Post(postTypesPath+"/"+articleType.ID+"/activations", url.Values{
		"candidateId": {articleType.CandidateID}, "activeId": {""},
	}).AssertValid()

	articleWorkspace := "/dashboard/content/" + articleType.ID
	aIDs := map[string]string{}
	for _, f := range articleType.Fields {
		aIDs[f.Key] = f.ID
	}

	// Create form exposes human-readable relation options.
	client.Get(articleWorkspace+"/create").AssertOK().
		AssertProp("relationOptions."+aIDs["lead_author"]+".0.title", "Ada Lovelace").
		AssertProp("relationOptions."+aIDs["lead_author"]+".1.title", "Grace Hopper")

	// Reject nonexistent target document ID.
	badTarget, _ := json.Marshal(map[string]any{
		aIDs["title"]:       "Ghost Link",
		aIDs["lead_author"]: "nonexistent-doc-id",
	})
	client.From(articleWorkspace+"/create").Post(articleWorkspace, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"badRelationTarget0001"}, "changesJson": {string(badTarget)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "lead_author")

	// Save valid article referencing Ada (lead) and [Grace, Ada] (ordered many).
	goodArticle, _ := json.Marshal(map[string]any{
		aIDs["title"]:       "Analytical Engines",
		aIDs["lead_author"]: ada.ID,
		aIDs["co_authors"]:  []string{grace.ID, ada.ID},
	})
	client.Post(articleWorkspace, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"goodRelationArticle01"}, "changesJson": {string(goodArticle)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+aIDs["lead_author"], ada.ID).
		AssertProp("entry.values."+aIDs["co_authors"]+".0", grace.ID).
		AssertProp("entry.values."+aIDs["co_authors"]+".1", ada.ID)

	client.AssertDatabaseCount("revision_references", 3)

	// Author edit screen shows inverse reference from the article.
	client.Get(authorWorkspace+"/"+ada.ID+"/edit").AssertOK().
		AssertProp("inverseReferences.0.title", "Analytical Engines").
		AssertProp("inverseReferences.0.typePlural", "Articles")
	client.Get(authorWorkspace+"/"+grace.ID+"/edit").AssertOK().
		AssertProp("inverseReferences.0.title", "Analytical Engines")

	client.From(articleWorkspace+"/create").Post(articleWorkspace, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"duplicateContribution"}, "changesJson": {string(goodArticle)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "co_authors")
	var sourceID string
	client.Get(articleWorkspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool { sourceID = value.ID; return sourceID != "" }).Etc()
	})
	scope := models.FullAccess("editor")
	change := entries.InverseUpdate{TargetDocumentID: grace.ID, SourceTypeID: articleType.ID, FieldID: aIDs["co_authors"], ExpectedIDs: []string{sourceID}}
	denied := models.AccessScope{Actor: "editor", CanManageContent: true, DeniedFields: map[string]bool{"articles.co_authors": true}}
	if err := entries.UpdateInverse(client.Context(), denied, change); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("denied field: %v", err)
	}
	hidden := models.AccessScope{Actor: "editor", CanManageContent: true, DeniedFields: map[string]bool{"authors.contribution": true}}
	options, err := entries.InverseOptions(client.Context(), hidden, "authors", grace.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range options {
		if option.Key == "contribution" {
			t.Fatal("denied inverse field was exposed")
		}
	}
	broken := change
	broken.SourceDocumentIDs = []string{"missing"}
	if err := entries.UpdateInverse(client.Context(), scope, broken); err == nil {
		t.Fatal("missing source accepted")
	}
	gracePath := authorWorkspace + "/" + grace.ID
	client.Get(gracePath+"/edit").AssertOK().AssertProp("inverseRelations.1.selectedIds.0", sourceID).AssertProp("inverseRelations.1.cardinality", "one").AssertProp("inverseRelations.1.sourceCardinality", "many")
	selection, err := json.Marshal(change.ExpectedIDs)
	if err != nil {
		t.Fatal(err)
	}
	client.From(gracePath+"/edit").Post(gracePath+"/inverse-relations", url.Values{
		"fieldId": {change.FieldID}, "sourceTypeId": {articleType.ID}, "expectedIdsJson": {string(selection)}, "sourceIdsJson": {"[]"},
	}).AssertValid().AssertRedirect(gracePath + "/edit")
	if err := entries.UpdateInverse(client.Context(), scope, change); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("stale inverse: %v", err)
	}
	client.Get(articleWorkspace+"/"+sourceID+"/edit").AssertOK().AssertProp("entry.values."+aIDs["co_authors"]+".0", ada.ID)
	change.ExpectedIDs = nil
	change.SourceDocumentIDs = []string{sourceID}
	if err := entries.UpdateInverse(client.Context(), scope, change); err != nil {
		t.Fatal(err)
	}
	client.Get(articleWorkspace+"/"+sourceID+"/edit").AssertOK().AssertProp("entry.values."+aIDs["co_authors"]+".1", grace.ID)

	for _, key := range []string{"featured", "contributors"} {
		change.FieldID = aIDs[key]
		if err := entries.UpdateInverse(client.Context(), scope, change); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
	client.Get(articleWorkspace+"/"+sourceID+"/edit?locale=fr").AssertOK().AssertProp("entry.values."+aIDs["featured"], grace.ID).AssertProp("entry.values."+aIDs["contributors"]+".0", grace.ID)
	second, err := json.Marshal(map[string]string{aIDs["title"]: "Second article", aIDs["lead_author"]: ada.ID, aIDs["featured"]: grace.ID})
	if err != nil {
		t.Fatal(err)
	}
	client.From(articleWorkspace+"/create").Post(articleWorkspace, url.Values{"schemaRevision": {articleType.CandidateID}, "operationId": {"exclusiveFeature"}, "changesJson": {string(second)}, "clearJson": {"[]"}}).AssertInvalid("form", "featured")
	authorID, err := json.Marshal(ada.ID)
	if err != nil {
		t.Fatal(err)
	}
	contributors, err := json.Marshal([]string{grace.ID})
	if err != nil {
		t.Fatal(err)
	}
	shared, err := json.Marshal(map[string]json.RawMessage{aIDs["title"]: json.RawMessage(`"Second article"`), aIDs["lead_author"]: authorID, aIDs["contributors"]: contributors})
	if err != nil {
		t.Fatal(err)
	}
	client.Post(articleWorkspace, url.Values{"schemaRevision": {articleType.CandidateID}, "operationId": {"sharedContribution"}, "changesJson": {string(shared)}, "clearJson": {"[]"}}).AssertValid()
	client.Get(gracePath + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("inverseRelations.3.selectedIds", func(ids []string) bool { return len(ids) == 2 }).Etc()
	})

	mixed, err := json.Marshal(map[string]any{
		aIDs["title"]: "Invalid operation", aIDs["lead_author"]: ada.ID,
		aIDs["contributors"]: map[string][]string{"set": {ada.ID}, "connect": {grace.ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.From(articleWorkspace+"/create").Post(articleWorkspace, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"invalid-relation-mixed"}, "changesJson": {string(mixed)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "contributors")

	invalidFields, err := json.Marshal([]models.Field{{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{
		TargetTypeKey: "authors", Cardinality: "one", InverseKey: "name", InverseCardinality: "many",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	client.From(postTypesPath+"/create").Post(postTypesPath, url.Values{
		"label": {"Invalid"}, "plural": {"Invalids"}, "key": {"invalids"}, "kind": {"collection"}, "fieldsJson": {string(invalidFields)},
	}).AssertInvalid("form")

	// Trashing Grace prevents new articles from selecting Grace.
	client.Post(authorWorkspace+"/"+grace.ID+"/trash", url.Values{
		"schemaRevision": {authorType.CandidateID}, "expectedDraft": {grace.DraftID}, "operationId": {"trashGrace00000000001"},
	}).AssertValid()
	trashedRef, _ := json.Marshal(map[string]any{
		aIDs["title"]:       "Trashed Target",
		aIDs["lead_author"]: grace.ID,
	})
	client.From(articleWorkspace+"/create").Post(articleWorkspace, url.Values{
		"schemaRevision": {articleType.CandidateID}, "operationId": {"trashedRelationRef001"}, "changesJson": {string(trashedRef)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "lead_author")
}
