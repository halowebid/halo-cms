package feature_test

import (
	"encoding/json"
	"net/url"
	"strconv"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestBulkTrashRejectsStaleEntryAndKeepsSavedDraft(t *testing.T) {
	_, auth, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	path := "/dashboard/content/" + pt.ID
	titleID := pt.Fields[0].ID
	for _, title := range []string{"First article", "Second article"} {
		values, err := json.Marshal(map[string]string{titleID: title})
		if err != nil {
			t.Fatal(err)
		}
		auth.Post(path, url.Values{
			"schemaRevision": {pt.CandidateID}, "operationId": {title},
			"changesJson": {string(values)}, "clearJson": {"[]"},
		}).AssertValid()
	}

	var first, second models.Entry
	auth.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(items []models.Entry) bool {
			for _, item := range items {
				switch item.Title {
				case "First article":
					first = item
				case "Second article":
					second = item
				}
			}
			return first.ID != "" && second.ID != ""
		}).Etc()
	})
	versions := make(map[string]int, 2)
	for _, entry := range []models.Entry{first, second} {
		version, err := strconv.Atoi(entry.Version)
		if err != nil {
			t.Fatalf("index version for %s: %v", entry.ID, err)
		}
		versions[entry.ID] = version
	}
	confirmedVersions, err := json.Marshal(versions)
	if err != nil {
		t.Fatal(err)
	}

	updatedValues, err := json.Marshal(map[string]string{titleID: "Saved after confirmation"})
	if err != nil {
		t.Fatal(err)
	}
	auth.Patch(path+"/"+first.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {first.DraftID},
		"operationId": {"update-after-confirmation"}, "changesJson": {string(updatedValues)}, "clearJson": {"[]"},
	}).AssertValid()
	var saved models.Entry
	auth.Get(path + "/" + first.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool {
			saved = entry
			return entry.DraftID != "" && entry.DraftID != first.DraftID
		}).Etc()
	})

	response := auth.Post(path+"/bulk", url.Values{
		"action": {"trash"}, "documentIdsCsv": {first.ID + "," + second.ID},
		"expectedVersionsJson": {string(confirmedVersions)},
	}).AssertOK()
	var result entries.BulkResult
	if err := json.Unmarshal([]byte(response.Body), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || result.Succeeded != 1 || result.Failed != 1 || len(result.Outcomes) != 2 ||
		result.Outcomes[0].DocumentID != first.ID || result.Outcomes[0].Status != "stale" ||
		result.Outcomes[1].DocumentID != second.ID || result.Outcomes[1].Status != "ok" {
		t.Fatalf("unexpected bulk result: %+v", result)
	}
	auth.Get(path+"/"+first.ID+"/edit").AssertOK().AssertProp("entry.values."+titleID, "Saved after confirmation").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool {
			return entry.Status == saved.Status && entry.DraftID == saved.DraftID && entry.Version == saved.Version
		}).Etc()
	})
	auth.Get(path + "/" + second.ID + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry", func(entry models.Entry) bool {
			return entry.Status == "in_trash"
		}).Etc()
	})
}

func TestDocumentLifecycleInvalidatesBulkSnapshots(t *testing.T) {
	_, admin, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, admin, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true}})
	path := "/dashboard/content/" + pt.ID
	values, err := json.Marshal(map[string]string{pt.Fields[0].ID: "Title"})
	if err != nil {
		t.Fatal(err)
	}
	admin.Post(path, url.Values{"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"create-english"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	var english models.Entry
	admin.Get(path).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0", func(entry models.Entry) bool { english = entry; return entry.ID != "" && entry.Version != "" }).Etc()
	})
	base := path + "/" + english.ID
	admin.Patch(base, url.Values{"schemaRevision": {pt.CandidateID}, "locale": {"fr"}, "operationId": {"create-french"}, "changesJson": {string(values)}, "clearJson": {"[]"}}).AssertValid()
	read := func(locale string) models.Entry {
		var current models.Entry
		admin.Get(base + "/edit?locale=" + locale).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entry", func(entry models.Entry) bool { current = entry; return entry.Locale == locale && entry.Version != "" }).Etc()
		})
		return current
	}
	english = read("en")
	french := read("fr")
	for _, op := range []string{"trash", "restore"} {
		admin.Post(base+"/"+op, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {french.DraftID}, "locale": {"fr"}, "operationId": {op + "-french"}}).AssertRedirect(path)
	}
	for _, previous := range []models.Entry{english, french} {
		current := read(previous.Locale)
		old, err := strconv.Atoi(previous.Version)
		if err != nil {
			t.Fatal(err)
		}
		if current.Version != strconv.Itoa(old+2) || current.DraftID != previous.DraftID || current.Status != "draft" {
			t.Errorf("%s: expected two lifecycle changes and the same draft, got version %s after %d", previous.Locale, current.Version, old)
		}
	}
	response := admin.Post(path+"/bulk", url.Values{"action": {"trash"}, "locale": {"en"}, "documentIdsCsv": {english.ID}, "expectedVersionsJson": {`{"` + english.ID + `":` + english.Version + `}`}}).AssertOK()
	var result entries.BulkResult
	if err := json.Unmarshal([]byte(response.Body), &result); err != nil || len(result.Outcomes) != 1 || result.Outcomes[0].Status != "stale" {
		t.Fatalf("stale selection: %+v, %v", result, err)
	}
	admin.Post(base+"/trash", url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {english.DraftID}, "expectedVersion": {english.Version}, "locale": {"en"}, "operationId": {"stale-english"}}).AssertStatus(409)
	if read("en").Status != "draft" {
		t.Fatal("stale request changed document status")
	}
}
