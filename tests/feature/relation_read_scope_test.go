package feature_test

import (
	"encoding/json"
	"net/url"
	"slices"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestRelationReadScopes(t *testing.T) {
	client, admin, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	authors := createAndActivateType(t, admin, "Author", "Authors", "authors", "collection", "", "", []models.Field{{Key: "name", Label: "Name", Kind: "text", Required: true}})
	articles := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "author", Label: "Author", Kind: "relation", Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one", InverseKey: "articles", InverseCardinality: "many"}},
	})
	create := func(pt models.PostType, title, owner, target string) string {
		t.Helper()
		values := map[string]string{pt.Fields[0].ID: title}
		if target != "" {
			values[pt.Fields[1].ID] = target
		}
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		path := "/dashboard/content/" + pt.ID
		admin.Post(path, url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {"create-" + title}, "changesJson": {string(raw)}, "clearJson": {"[]"}}).AssertValid()
		var id string
		admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries", func(list []models.Entry) bool {
				for _, item := range list {
					if item.Title == title {
						id = item.ID
					}
				}
				return id != ""
			}).Etc()
		})
		if _, err := db.Table("documents").WhereEq("id", id).Update(ctx, db.Values{"creator": owner}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ownAuthor := create(authors, "Own author", "me", "")
	otherAuthor := create(authors, "Other author", "other", "")
	ownArticle := create(articles, "Own article", "me", ownAuthor)
	otherArticle := create(articles, "Other article", "other", ownAuthor)
	field := articles.Fields[1]
	cases := []struct {
		name              string
		roles             []models.Role
		ownGlobal         bool
		authors, articles []string
	}{
		{"no read", []models.Role{{ContentScope: "all", ContentActions: map[string][]string{"authors": {"update"}, "articles": {"update"}}}}, false, nil, nil},
		{"own read and unrelated broad update", []models.Role{{ContentScope: "own", ContentActions: map[string][]string{"authors": {"read"}, "articles": {"read"}}}, {ContentScope: "all", ContentActions: map[string][]string{"authors": {"update"}, "articles": {"update"}}}}, false, []string{ownAuthor}, []string{ownArticle}},
		{"all read despite global owner", []models.Role{{ContentScope: "all", ContentActions: map[string][]string{"authors": {"read"}, "articles": {"read"}}}}, true, []string{ownAuthor, otherAuthor}, []string{ownArticle, otherArticle}},
		{"different scopes per type", []models.Role{{ContentScope: "own", ContentActions: map[string][]string{"authors": {"read"}}}, {ContentScope: "all", ContentActions: map[string][]string{"articles": {"read"}}}}, false, []string{ownAuthor}, []string{ownArticle, otherArticle}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scope := models.AccessScope{Actor: "me", CanManageContent: true, OwnContentOnly: tc.ownGlobal, ContentRoles: tc.roles}
			options, err := entries.RelationOptions(ctx, scope, articles.Fields)
			if err != nil {
				t.Fatal(err)
			}
			var gotAuthors []string
			for _, option := range options[field.ID] {
				gotAuthors = append(gotAuthors, option.ID)
			}
			slices.Sort(gotAuthors)
			slices.Sort(tc.authors)
			if !slices.Equal(gotAuthors, tc.authors) {
				t.Fatalf("relation options: got %v want %v", gotAuthors, tc.authors)
			}
			inverse, err := entries.InverseOptions(ctx, scope, "authors", ownAuthor)
			if err != nil {
				t.Fatal(err)
			}
			var gotOptions, gotSelected []string
			for _, relation := range inverse {
				for _, option := range relation.Options {
					gotOptions = append(gotOptions, option.ID)
				}
				gotSelected = append(gotSelected, relation.SelectedIDs...)
			}
			refs, err := entries.InverseReferences(ctx, scope, ownAuthor)
			if err != nil {
				t.Fatal(err)
			}
			var gotRefs []string
			for _, ref := range refs {
				gotRefs = append(gotRefs, ref.DocumentID)
			}
			slices.Sort(tc.articles)
			slices.Sort(gotOptions)
			slices.Sort(gotSelected)
			slices.Sort(gotRefs)
			if !slices.Equal(gotOptions, tc.articles) || !slices.Equal(gotSelected, tc.articles) || !slices.Equal(gotRefs, tc.articles) {
				t.Fatalf("inverse options %v selected %v refs %v; want %v", gotOptions, gotSelected, gotRefs, tc.articles)
			}
		})
	}
}
