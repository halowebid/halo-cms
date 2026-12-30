package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestPublishedRouteOwnership(t *testing.T) {
	client := tests.New(t)
	fields, err := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.Post(postTypesPath, url.Values{"label": {"Route"}, "plural": {"Routes"}, "key": {"routes_test"}, "kind": {"collection"}, "localesJson": {`["en","fr"]`}, "defaultLocale": {"en"}, "fieldsJson": {string(fields)}}).AssertValid()
	var pt models.PostType
	client.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("types.0", func(v models.PostType) bool { pt = v; return v.ID != "" }).Etc()
	})
	client.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{"candidateId": {pt.CandidateID}, "activeId": {""}}).AssertValid()
	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}
	workspace := "/dashboard/content/" + pt.ID
	create := func(slug string, n int) models.Entry {
		t.Helper()
		values, err := json.Marshal(map[string]string{ids["title"]: fmt.Sprintf("Entry %d", n), ids["slug"]: slug})
		if err != nil {
			t.Fatal(err)
		}
		client.Post(workspace, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {fmt.Sprintf("ownership-create-%020d", n)}, "locale": {"en"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
		var found models.Entry
		client.Get(workspace).AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
			p.Where("entries", func(v []models.Entry) bool {
				for _, entry := range v {
					if entry.Title == fmt.Sprintf("Entry %d", n) {
						found = entry
						return true
					}
				}
				return false
			}).Etc()
		})
		return found
	}
	publish := func(doc models.Entry, locale, published string) url.Values {
		return url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {doc.DraftID}, "expectedPublished": {published}, "locale": {locale}}
	}
	first := create("shared-route", 1)
	second := create("second-route", 2)
	setSlug := func(doc models.Entry, slug string) {
		t.Helper()
		values, err := json.Marshal(map[string]string{ids["title"]: doc.Title, ids["slug"]: slug})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Table("content_revisions").WhereEq("id", doc.DraftID).Update(client.Context(), db.Values{"payload": string(values)}); err != nil {
			t.Fatal(err)
		}
	}
	setSlug(second, "shared-route")
	client.Post(workspace+"/"+first.ID+"/publish", publish(first, "en", "")).AssertValid()
	client.From(workspace+"/"+second.ID+"/edit").Post(workspace+"/"+second.ID+"/publish", publish(second, "en", "")).AssertInvalid()
	got, err := entries.GetPublishedBySlug(client.Context(), "routes_test", "shared-route", "en")
	if err != nil || got.DocumentID != first.ID {
		t.Fatalf("published owner changed: %+v, %v", got, err)
	}
	now := time.Now().UTC()
	if err := db.Table("documents").Insert(client.Context(), db.Values{"id": "alias-target", "type_id": pt.ID, "slot": "alias-target", "title": "Alias", "status": "draft", "creator": "test", "created_at": now, "updated_at": now}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("document_variants").Insert(client.Context(), db.Values{"id": "alias-variant", "document_id": "alias-target", "locale": "en", "draft_id": "alias-revision", "published_id": "alias-revision", "shared_published_id": "", "version": 1}); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]string{ids["title"]: "Alias", ids["slug"]: "alias-owner"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("content_revisions").Insert(client.Context(), db.Values{"id": "alias-revision", "variant_id": "alias-variant", "schema_id": pt.CandidateID, "parent_id": "", "payload": string(payload), "origin": "create", "actor": "test", "created_at": now}); err != nil {
		t.Fatal(err)
	}
	alias := create("alias-target", 3)
	client.From(workspace+"/"+alias.ID+"/edit").Post(workspace+"/"+alias.ID+"/publish", publish(alias, "en", "")).AssertInvalid()
	other := create("other-route", 4)
	client.Post(workspace+"/"+other.ID+"/publish", publish(other, "en", "")).AssertValid()
	fr, err := json.Marshal(map[string]string{ids["title"]: "French", ids["slug"]: "shared-route"})
	if err != nil {
		t.Fatal(err)
	}
	client.Patch(workspace+"/"+other.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {""}, "operationId": {"ownership-french-00001"}, "locale": {"fr"}, "changesJson": {string(fr)}, "clearJson": {"[]"}}).AssertValid()
	var translation models.Entry
	client.Get(workspace + "/" + other.ID + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("entry", func(v models.Entry) bool { translation = v; return v.DraftID != "" }).Etc()
	})
	client.Post(workspace+"/"+other.ID+"/publish", publish(translation, "fr", "")).AssertValid()
	got, err = entries.GetPublishedBySlug(client.Context(), "routes_test", "shared-route", "fr")
	if err != nil || got.DocumentID != other.ID {
		t.Fatalf("wrong localized owner: %+v, %v", got, err)
	}
	firstFR, err := json.Marshal(map[string]string{ids["title"]: "First French", ids["slug"]: "first-french"})
	if err != nil {
		t.Fatal(err)
	}
	client.Patch(workspace+"/"+first.ID, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {""}, "operationId": {"ownership-french-00002"}, "locale": {"fr"}, "changesJson": {string(firstFR)}, "clearJson": {"[]"}}).AssertValid()
	var firstTranslation models.Entry
	client.Get(workspace + "/" + first.ID + "/edit?locale=fr").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("entry", func(v models.Entry) bool { firstTranslation = v; return v.DraftID != "" }).Etc()
	})
	setSlug(firstTranslation, "shared-route")
	client.From(workspace+"/"+first.ID+"/edit?locale=fr").Post(workspace+"/"+first.ID+"/publish", publish(firstTranslation, "fr", "")).AssertInvalid()
	late := create("late-route", 5)
	setSlug(late, "shared-route")
	for i := 0; i < 201; i++ {
		id := fmt.Sprintf("filler-%03d", i)
		now := time.Now().UTC().Add(time.Hour)
		if err := db.Table("documents").Insert(client.Context(), db.Values{"id": id, "type_id": pt.ID, "slot": id, "title": id, "status": "draft", "creator": "test", "created_at": now, "updated_at": now}); err != nil {
			t.Fatal(err)
		}
	}
	got, err = entries.GetPublishedBySlug(client.Context(), "routes_test", "shared-route", "en")
	if err != nil || got.DocumentID != first.ID {
		t.Fatalf("lookup beyond 200 failed: %+v, %v", got, err)
	}
	client.From(workspace+"/"+late.ID+"/edit").Post(workspace+"/"+late.ID+"/publish", publish(late, "en", "")).AssertInvalid()
}
