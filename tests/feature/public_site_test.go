package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestPublicWebsiteMenusRedirectsAndSitemap(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"SETUP_TOKEN": setupToken,
		"AUTH_MODE":   "on",
		"APP_URL":     "https://halo.example",
	}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Halo Public Site"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")

	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)

	// Configure header navigation menu.
	menuItems, _ := json.Marshal([]models.MenuItem{
		{ID: "item-1", Label: "Articles", URL: "/content/articles"},
		{ID: "item-2", Label: "About", URL: "https://halo.example/about", OpenInNewTab: true},
	})
	auth.Post("/dashboard/menus", url.Values{
		"key":       {"primary"},
		"name":      {"Main Menu"},
		"location":  {"header"},
		"itemsJson": {string(menuItems)},
	}).AssertRedirect("/dashboard/menus")

	// Reject unsafe javascript: URL in menus.
	badMenuItems, _ := json.Marshal([]models.MenuItem{
		{ID: "bad", Label: "XSS", URL: "javascript:alert(1)"},
	})
	auth.Post("/dashboard/menus", url.Values{
		"key":       {"badmenu"},
		"name":      {"Bad Menu"},
		"location":  {"header"},
		"itemsJson": {string(badMenuItems)},
	}).AssertInvalid("itemsJson")

	// Create and activate Articles post type.
	fieldsJSON, _ := json.Marshal([]models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true},
		{Key: "summary", Label: "Summary", Kind: "textarea"},
	})
	auth.Post(postTypesPath, url.Values{
		"label": {"Article"}, "plural": {"Articles"}, "key": {"articles"}, "kind": {"collection"}, "fieldsJson": {string(fieldsJSON)},
	}).AssertValid()
	var pt models.PostType
	auth.Get(postTypesPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("types.0", func(value models.PostType) bool { pt = value; return value.ID != "" }).Etc()
	})
	auth.Post(postTypesPath+"/"+pt.ID+"/activations", url.Values{
		"candidateId": {pt.CandidateID}, "activeId": {""},
	}).AssertValid()

	ids := map[string]string{}
	for _, f := range pt.Fields {
		ids[f.Key] = f.ID
	}

	// Create a private draft and verify it is NOT publicly visible yet.
	createVals, _ := json.Marshal(map[string]any{
		ids["title"]:   "Hello Public World",
		ids["slug"]:    "hello-public-world",
		ids["summary"]: "Published summary copy",
	})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID},
		"operationId":    {"pub-site-1"},
		"changesJson":    {string(createVals)},
		"clearJson":      {"[]"},
	}).AssertValid()

	var docID, draftID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})

	// Unauthenticated visitor sees empty collection and 404 for unpublished entry.
	client.Get("/content/articles/hello-public-world").AssertStatus(http.StatusNotFound)
	client.Get("/sitemap.xml").AssertOK().AssertDontSee("hello-public-world")

	// Publish entry.
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"expectedPublished": {""},
		"schemaRevision":    {pt.CandidateID},
		"expectedDraft":     {draftID},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")

	// Save an unpublished draft modification; public site must still render published copy.
	editVals, _ := json.Marshal(map[string]any{
		ids["title"]: "Secret Draft Title",
	})
	auth.Patch("/dashboard/content/"+pt.ID+"/"+docID, url.Values{
		"schemaRevision": {pt.CandidateID},
		"expectedDraft":  {draftID},
		"operationId":    {"pub-site-2"},
		"changesJson":    {string(editVals)},
		"clearJson":      {"[]"},
	}).AssertValid()

	client.Get("/content/articles").AssertDontSee("Main Menu")
	menus, err := siteactions.ListMenus(client.Context())
	if err != nil || len(menus) != 1 {
		t.Fatal(menus, err)
	}
	publishMenu := "/dashboard/menus/" + menus[0].ID + "/publish"
	auth.Post(publishMenu, url.Values{"revision": {"wrong"}}).AssertInvalid()
	auth.Post(publishMenu, url.Values{"revision": {menus[0].Revision}}).AssertRedirect("/dashboard/menus")
	auth.Post("/dashboard/menus", url.Values{"key": {"primary"}, "name": {"Draft menu"}, "location": {"header"}, "itemsJson": {string(menuItems)}}).AssertValid()
	auth.Post(publishMenu, url.Values{"revision": {menus[0].Revision}}).AssertInvalid()
	client.Get("/content/articles").AssertDontSee("Draft menu")
	fr, err := siteactions.PublishedMenu(client.Context(), "header", "fr")
	if err != nil || fr != nil {
		t.Fatal(fr, err)
	}
	auth.Post("/dashboard/menus", url.Values{"key": {"links"}, "name": {"Related"}, "location": {"footer"}, "itemsJson": {`[{"label":"Private after withdrawal","url":"/content/articles/hello-public-world"},{"label":"Absolute link","url":"https://halo.example/old/../content/articles/hello-public-world"}]`}}).AssertValid()
	menus, err = siteactions.ListMenus(client.Context())
	if err != nil || len(menus) != 2 {
		t.Fatal(menus, err)
	}
	auth.Post("/dashboard/menus/"+menus[0].ID+"/publish", url.Values{"revision": {menus[0].Revision}}).AssertValid()
	client.Get("/content/articles").AssertProp("footerMenu.items.0.label", "Private after withdrawal").AssertProp("footerMenu.items.1.url", "/content/articles/hello-public-world")
	client.AssertDatabaseCount("menu_publications", 2)
	// Unauthenticated visitor sees published collection, published entry, and header menu — never Secret Draft Title!
	client.Get("/content/articles").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("items.0.title", func(v string) bool { return v == "Hello Public World" }).
			Where("headerMenu.name", func(v string) bool { return v == "Main Menu" }).Etc()
	})
	client.Get("/content/articles/hello-public-world").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("document.title", func(v string) bool { return v == "Hello Public World" }).
			Where("document.isPreview", func(v bool) bool { return !v }).Etc()
	})

	// Sitemap XML must now list the published article URL.
	client.Get("/sitemap.xml").AssertOK().
		AssertSee("<loc>https://halo.example/content/articles/hello-public-world</loc>")

	// Create a 301 legacy WordPress permalink redirect and verify unauthenticated visitors get redirected.
	auth.Post("/dashboard/redirects", url.Values{
		"sourcePath": {"/2024/01/hello-world/"},
		"targetUrl":  {"/content/articles/hello-public-world"},
		"statusCode": {"301"},
		"notes":      {"WordPress cutover"},
	}).AssertRedirect("/dashboard/redirects")

	// Reject self-redirect loop and unsafe target URL.
	auth.Post("/dashboard/redirects", url.Values{
		"sourcePath": {"/loop"},
		"targetUrl":  {"/loop"},
		"statusCode": {"301"},
	}).AssertInvalid("targetUrl")
	auth.Post("/dashboard/redirects", url.Values{
		"sourcePath": {"/bad-redir"},
		"targetUrl":  {"javascript:alert(1)"},
		"statusCode": {"301"},
	}).AssertInvalid("targetUrl")

	for _, target := range []string{"#section", "mailto:admin@example.com", "https://", `/\other.example`, "/bad%zz", "https://halo.example/loop?ref=old", "/archive/../loop", "/%6coop"} {
		auth.Post("/dashboard/redirects", url.Values{
			"sourcePath": {"/loop"}, "targetUrl": {target}, "statusCode": {"302"},
		}).AssertInvalid("targetUrl")
	}

	redirResp := client.WithoutRedirects().Get("/2024/01/hello-world")
	redirResp.AssertStatus(http.StatusMovedPermanently)
	redirResp.AssertHeader("Location", "/content/articles/hello-public-world")

	// Hit counter incremented.
	rules, err := siteactions.ListRedirects(client.Context())
	if err != nil || len(rules) != 1 || rules[0].Hits != 1 {
		t.Fatalf("expected 1 redirect with 1 hit, got err=%v rules=%+v", err, rules)
	}

	// Pause redirect -> legacy URL now returns 404.
	auth.Patch("/dashboard/redirects/"+rules[0].ID, url.Values{
		"enabled": {"false"},
	}).AssertRedirect("/dashboard/redirects")
	client.WithoutRedirects().Get("/2024/01/hello-world").AssertStatus(http.StatusNotFound)
	auth.Post("/dashboard/redirects", url.Values{
		"sourcePath": {"/external"}, "targetUrl": {"https://other.example/external"}, "statusCode": {"302"},
	}).AssertRedirect("/dashboard/redirects")
	client.WithoutRedirects().Get("/external").AssertStatus(http.StatusFound).AssertHeader("Location", "https://other.example/external")

	for _, rule := range []struct{ source, target string }{
		{"/old", "/middle/?tracking=1"},
		{"/middle", "https://halo.example/new#article"},
	} {
		auth.Post("/dashboard/redirects", url.Values{
			"sourcePath": {rule.source}, "targetUrl": {rule.target}, "statusCode": {"302"},
		}).AssertRedirect("/dashboard/redirects")
	}
	auth.Post("/dashboard/redirects", url.Values{
		"sourcePath": {"/new"}, "targetUrl": {"/old"}, "statusCode": {"301"},
	}).AssertInvalid("targetUrl")
	client.WithoutRedirects().Get("/new").AssertStatus(http.StatusNotFound)
	auth.Post("/dashboard/redirects", url.Values{
		"sourcePath": {"/content/articles/hello-public-world"}, "targetUrl": {"/2024/01/hello-world"}, "statusCode": {"301"},
	}).AssertInvalid("targetUrl")
	client.AssertDatabaseCount("site_redirects", 4)
	auth.Post("/dashboard/redirects", url.Values{"sourcePath": {"/removed"}, "statusCode": {"410"}, "targetUrl": {"/wrong"}}).AssertInvalid("targetUrl")
	auth.Post("/dashboard/redirects", url.Values{"sourcePath": {"/removed"}, "statusCode": {"410"}}).AssertValid()
	client.WithoutRedirects().Get("/removed").AssertStatus(http.StatusGone)
	auth.Post("/dashboard/redirects", url.Values{"sourcePath": {"/content/articles/" + docID}, "statusCode": {"410"}}).AssertValid()
	client.Get("/content/articles/"+docID).AssertOK().AssertProp("document.title", "Hello Public World")

	document := "/dashboard/content/" + pt.ID + "/" + docID
	var privateDraft string
	auth.Get(document + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entry.draftId", func(id string) bool {
			privateDraft = id
			return id != "" && id != draftID
		}).Etc()
	})
	auth.Post(document+"/unpublish", url.Values{
		"expectedPublished": {draftID},
		"schemaRevision":    {pt.CandidateID}, "expectedDraft": {privateDraft}, "mode": {"keep_draft"},
	}).AssertValid().AssertRedirect(document + "/edit")
	client.Get("/content/articles/" + docID).AssertStatus(http.StatusGone)
	client.Get("/content/articles/hello-public-world").AssertStatus(http.StatusNotFound).AssertDontSee("Secret Draft Title")
	client.Get("/content/articles").AssertOK().AssertDontSee("Private after withdrawal").AssertDontSee("Absolute link")
	client.Get("/content/articles").AssertOK().AssertPropMissing("items.0")
	client.Get("/sitemap.xml").AssertOK().AssertDontSee("hello-public-world")
	auth.Get(document+"/edit").AssertOK().AssertProp("entry.draftId", privateDraft).
		AssertProp("entry.values."+ids["title"], "Secret Draft Title")
}
