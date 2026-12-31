package feature_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/forms"
	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
)

func TestRedirectsChainCollapseCycleProtectionGoneAndSitemapB14B15B16(t *testing.T) {
	client, auth, admin := setupDeliveryEnv(t)
	ctx := client.Context()
	scope := models.FullAccess("staff:" + admin.ID)

	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en","fr"]`, "en", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true},
		{Key: "slug", Label: "Slug", Kind: "slug", Required: true, Localized: true},
	})
	titleID := pt.Fields[0].ID
	slugID := pt.Fields[1].ID

	// Create and publish English + French translations (B14).
	enChanges, _ := json.Marshal(map[string]any{titleID: "Hello V1", slugID: "alpha-v1"})
	docID, err := entries.Write(ctx, scope, pt.ID, "", "create", entries.Input{
		SchemaRevision: pt.CandidateID, OperationID: "b15-create-en", Locale: "en", ChangesJSON: string(enChanges),
	})
	if err != nil {
		t.Fatalf("create en: %v", err)
	}
	enEntry, err := entries.Get(ctx, scope, pt.ID, docID, "en")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {enEntry.DraftID}, "expectedPublished": {""}, "locale": {"en"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=en")

	frChanges, _ := json.Marshal(map[string]any{titleID: "Bonjour V1", slugID: "alpha-fr"})
	if _, err := entries.Write(ctx, scope, pt.ID, docID, "update", entries.Input{
		SchemaRevision: pt.CandidateID, OperationID: "b15-create-fr", Locale: "fr", ChangesJSON: string(frChanges),
	}); err != nil {
		t.Fatalf("create fr: %v", err)
	}
	frEntry, err := entries.Get(ctx, scope, pt.ID, docID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {frEntry.DraftID}, "expectedPublished": {""}, "locale": {"fr"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=fr")

	// B14: Both published locales appear in sitemap.xml.
	anon := client.NewBrowser()
	sm1 := anon.Get("/sitemap.xml").AssertOK()
	if !strings.Contains(sm1.Body, "/content/articles/alpha-v1") || !strings.Contains(sm1.Body, "/content/articles/alpha-fr?locale=fr") {
		t.Fatalf("B14: expected both published locale paths in sitemap.xml, got: %s", sm1.Body)
	}

	// B16: Unpublish French translation -> French URL immediately disappears from sitemap.xml!
	frPub, _ := entries.Get(ctx, scope, pt.ID, docID, "fr")
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/unpublish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {frPub.DraftID}, "expectedPublished": {frPub.PublishedID}, "locale": {"fr"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=fr")
	sm2 := anon.Get("/sitemap.xml").AssertOK()
	if strings.Contains(sm2.Body, "alpha-fr") {
		t.Fatalf("B16: withdrawn French URL must be removed from sitemap.xml: %s", sm2.Body)
	}

	// B15: Rename English slug TWICE (alpha-v1 -> alpha-v2 -> alpha-v3) and publish each time!
	enCur, _ := entries.Get(ctx, scope, pt.ID, docID, "en")
	v2Changes, _ := json.Marshal(map[string]any{slugID: "alpha-v2"})
	if _, err := entries.Write(ctx, scope, pt.ID, docID, "update", entries.Input{
		SchemaRevision: pt.CandidateID, ExpectedDraft: enCur.DraftID, OperationID: "b15-v2", Locale: "en", ChangesJSON: string(v2Changes),
	}); err != nil {
		t.Fatalf("update v2: %v", err)
	}
	enV2, _ := entries.Get(ctx, scope, pt.ID, docID, "en")
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {enV2.DraftID}, "expectedPublished": {enV2.PublishedID}, "locale": {"en"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=en")

	enV2Pub, _ := entries.Get(ctx, scope, pt.ID, docID, "en")
	v3Changes, _ := json.Marshal(map[string]any{slugID: "alpha-v3"})
	if _, err := entries.Write(ctx, scope, pt.ID, docID, "update", entries.Input{
		SchemaRevision: pt.CandidateID, ExpectedDraft: enV2Pub.DraftID, OperationID: "b15-v3", Locale: "en", ChangesJSON: string(v3Changes),
	}); err != nil {
		t.Fatalf("update v3: %v", err)
	}
	enV3, _ := entries.Get(ctx, scope, pt.ID, docID, "en")
	auth.Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
		"schemaRevision": {pt.CandidateID}, "expectedDraft": {enV3.DraftID}, "expectedPublished": {enV3.PublishedID}, "locale": {"en"},
	}).AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit?locale=en")

	// Verify BOTH alpha-v1 AND alpha-v2 collapse to single-hop 301 -> /content/articles/alpha-v3!
	t1, code1, ok1, err := siteactions.MatchRedirect(ctx, "/content/articles/alpha-v1")
	if err != nil || !ok1 || code1 != http.StatusMovedPermanently || t1 != "/content/articles/alpha-v3" {
		t.Fatalf("B15: expected alpha-v1 to collapse directly to /content/articles/alpha-v3 (301), got target=%q code=%d ok=%v err=%v", t1, code1, ok1, err)
	}
	t2, code2, ok2, err := siteactions.MatchRedirect(ctx, "/content/articles/alpha-v2")
	if err != nil || !ok2 || code2 != http.StatusMovedPermanently || t2 != "/content/articles/alpha-v3" {
		t.Fatalf("B15: expected alpha-v2 to point directly to /content/articles/alpha-v3 (301), got target=%q code=%d ok=%v err=%v", t2, code2, ok2, err)
	}

	// B15: Cycle attempt (alpha-v3 -> alpha-v1) MUST be rejected without disturbing live routes!
	if _, err := siteactions.CreateRedirect(ctx, siteactions.CreateRedirectInput{
		SourcePath: "/content/articles/alpha-v3",
		TargetURL:  "/content/articles/alpha-v1",
		StatusCode: http.StatusMovedPermanently,
	}); err == nil {
		t.Fatal("B15: expected redirect cycle to be rejected")
	}
	// B15: Reserved path (/dashboard/x) MUST be rejected!
	if _, err := siteactions.CreateRedirect(ctx, siteactions.CreateRedirectInput{
		SourcePath: "/dashboard/forbidden",
		TargetURL:  "/content/articles/alpha-v3",
		StatusCode: http.StatusMovedPermanently,
	}); err == nil {
		t.Fatal("B15: expected reserved /dashboard path redirect to be rejected")
	}

	// B16: Intentionally retired URL returns 410 Gone, while unrelated missing path returns 404!
	if _, err := siteactions.CreateRedirect(ctx, siteactions.CreateRedirectInput{
		SourcePath: "/retired-promo",
		TargetURL:  "",
		StatusCode: http.StatusGone,
		Notes:      "Retired campaign",
	}); err != nil {
		t.Fatalf("create 410 gone: %v", err)
	}
	anon.Get("/retired-promo").AssertStatus(http.StatusGone)
	anon.Get("/never-existed-page").AssertStatus(http.StatusNotFound)
}

func TestContactFormsIdempotencyOriginalLabelsAndRetentionExpiryB34B35B36(t *testing.T) {
	client, _, _ := setupDeliveryEnv(t)
	ctx := client.Context()

	// Create form revision v1 with explicit labels.
	rev1, err := forms.Publish(ctx, forms.Publication{
		EmailLabel:   "Work Email (v1)",
		MessageLabel: "Project Details (v1)",
	})
	if err != nil {
		t.Fatalf("save form rev1: %v", err)
	}

	// B34: Missing required message rejected cleanly.
	if err := forms.Submit(ctx, forms.Inquiry{
		Version: rev1.Version, Key: "key-invalid", Email: "alice@example.com", EmailProvided: true, Message: "   ",
	}); !errors.Is(err, forms.ErrInvalidAnswers) {
		t.Fatalf("B34: expected ErrInvalidAnswers for blank required message, got %v", err)
	}

	// B35: Submit inquiry with idempotency key "key-1"; repeat with same data succeeds idempotently (1 row only).
	validReq := forms.Inquiry{
		Version: rev1.Version, Key: "key-1", Email: "alice@example.com", EmailProvided: true, Message: "Hello Halo",
	}
	if err := forms.Submit(ctx, validReq); err != nil {
		t.Fatalf("submit v1: %v", err)
	}
	if err := forms.Submit(ctx, validReq); err != nil {
		t.Fatalf("B35: idempotent retry with same payload should succeed: %v", err)
	}
	// B35: Reusing the SAME key with DIFFERENT data must fail with ErrConflict!
	mismatched := validReq
	mismatched.Message = "Tampered payload"
	if err := forms.Submit(ctx, mismatched); !errors.Is(err, forms.ErrConflict) {
		t.Fatalf("B35: reusing key with different data must return ErrConflict, got %v", err)
	}

	inbox, _, err := forms.Inbox(ctx, 1)
	if err != nil || len(inbox) != 1 {
		t.Fatalf("B35: expected exactly 1 stored inquiry, got len=%d err=%v", len(inbox), err)
	}
	inquiryID := inbox[0].ID

	// B36: Change form labels in revision v2, then export v1 inquiry -> must preserve original v1 labels!
	if _, err := forms.Publish(ctx, forms.Publication{
		EmailLabel:   "Personal Email (v2)",
		MessageLabel: "General Inquiry (v2)",
	}); err != nil {
		t.Fatalf("save form rev2: %v", err)
	}
	exported, err := forms.Export(ctx, forms.ExportRequest{ID: inquiryID, Actor: "staff:admin"})
	if err != nil {
		t.Fatalf("export inquiry: %v", err)
	}
	if exported.EmailLabel != "Work Email (v1)" || exported.MessageLabel != "Project Details (v1)" {
		t.Fatalf("B36: exported inquiry must preserve original v1 labels, got %q / %q", exported.EmailLabel, exported.MessageLabel)
	}

	// B36: Retention expiry: trash inquiry, verify premature expire fails, travel 31 days -> expire succeeds!
	if err := forms.SetStatus(ctx, forms.Review{ID: inquiryID, Status: "in_trash"}); err != nil {
		t.Fatalf("trash inquiry: %v", err)
	}
	if err := forms.Expire(ctx, inquiryID); !errors.Is(err, forms.ErrConflict) {
		t.Fatalf("B36: premature expiry before 30-day retention window must fail with ErrConflict, got %v", err)
	}
	client.Travel(31 * 24 * time.Hour)
	if err := forms.Expire(client.Context(), inquiryID); err != nil {
		t.Fatalf("B36: expiry after 30-day retention window should succeed, got %v", err)
	}
	remaining, _, err := forms.Inbox(client.Context(), 1)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("B36: expected 0 inquiries after retention expiry, got %d (err=%v)", len(remaining), err)
	}
}
