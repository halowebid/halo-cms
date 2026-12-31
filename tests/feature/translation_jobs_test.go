package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/aiassist"
	"github.com/halowebid/halo-cms/actions/entries"
	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

type stubTranslationProvider struct {
	failLocale  string
	onTranslate func()
}

func (s stubTranslationProvider) ProposeFields(_ context.Context, _ string) (aiassist.SchemaProposal, error) {
	return aiassist.SchemaProposal{}, errors.New("unused")
}

func (s stubTranslationProvider) TranslateStrings(_ context.Context, _, targetLocale string, texts map[string]string) (map[string]string, error) {
	if s.onTranslate != nil {
		s.onTranslate()
	}
	if s.failLocale != "" && targetLocale == s.failLocale {
		return nil, errors.New("provider timeout for " + targetLocale)
	}
	out := make(map[string]string, len(texts))
	for k, v := range texts {
		out[k] = "[" + targetLocale + "] " + v
	}
	return out, nil
}

func TestMultiLocaleTranslationJobsPreserveOrderNonTextAndGuardDuplicates(t *testing.T) {
	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}), laraveltest.FakeDisk())
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Translation Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, _ := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	auth := client.ActingAs(&admin)
	scope := models.FullAccess(admin.Email)

	// Upload a media asset and create an Author target for relation preservation.
	auth.Upload("/dashboard/media/assets", url.Values{"name": {"Hero"}}, webtest.File{
		Field: "file", Name: "hero.png", Content: tinyPNG(t, 8, 8, color.RGBA{R: 10, G: 120, B: 200, A: 255}),
	}).AssertRedirect("/dashboard/media")
	mediaList, _ := mediaactions.ListAssets(client.Context(), "", "", "")
	assetID := mediaList[0].ID

	authorType := createAndActivateType(t, auth, "Author", "Authors", "authors", "collection", "", "", []models.Field{
		{Key: "name", Label: "Name", Kind: "text", Required: true},
	})
	authVals, _ := json.Marshal(map[string]any{authorType.Fields[0].ID: "Clara Novak"})
	auth.Post("/dashboard/content/"+authorType.ID, url.Values{
		"schemaRevision": {authorType.CandidateID}, "operationId": {"x07-auth"}, "changesJson": {string(authVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var authorID string
	auth.Get("/dashboard/content/" + authorType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { authorID = v; return v != "" }).Etc()
	})

	// 3-locale type with text, boolean, select/enum, media, relation, and ordered repeater!
	articleType := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr","de"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "featured", Label: "Featured", Kind: "boolean", Localized: true},
		{Key: "tier", Label: "Tier", Kind: "select", Localized: true, Constraints: &models.Constraints{
			Options: []models.FieldOption{{Key: "free", Label: "Free"}, {Key: "pro", Label: "Pro"}},
		}},
		{Key: "hero", Label: "Hero", Kind: "media", Localized: true},
		{Key: "author", Label: "Author", Kind: "relation", Localized: true, Constraints: &models.Constraints{TargetTypeKey: "authors", Cardinality: "one"}},
		{Key: "sections", Label: "Sections", Kind: "repeater", Localized: true, Fields: []models.Field{
			{Key: "heading", Label: "Heading", Kind: "text", Required: true},
			{Key: "pinned", Label: "Pinned", Kind: "boolean"},
		}},
	})
	ids := map[string]string{}
	var secHeadingID, secPinnedID string
	for _, f := range articleType.Fields {
		ids[f.Key] = f.ID
		if f.Key == "sections" {
			for _, cf := range f.Fields {
				if cf.Key == "heading" {
					secHeadingID = cf.ID
				}
				if cf.Key == "pinned" {
					secPinnedID = cf.ID
				}
			}
		}
	}

	enVals, _ := json.Marshal(map[string]any{
		ids["title"]:    "Global Release Notes",
		ids["featured"]: true,
		ids["tier"]:     "pro",
		ids["hero"]:     assetID,
		ids["author"]:   authorID,
		ids["sections"]: []map[string]any{
			{"id": "s1", "values": map[string]any{secHeadingID: "First Highlight", secPinnedID: true}},
			{"id": "s2", "values": map[string]any{secHeadingID: "Second Highlight", secPinnedID: false}},
		},
	})
	auth.Post("/dashboard/content/"+articleType.ID, url.Values{
		"schemaRevision": {articleType.CandidateID}, "locale": {"en"}, "operationId": {"x07-en-1"}, "changesJson": {string(enVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID string
	auth.Get("/dashboard/content/" + articleType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
	})

	// 1. Submit multi-target job for ["fr","de"] -> 201 Created.
	subResp := auth.PostJSON("/dashboard/content/"+articleType.ID+"/"+docID+"/translation-jobs", map[string]any{
		"targetLocalesCsv": "fr,de",
	}).AssertStatus(http.StatusCreated)
	var subOut struct {
		Job models.TranslationJob `json:"job"`
	}
	if err := json.Unmarshal([]byte(subResp.Body), &subOut); err != nil {
		t.Fatalf("decode job: %v", err)
	}

	// Submitting a second job while the first is still active MUST be rejected with 409 Conflict (X07)!
	auth.PostJSON("/dashboard/content/"+articleType.ID+"/"+docID+"/translation-jobs", map[string]any{
		"targetLocalesCsv": "fr",
	}).AssertStatus(http.StatusConflict)

	// Execute job across both fr and de!
	doneJob, err := aiassist.ExecuteTranslationJob(client.Context(), stubTranslationProvider{}, scope, subOut.Job.ID)
	if err != nil {
		t.Fatalf("execute translation job: %v", err)
	}
	if doneJob.Status != models.TranslationJobCompleted || len(doneJob.Progress) != 2 {
		t.Fatalf("expected completed job with 2 locale results, got %+v", doneJob)
	}

	// Verify BOTH fr and de drafts preserved order, booleans, enums, media, relations, AND remained unpublished!
	for _, loc := range []string{"fr", "de"} {
		tr, err := entries.Get(client.Context(), scope, articleType.ID, docID, loc)
		if err != nil {
			t.Fatalf("get translated %s: %v", loc, err)
		}
		if tr.PublishedID != "" {
			t.Fatalf("translation job must NEVER auto-publish %s draft", loc)
		}
		if !strings.Contains(string(tr.Values[ids["title"]]), "["+loc+"] Global Release Notes") {
			t.Fatalf("expected translated title in %s, got %s", loc, tr.Values[ids["title"]])
		}
		if string(tr.Values[ids["featured"]]) != "true" || string(tr.Values[ids["tier"]]) != `"pro"` ||
			!strings.Contains(string(tr.Values[ids["hero"]]), assetID) || !strings.Contains(string(tr.Values[ids["author"]]), authorID) {
			t.Fatalf("non-text fields not preserved in %s: %+v", loc, tr.Values)
		}
		var rows []struct {
			ID     string                     `json:"id"`
			Values map[string]json.RawMessage `json:"values"`
		}
		if err := json.Unmarshal(tr.Values[ids["sections"]], &rows); err != nil || len(rows) != 2 {
			t.Fatalf("expected 2 ordered repeater rows in %s, got %s (err=%v)", loc, tr.Values[ids["sections"]], err)
		}
		if !strings.Contains(string(rows[0].Values[secHeadingID]), "["+loc+"] First Highlight") || string(rows[0].Values[secPinnedID]) != "true" ||
			!strings.Contains(string(rows[1].Values[secHeadingID]), "["+loc+"] Second Highlight") || string(rows[1].Values[secPinnedID]) != "false" {
			t.Fatalf("repeater order or booleans drifted in %s: %+v", loc, rows)
		}
	}

	// 2. Partial provider failure on second job (fr succeeds, de fails) -> records partial_failed without publishing!
	sub2Resp := auth.PostJSON("/dashboard/content/"+articleType.ID+"/"+docID+"/translation-jobs", map[string]any{
		"targetLocalesCsv": "fr,de",
	}).AssertStatus(http.StatusCreated)
	var sub2Out struct {
		Job models.TranslationJob `json:"job"`
	}
	_ = json.Unmarshal([]byte(sub2Resp.Body), &sub2Out)

	partialJob, err := aiassist.ExecuteTranslationJob(client.Context(), stubTranslationProvider{failLocale: "de"}, scope, sub2Out.Job.ID)
	if err != nil {
		t.Fatalf("execute partial-failure job: %v", err)
	}
	if partialJob.Status != models.TranslationJobPartialFailed {
		t.Fatalf("expected partial_failed status, got %+v", partialJob)
	}
	if partialJob.Progress[0].Status != models.TranslationJobCompleted || partialJob.Progress[1].Status != models.TranslationJobFailed {
		t.Fatalf("expected fr=completed and de=failed progress, got %+v", partialJob.Progress)
	}

	// Listing endpoint exposes full job history and progress!
	listResp := auth.Get("/dashboard/content/" + articleType.ID + "/" + docID + "/translation-jobs").AssertOK()
	if !strings.Contains(listResp.Body, "partial_failed") || !strings.Contains(listResp.Body, "provider timeout for de") {
		t.Fatalf("expected job history with partial failure details, got: %s", listResp.Body)
	}
}

func TestTranslationJobRejectsEditsWhilePending(t *testing.T) {
	for _, timing := range []string{"queued-new", "queued-existing", "provider-new", "provider-existing"} {
		t.Run(timing, func(t *testing.T) {
			client := tests.Uninstalled(t, laraveltest.Env(map[string]string{"SETUP_TOKEN": setupToken, "AUTH_MODE": "on"}))
			client.Post("/setup", url.Values{
				"setup_token": {setupToken}, "mode": {"on"}, "name": {"Admin"}, "email": {"admin@example.com"},
				"password": {"sufficiently long password"}, "password_confirmation": {"sufficiently long password"},
				"site_name": {"Translations"}, "site_language": {"en"}, "site_timezone": {"UTC"},
			}).AssertRedirect("/setup/complete")
			admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
			if err != nil {
				t.Fatal(err)
			}
			auth := client.ActingAs(&admin)
			scope := models.FullAccess(admin.Email)
			pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
				{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
			})
			base := "/dashboard/content/" + pt.ID
			changes, err := json.Marshal(map[string]string{pt.Fields[0].ID: "Source"})
			if err != nil {
				t.Fatal(err)
			}
			auth.Post(base, url.Values{"schemaRevision": {pt.CandidateID}, "locale": {"en"}, "operationId": {"b43-source"}, "changesJson": {string(changes)}, "clearJson": {"[]"}}).AssertValid()
			var docID string
			auth.Get(base).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).Etc()
			})
			path := base + "/" + docID
			edit := func(text, operation string) {
				target, err := entries.Get(client.Context(), scope, pt.ID, docID, "fr")
				if err != nil {
					t.Fatal(err)
				}
				payload, err := json.Marshal(map[string]string{pt.Fields[0].ID: text})
				if err != nil {
					t.Fatal(err)
				}
				auth.Patch(path, url.Values{"schemaRevision": {pt.CandidateID}, "expectedDraft": {target.DraftID}, "locale": {"fr"}, "operationId": {operation}, "changesJson": {string(payload)}, "clearJson": {"[]"}}).AssertValid()
			}
			if strings.HasSuffix(timing, "-existing") {
				edit("Initial", "b43-initial")
			}
			response := auth.PostJSON(path+"/translation-jobs", map[string]string{"targetLocalesCsv": "fr"}).AssertStatus(http.StatusCreated)
			var submitted struct {
				Job models.TranslationJob `json:"job"`
			}
			if err := json.Unmarshal([]byte(response.Body), &submitted); err != nil {
				t.Fatal(err)
			}
			provider := stubTranslationProvider{}
			if strings.HasPrefix(timing, "provider-") {
				provider.onTranslate = func() { edit("Editor text", "b43-editor") }
			} else {
				edit("Editor text", "b43-editor")
			}
			if _, err := aiassist.ExecuteTranslationJob(client.Context(), provider, scope, submitted.Job.ID); err != nil {
				t.Fatal(err)
			}
			listed := auth.Get(path + "/translation-jobs").AssertOK()
			var history struct {
				Jobs []models.TranslationJob `json:"jobs"`
			}
			if err := json.Unmarshal([]byte(listed.Body), &history); err != nil {
				t.Fatal(err)
			}
			if len(history.Jobs) != 1 || history.Jobs[0].Status != models.TranslationJobFailed || len(history.Jobs[0].Progress) != 1 || history.Jobs[0].Progress[0].Status != models.TranslationJobFailed || !strings.Contains(strings.ToLower(history.Jobs[0].Progress[0].Error), "conflict") {
				t.Fatalf("expected stale conflict in job history, got %s", listed.Body)
			}
			target, err := entries.Get(client.Context(), scope, pt.ID, docID, "fr")
			if err != nil {
				t.Fatal(err)
			}
			if string(target.Values[pt.Fields[0].ID]) != `"Editor text"` || target.PublishedID != "" {
				t.Fatalf("editor draft changed or was published: %+v", target)
			}
		})
	}
}
