package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

type starterProps struct {
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Definition  models.PostType `json:"definition"`
}

func TestPostTypeStarters(t *testing.T) {
	database := filepath.Join(t.TempDir(), "starters.sqlite")
	client := openSetupDatabase(t, setupToken, database)
	client.WithHeader("Origin", setupOrigin).Post("/setup/database", url.Values{"setup_token": {setupToken}}).AssertRedirect("/setup")
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"off"}, "site_name": {"Starter Studio"},
		"site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	var starters []starterProps
	client.Get(postTypesPath + "/create").AssertOK().AssertInertia("post-types/create").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("starters", func(value []starterProps) bool { starters = value; return len(value) == 5 }).Etc()
	})
	client.AssertDatabaseCount("post_types", 0)
	wantKeys := []string{"blog_post", "shop_product", "review", "faq", "event"}
	byKey := map[string]starterProps{}
	for i, want := range wantKeys {
		if starters[i].Key != want {
			t.Fatalf("starter %d key = %q, want %q", i, starters[i].Key, want)
		}
		byKey[want] = starters[i]
	}
	for _, starter := range starters {
		if starter.Name == "" || starter.Description == "" || starter.Definition.Kind != "collection" {
			t.Fatalf("invalid starter: %+v", starter)
		}
		seo := map[string]bool{"seo_title": false, "seo_description": false}
		var related, rich bool
		for _, field := range starter.Definition.Fields {
			if _, ok := seo[field.Key]; ok {
				seo[field.Key] = field.Kind == "text" && field.Tab == "SEO" && !field.Required
			}
			if field.Kind == "textarea" {
				t.Fatalf("%s: %s must use rich text", starter.Key, field.Key)
			}
			if field.Kind == "richtext" && field.Constraints != nil && field.Constraints.EditorPreset == "article" {
				rich = true
			}
			if field.ID != "" {
				t.Fatal("starter field contains a persisted ID")
			}
			if field.Kind == "relation" && !field.Required && field.Constraints != nil && field.Constraints.TargetTypeKey == starter.Definition.Key && field.Constraints.Cardinality == "many" && field.Constraints.InverseCardinality == "many" && field.Constraints.InverseKey != "" {
				related = true
			}
		}
		if !seo["seo_title"] || !seo["seo_description"] {
			t.Fatalf("%s: missing optional SEO inputs", starter.Key)
		}
		if !rich {
			t.Fatalf("starter %s has no rich text editor", starter.Key)
		}
		if !related {
			t.Fatalf("starter %s has no optional self-relation", starter.Key)
		}
	}
	for starterKey, expected := range map[string]map[string]string{
		"blog_post":    {"published_at": "datetime", "related_posts": "relation"},
		"shop_product": {"price": "money", "product_url": "url", "related_products": "relation"},
		"review":       {"rating": "integer", "reviewed_at": "date", "related_reviews": "relation"},
		"faq":          {"reference_url": "url", "related_questions": "relation"},
		"event":        {"starts_at": "datetime", "ends_at": "datetime", "capacity": "integer", "related_events": "relation"},
	} {
		for _, field := range byKey[starterKey].Definition.Fields {
			if kind, ok := expected[field.Key]; ok && field.Kind == kind {
				delete(expected, field.Key)
			}
		}
		if len(expected) != 0 {
			t.Fatalf("starter %s missing typed fields: %v", starterKey, expected)
		}
	}
	blog := byKey["blog_post"].Definition
	blogFields := blog.Fields[:0]
	for _, field := range blog.Fields {
		if field.Kind != "relation" || field.Constraints.TargetTypeKey == blog.Key {
			blogFields = append(blogFields, field)
		}
	}
	blog.Fields = blogFields
	if len(blog.Fields) < 4 || blog.Fields[0].Key != "title" || blog.Fields[1].Key != "body" || blog.Fields[2].Key != "summary" || blog.Fields[2].Kind != "richtext" || !blog.Fields[0].Required || !blog.Fields[1].Required || blog.Fields[2].Required {
		t.Fatalf("invalid blog starter: %+v", blog.Fields)
	}
	faq := byKey["faq"].Definition
	faqFields := faq.Fields[:0]
	for _, field := range faq.Fields {
		if field.Kind != "relation" || field.Constraints.TargetTypeKey == faq.Key {
			faqFields = append(faqFields, field)
		}
	}
	faq.Fields = faqFields
	if len(faq.Fields) < 3 || faq.Fields[0].Key != "question" || faq.Fields[1].Key != "answer" || !faq.Fields[0].Required || !faq.Fields[1].Required {
		t.Fatalf("invalid FAQ starter: %+v", faq.Fields)
	}
	var saved []models.PostType
	for _, key := range []string{"news", "articles"} {
		blog.Label, blog.Plural, blog.Key = "News item", "News items", key
		for i := range blog.Fields {
			if blog.Fields[i].Kind == "relation" {
				blog.Fields[i].Constraints.TargetTypeKey = key
			}
		}
		blog.Fields[0].Label = "Headline"
		fields, err := json.Marshal(blog.Fields)
		if err != nil {
			t.Fatal(err)
		}
		form := url.Values{"label": {blog.Label}, "plural": {blog.Plural}, "key": {blog.Key}, "kind": {blog.Kind}, "fieldsJson": {string(fields)}}
		client.Post(postTypesPath, form).AssertValid().AssertInertia("post-types/edit")
		client.From(postTypesPath+"/create").Post(postTypesPath, form).AssertInvalid("form")
		client.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("types", func(value []models.PostType) bool { saved = value; return true }).Etc()
		})
	}
	if len(saved) != 2 || saved[0].ActiveID != "" || saved[1].ActiveID != "" || saved[0].Fields[0].ID == "" || saved[0].Fields[0].ID == saved[1].Fields[0].ID || saved[0].Fields[0].Label != "Headline" {
		t.Fatalf("invalid saved definitions: %+v", saved)
	}
	client.AssertDatabaseCount("post_types", 2)
	client.AssertDatabaseCount("documents", 0)
	client.Get("/news").AssertStatus(404)

	fields, err := json.Marshal(faq.Fields)
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{"label": {faq.Label}, "plural": {faq.Plural}, "key": {faq.Key}, "kind": {faq.Kind}, "fieldsJson": {string(fields)}}).AssertValid().AssertInertia("post-types/edit")
	var definitions []models.PostType
	client.Get(postTypesPath).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types", func(value []models.PostType) bool { definitions = value; return len(value) == 3 }).Etc()
	})
	var savedFAQ models.PostType
	for _, definition := range definitions {
		if definition.Key == faq.Key {
			savedFAQ = definition
		}
	}
	if savedFAQ.ID == "" || len(savedFAQ.Fields) != len(faq.Fields) {
		t.Fatalf("missing FAQ: %+v", savedFAQ)
	}
	workspace := "/dashboard/content/" + savedFAQ.ID
	client.Get(workspace + "/create").AssertStatus(404)
	client.Post(postTypesPath+"/"+savedFAQ.ID+"/activations", url.Values{"candidateId": {savedFAQ.CandidateID}, "activeId": {""}}).AssertValid().AssertRedirect(workspace)
	client.Get(workspace+"/create").AssertOK().AssertProp("postType.fields.0.label", "Question").AssertProp("postType.fields.1.label", "Answer")
	entry := url.Values{"schemaRevision": {savedFAQ.CandidateID}, "operationId": {"createFAQExample00001"}, "changesJson": {`{"` + savedFAQ.Fields[0].ID + `":42}`}, "clearJson": {"[]"}}
	client.From(workspace+"/create").Post(workspace, entry).AssertInvalid("form")
	client.AssertDatabaseCount("documents", 0)
	changes, err := json.Marshal(map[string]interface{}{savedFAQ.Fields[0].ID: "What is Halo?", savedFAQ.Fields[1].ID: starterArticle("A CMS.")})
	if err != nil {
		t.Fatal(err)
	}
	entry.Set("changesJson", string(changes))
	client.Post(workspace, entry).AssertValid().AssertInertia("entries/edit").AssertProp("entry.values."+savedFAQ.Fields[0].ID, "What is Halo?")
	client.Get(workspace+"?search=Halo").AssertOK().AssertProp("entries.0.title", "What is Halo?")
	client.AssertDatabaseCount("documents", 1)
	var draft models.Entry
	client.Get(workspace).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(value models.Entry) bool {
			draft = value
			return value.ID != "" && value.DraftID != ""
		}).Etc()
	})
	path := workspace + "/" + draft.ID
	entry.Set("expectedDraft", draft.DraftID)
	entry.Set("operationId", "updateFAQExample00001")
	changes, err = json.Marshal(map[string]entries.LexicalDocument{savedFAQ.Fields[1].ID: starterArticle("A publishing system.")})
	if err != nil {
		t.Fatal(err)
	}
	entry.Set("changesJson", string(changes))
	client.Patch(path, entry).AssertValid()

	updatedFields, err := json.Marshal(append(savedFAQ.Fields, models.Field{Key: "source", Label: "Source", Kind: "text"}))
	if err != nil {
		t.Fatal(err)
	}
	designer := postTypesPath + "/" + savedFAQ.ID
	client.Patch(designer, url.Values{
		"label": {faq.Label}, "plural": {faq.Plural}, "key": {faq.Key}, "kind": {faq.Kind},
		"candidateId": {savedFAQ.CandidateID}, "activeId": {savedFAQ.CandidateID}, "fieldsJson": {string(updatedFields)},
	}).AssertValid().AssertRedirect(designer + "/edit")
	var candidate string
	client.Get(designer + "/edit").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("postType.candidateId", func(value string) bool {
			candidate = value
			return value != "" && value != savedFAQ.CandidateID
		}).Etc()
	})
	client.Post(designer+"/activations", url.Values{"candidateId": {candidate}, "activeId": {savedFAQ.CandidateID}}).AssertValid().AssertRedirect(workspace)
	reopened := openSetupDatabase(t, setupToken, database)
	reopened.Get(path+"/edit").AssertOK().AssertProp("entry.id", draft.ID).
		AssertProp("postType.fields."+fmt.Sprint(len(savedFAQ.Fields))+".label", "Source").
		AssertProp("entry.values."+savedFAQ.Fields[0].ID, "What is Halo?").
		AssertProp("entry.values."+savedFAQ.Fields[1].ID+".root.children.0.children.0.text", "A publishing system.")
	reopened.AssertDatabaseCount("content_revisions", 2)
}

func TestPostTypeStarterAccess(t *testing.T) {
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
	client.Get(postTypesPath + "/create").AssertRedirect("/setup")
	const password = "sufficiently long password"
	client.Post("/setup", url.Values{"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"}, "password": {password}, "password_confirmation": {password}, "site_name": {"Studio CMS"}, "site_language": {"en"}, "site_timezone": {"UTC"}}).AssertRedirect("/setup/complete")
	client.Get(postTypesPath + "/create").AssertRedirect("/auth/login")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post("/dashboard/users", url.Values{"name": {"Member"}, "email": {"member@example.com"}, "password": {password}}).AssertRedirect("/dashboard/users")
	member := client.NewBrowser()
	member.Post("/auth/login", url.Values{"email": {"member@example.com"}, "password": {password}}).AssertRedirect("/dashboard")
	member.Get(postTypesPath + "/create").AssertStatus(403)
}

func TestStarterRevisionKeepsSavedDefinitions(t *testing.T) {
	client := tests.New(t)
	// Represent an older blog template with two fields and a different title label.
	prior := []models.Field{{Key: "title", Label: "Headline", Kind: "text", Required: true}, {Key: "body", Label: "Story", Kind: "richtext", Constraints: &models.Constraints{EditorPreset: "article"}, Required: true}}
	save := func(key string, fields []models.Field) {
		t.Helper()
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		client.Post(postTypesPath, url.Values{"starterKey": {"blog_post"}, "label": {"Article"}, "plural": {"Articles"}, "key": {key}, "kind": {"collection"}, "fieldsJson": {string(raw)}}).AssertValid()
	}
	save("archive_posts", prior)
	var original models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types", func(items []models.PostType) bool {
			if len(items) != 1 {
				return false
			}
			original = items[0]
			return len(original.Fields) == 2 && original.Fields[0].Label == "Headline"
		}).Etc()
	})
	var current models.PostType
	client.NewBrowser().Get(postTypesPath + "/create").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("starters", func(items []starterProps) bool {
			for _, item := range items {
				if item.Key == "blog_post" {
					current = item.Definition
					return len(current.Fields) > len(prior) && current.Fields[0].Label != "Headline"
				}
			}
			return false
		}).Etc()
	})
	save(current.Key, current.Fields)
	client.NewBrowser().Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types", func(items []models.PostType) bool {
			var unchanged, fresh bool
			for _, item := range items {
				switch item.Key {
				case original.Key:
					unchanged = reflect.DeepEqual(item, original)
				case current.Key:
					fresh = item.ID != original.ID && item.CandidateID != original.CandidateID && len(item.Fields) == len(current.Fields) && item.Fields[0].ID != original.Fields[0].ID
				}
			}
			return unchanged && fresh
		}).Etc()
	})
	client.AssertDatabaseEmpty("documents")
}

func starterArticle(text string) entries.LexicalDocument {
	return entries.LexicalDocument{Root: entries.LexicalNode{Type: "root", Children: []entries.LexicalNode{{Type: "paragraph", Children: []entries.LexicalNode{{Type: "text", Text: text}}}}}}
}

func TestShopProductReviewAndEventStarters(t *testing.T) {
	client := tests.New(t)
	var starters []starterProps
	client.Get(postTypesPath + "/create").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("starters", func(value []starterProps) bool { starters = value; return len(value) == 5 }).Etc()
	})
	starterByKey := map[string]models.PostType{}
	for _, s := range starters {
		starterByKey[s.Key] = s.Definition
	}
	saveAndActivate := func(def models.PostType) (models.PostType, map[string]string) {
		t.Helper()
		fields := def.Fields[:0]
		for _, field := range def.Fields {
			if field.Kind != "relation" || field.Constraints.TargetTypeKey == def.Key {
				fields = append(fields, field)
			}
		}
		def.Fields = fields
		fieldsJSON, err := json.Marshal(def.Fields)
		if err != nil {
			t.Fatal(err)
		}
		client.Post(postTypesPath, url.Values{
			"label": {def.Label}, "plural": {def.Plural}, "key": {def.Key}, "kind": {def.Kind}, "fieldsJson": {string(fieldsJSON)},
		}).AssertValid()
		var list []models.PostType
		client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("types", func(value []models.PostType) bool { list = value; return true }).Etc()
		})
		for _, item := range list {
			if item.Key == def.Key {
				client.Post(postTypesPath+"/"+item.ID+"/activations", url.Values{
					"candidateId": {item.CandidateID}, "activeId": {""},
				}).AssertValid()
				ids := map[string]string{}
				for _, f := range item.Fields {
					ids[f.Key] = f.ID
				}
				return item, ids
			}
		}
		t.Fatalf("saved starter %s not found", def.Key)
		return models.PostType{}, nil
	}

	reopen := func(base string, response *webtest.Response) *webtest.Response {
		t.Helper()
		var id string
		response.AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entry", func(entry models.Entry) bool { id = entry.ID; return id != "" && entry.PublishedID == "" }).Etc()
		})
		return client.NewBrowser().Get(base+"/"+id+"/edit").AssertOK().AssertInertia("entries/edit").AssertProp("entry.id", id)
	}

	blog, bIDs := saveAndActivate(starterByKey["blog_post"])
	bBase := "/dashboard/content/" + blog.ID
	badRelation, err := json.Marshal(map[string]interface{}{
		bIDs["title"]: "First post", bIDs["body"]: starterArticle("Body"), bIDs["related_posts"]: []string{"missing"},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.From(bBase+"/create").Post(bBase, url.Values{
		"schemaRevision": {blog.CandidateID}, "operationId": {"badBlogRelation00001"}, "changesJson": {string(badRelation)}, "clearJson": {"[]"},
	}).AssertInvalid("form", "related_posts")

	// B59: Shop product rejects invalid money and preserves valid price + leading-zero SKU.
	product, pIDs := saveAndActivate(starterByKey["shop_product"])
	pBase := "/dashboard/content/" + product.ID
	for _, amount := range []string{"-10.00", "1.001", "1e2", "1E-2", "1,299.00"} {
		badPrice, _ := json.Marshal(map[string]any{
			pIDs["name"]: "Lamp", pIDs["description"]: starterArticle("Warm desk lamp"),
			pIDs["price"]: map[string]string{"amount": amount, "currency": "USD"},
		})
		client.From(pBase+"/create").Post(pBase, url.Values{
			"schemaRevision": {product.CandidateID}, "operationId": {"badProductPrice000001"}, "changesJson": {string(badPrice)}, "clearJson": {"[]"},
		}).AssertInvalid("form", "price")
	}
	client.AssertDatabaseCount("content_revisions", 0)
	goodProduct, _ := json.Marshal(map[string]any{
		pIDs["name"]: "Lamp", pIDs["description"]: starterArticle("Warm desk lamp"),
		pIDs["price"]: map[string]string{"amount": "49.95", "currency": "USD"},
		pIDs["sku"]:   "00421",
	})
	productResponse := client.Post(pBase, url.Values{
		"schemaRevision": {product.CandidateID}, "operationId": {"goodProductCreate0001"}, "changesJson": {string(goodProduct)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+pIDs["price"]+".amount", "49.95").
		AssertProp("entry.values."+pIDs["sku"], "00421")
	reopen(pBase, productResponse).AssertProp("entry.values."+pIDs["price"]+".amount", "49.95").AssertProp("entry.values."+pIDs["price"]+".currency", "USD").AssertProp("entry.values."+pIDs["sku"], "00421")

	// B59: Review rejects rating outside 1..5 and preserves valid review.
	review, rIDs := saveAndActivate(starterByKey["review"])
	rBase := "/dashboard/content/" + review.ID
	for _, rating := range []int{0, 6} {
		badRating, _ := json.Marshal(map[string]any{
			rIDs["title"]: "Outside range", rIDs["reviewed_item_name"]: "Lamp",
			rIDs["reviewer_display_name"]: "Alex", rIDs["rating"]: rating, rIDs["review_text"]: starterArticle("Bright."),
		})
		client.From(rBase+"/create").Post(rBase, url.Values{
			"schemaRevision": {review.CandidateID}, "operationId": {"badReviewRating000001"}, "changesJson": {string(badRating)}, "clearJson": {"[]"},
		}).AssertInvalid("form", "rating")
	}
	client.AssertDatabaseCount("content_revisions", 1)
	goodReview, _ := json.Marshal(map[string]any{
		rIDs["title"]: "Solid lamp", rIDs["reviewed_item_name"]: "Lamp",
		rIDs["reviewer_display_name"]: "Alex", rIDs["rating"]: 5, rIDs["review_text"]: starterArticle("Bright and quiet."),
		rIDs["reviewed_item_url"]: "https://example.com/lamp",
	})
	reviewResponse := client.Post(rBase, url.Values{
		"schemaRevision": {review.CandidateID}, "operationId": {"goodReviewCreate00001"}, "changesJson": {string(goodReview)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+rIDs["rating"], 5).
		AssertProp("entry.values."+rIDs["reviewed_item_url"], "https://example.com/lamp")
	reopen(rBase, reviewResponse).AssertProp("entry.values."+rIDs["rating"], 5).AssertProp("entry.values."+rIDs["reviewed_item_url"], "https://example.com/lamp")

	// B59: Event rejects end before start and preserves valid timezone-aware times.
	event, eIDs := saveAndActivate(starterByKey["event"])
	eBase := "/dashboard/content/" + event.ID
	for _, end := range []map[string]string{
		{"value": "2026-08-15T17:00", "timezone": "UTC"},
		{"value": "2026-02-30T20:00", "timezone": "UTC"},
		{"value": "2026-08-15T20:00", "timezone": "Nowhere/Invalid"},
		{"value": "2026-08-15T20:00", "timezone": "Asia/Tokyo"},
	} {
		badEvent, _ := json.Marshal(map[string]any{
			eIDs["name"]: "Launch", eIDs["venue_name"]: "Main Hall",
			eIDs["starts_at"]: map[string]string{"value": "2026-08-15T18:00", "timezone": "UTC"},
			eIDs["ends_at"]:   end,
		})
		client.From(eBase+"/create").Post(eBase, url.Values{
			"schemaRevision": {event.CandidateID}, "operationId": {"badEventEndBefore0001"}, "changesJson": {string(badEvent)}, "clearJson": {"[]"},
		}).AssertInvalid("form", "ends_at")
	}
	client.AssertDatabaseCount("content_revisions", 2)
	goodEvent, _ := json.Marshal(map[string]any{
		eIDs["name"]: "Launch", eIDs["venue_name"]: "Main Hall",
		eIDs["starts_at"]: map[string]string{"value": "2026-08-15T18:00", "timezone": "America/New_York"},
		eIDs["ends_at"]:   map[string]string{"value": "2026-08-15T20:30", "timezone": "America/New_York"},
		eIDs["event_url"]: "https://example.com/launch",
	})
	eventResponse := client.Post(eBase, url.Values{
		"schemaRevision": {event.CandidateID}, "operationId": {"goodEventCreate000001"}, "changesJson": {string(goodEvent)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").
		AssertProp("entry.values."+eIDs["starts_at"]+".timezone", "America/New_York").
		AssertProp("entry.values."+eIDs["ends_at"]+".value", "2026-08-15T20:30")
	reopen(eBase, eventResponse).AssertProp("entry.values."+eIDs["starts_at"]+".timezone", "America/New_York").AssertProp("entry.values."+eIDs["ends_at"]+".value", "2026-08-15T20:30")

	client.AssertDatabaseCount("content_revisions", 3).AssertDatabaseEmpty("jobs")
	firstPost, err := json.Marshal(map[string]interface{}{bIDs["title"]: "First", bIDs["body"]: starterArticle("Body")})
	if err != nil {
		t.Fatal(err)
	}
	var first models.Entry
	client.Post(bBase, url.Values{
		"schemaRevision": {blog.CandidateID}, "operationId": {"firstBlogPost0000001"}, "changesJson": {string(firstPost)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(value models.Entry) bool { first = value; return value.ID != "" }).Etc()
	})
	secondPost, err := json.Marshal(map[string]interface{}{
		bIDs["title"]: "Second", bIDs["body"]: starterArticle("Body"), bIDs["related_posts"]: []string{first.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.Post(bBase, url.Values{
		"schemaRevision": {blog.CandidateID}, "operationId": {"secondBlogPost000001"}, "changesJson": {string(secondPost)}, "clearJson": {"[]"},
	}).AssertValid().AssertInertia("entries/edit").AssertProp("entry.values."+bIDs["related_posts"]+".0", first.ID)
}
