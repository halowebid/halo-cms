package feature_test

import (
	"net/url"
	"testing"

	siteactions "github.com/halowebid/halo-cms/actions/site"
	wpactions "github.com/halowebid/halo-cms/actions/wpmigrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

func TestWordPressCutoverRejectsRedirectChains(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	postType := createAndActivateType(t, auth, "Post", "Posts", "post", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
	})
	source := `{"installation":"wp-prod","sites":[{"blog_id":1,"prefix":"wp_","timezone":"UTC","posts":[{"id":101,"type":"post","status":"publish","slug":"first-post","title":"First Post"}]}]}`
	root := "/dashboard/migrations/wordpress"
	auth.Post(root, url.Values{"name": {"WordPress"}, "sourceText": {source}}).AssertValid()
	sites, err := wpactions.ListSites(client.Context())
	if err != nil || len(sites) != 1 {
		t.Fatalf("list migration sites: %v; count %d", err, len(sites))
	}
	path := root + "/" + sites[0].ID
	auth.Post(path+"/run", previewApproval(t, auth, path)).AssertRedirect(path)
	auth.Post(path+"/redirects", nil).AssertRedirect(path)
	workspace := "/dashboard/content/" + postType.ID
	var drafts []models.Entry
	auth.Get(workspace).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries", func(entries []models.Entry) bool {
			drafts = entries
			return len(entries) == 1
		}).Etc()
	})
	draft := drafts[0]
	auth.Post(workspace+"/"+draft.ID+"/publish", url.Values{
		"expectedPublished": {draft.PublishedID}, "schemaRevision": {postType.CandidateID}, "expectedDraft": {draft.DraftID},
	}).AssertValid()
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":true`)
	_, err = siteactions.CreateRedirect(client.Context(), siteactions.CreateRedirectInput{
		SourcePath: "/content/post/first-post", TargetURL: "/another-page", StatusCode: 301,
	})
	if err != nil {
		t.Fatalf("create second redirect: %v", err)
	}
	auth.Get(path + "/reconciliation.json").AssertOK().AssertSee(`"readyForCutover":false`)
}
