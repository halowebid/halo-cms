package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestEntryBulkMatchesIncludesAllFilteredPages(t *testing.T) {
	_, auth, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	path := "/dashboard/content/" + pt.ID
	for i := 0; i < 22; i++ {
		title := fmt.Sprintf("Matching article %02d", i)
		if i == 21 {
			title = "Unrelated article"
		}
		values, err := json.Marshal(map[string]string{pt.Fields[0].ID: title})
		if err != nil {
			t.Fatal(err)
		}
		auth.Post(path, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {title},
			"changesJson": {string(values)}, "clearJson": {"[]"},
		}).AssertValid()
	}

	var unrelated []models.Entry
	auth.Get(path + "?search=Unrelated").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(items []models.Entry) bool {
			unrelated = items
			return len(items) == 1
		}).Etc()
	})
	if len(unrelated) != 1 {
		t.Fatal("expected one unrelated entry")
	}

	first := auth.Get(path+"?search=Matching&page=1").AssertOK().AssertProp("hasMore", true)
	second := auth.Get(path+"?search=Matching&page=2").AssertOK().AssertProp("hasMore", false)
	versions := make(map[string]int, 21)
	collectEntries := func(count int) func(*webtest.JSON) {
		return func(props *webtest.JSON) {
			props.Where("entries", func(items []models.Entry) bool {
				if len(items) != count {
					return false
				}
				for _, item := range items {
					version, err := strconv.Atoi(item.Version)
					if err != nil || item.ID == "" || item.ID == unrelated[0].ID {
						return false
					}
					versions[item.ID] = version
				}
				return true
			}).Etc()
		}
	}
	first.AssertInertiaMatches(collectEntries(20))
	second.AssertInertiaMatches(collectEntries(1))
	if len(versions) != 21 {
		t.Fatalf("expected 21 distinct matching entries, got %d", len(versions))
	}
	checkMatches := func(props *webtest.JSON) {
		props.Where("bulkMatches", func(matches map[string]int) bool {
			return reflect.DeepEqual(matches, versions)
		}).Etc()
	}
	first.AssertInertiaMatches(checkMatches)
	second.AssertInertiaMatches(checkMatches)
}
