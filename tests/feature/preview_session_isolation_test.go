package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestPreviewGrantIsIsolatedBetweenAuthenticatedSessions(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	values, err := json.Marshal(map[string]string{pt.Fields[0].ID: "Private draft"})
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"preview-session-create"},
		"changesJson": {string(values)}, "clearJson": {"[]"},
	}).AssertValid()

	var docID, draftID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})

	first := client.NewBrowser().ActingAs(&admin)
	second := client.NewBrowser().ActingAs(&admin)
	path := "/dashboard/content/" + pt.ID + "/" + docID
	preview := path + "/preview?revision=" + url.QueryEscape(draftID)
	live := path + "/preview/live?revision=" + url.QueryEscape(draftID)

	first.Get(path + "/edit").AssertOK()
	first.Get(preview).AssertOK().AssertSee("Private draft")
	first.Get(live).AssertOK().AssertSee("Private draft")
	second.Get(preview).AssertStatus(http.StatusNotFound).AssertDontSee("Private draft")
	second.Get(live).AssertStatus(http.StatusNotFound).AssertSee("PREVIEW_UNAVAILABLE").AssertDontSee("Private draft")

	second.Get(path + "/edit").AssertOK()
	second.Get(live).AssertOK().AssertSee("Private draft")
	first.Post(path+"/preview/close", nil).AssertRedirect("/dashboard/content/" + pt.ID)
	first.Get(preview).AssertStatus(http.StatusNotFound).AssertDontSee("Private draft")
	first.Get(live).AssertStatus(http.StatusNotFound).AssertSee("PREVIEW_UNAVAILABLE")
	second.Get(preview).AssertOK().AssertSee("Private draft")
	second.Get(live).AssertOK().AssertSee("Private draft")
}
