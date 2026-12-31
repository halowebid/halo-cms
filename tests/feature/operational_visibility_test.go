package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/actions/observability"
	"github.com/halowebid/halo-cms/models"
	"github.com/halowebid/halo-cms/tests"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

func TestOperationalVisibilityCorrelationRedactionOptOutAndOutageIsolation(t *testing.T) {
	// 1. Request correlation & secret redaction unit verification (X12).
	var captured []observability.ErrorReport
	rep := observability.New(observability.Options{
		Enabled: true,
		Sink: observability.SinkFunc(func(_ context.Context, report observability.ErrorReport) error {
			captured = append(captured, report)
			return nil
		}),
	})
	corrCtx := observability.WithRequestID(context.Background(), "req-x12-corr-001")
	corrCtx = observability.WithTraceParent(corrCtx, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	corrCtx = observability.WithReporter(corrCtx, rep)

	observability.ReportError(corrCtx, "webhooks", "entry.publish",
		errors.New("upstream failed for https://ops:s3cr3tpass@hooks.example.test/in with Bearer super_secret_tok api_key=abc123"),
		map[string]any{
			"webhookId":     "wh_1",
			"authorization": "Bearer top-secret",
			"cookie":        "session=abc",
			"secret":        "whsec_live_999",
			"email":         "editor@example.com",
			"nested": map[string]any{
				"password": "my-password",
				"safeKey":  "safe-value",
			},
		},
	)
	if len(captured) != 1 {
		t.Fatalf("expected 1 captured report, got %d", len(captured))
	}
	got := captured[0]
	if got.RequestID != "req-x12-corr-001" {
		t.Fatalf("expected request ID correlation, got %q", got.RequestID)
	}
	if got.TraceParent != "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" {
		t.Fatalf("expected W3C traceparent correlation, got %q", got.TraceParent)
	}
	for _, forbidden := range []string{"s3cr3tpass", "super_secret_tok", "abc123", "top-secret", "session=abc", "whsec_live_999", "editor@example.com", "my-password"} {
		rawReport, _ := json.Marshal(got)
		if strings.Contains(string(rawReport), forbidden) {
			t.Fatalf("redacted error report leaked secret %q: %s", forbidden, string(rawReport))
		}
	}
	if got.Metadata["webhookId"] != "wh_1" {
		t.Fatalf("expected non-sensitive metadata preserved, got %+v", got.Metadata)
	}
	nested, _ := got.Metadata["nested"].(map[string]any)
	if nested["safeKey"] != "safe-value" || nested["password"] != "[REDACTED]" {
		t.Fatalf("expected nested redaction with safe keys preserved, got %+v", nested)
	}

	// 2. Opt-out suppresses reporting cleanly.
	rep.SetEnabled(false)
	observability.ReportError(corrCtx, "webhooks", "entry.publish", errors.New("should be dropped"), nil)
	if len(captured) != 1 {
		t.Fatalf("expected opt-out to suppress error report delivery, got %d reports", len(captured))
	}
	if rep.Stats().Dropped != 1 {
		t.Fatalf("expected 1 dropped report when opted out, got %+v", rep.Stats())
	}

	// 3. Full HTTP + isolated integration outage test (X12):
	//    - Webhook receiver returns 500 AND asserts it received X-Request-ID correlation.
	//    - Error-reporting provider ALSO experiences an outage (returns 503).
	//    - Publishing an entry MUST still succeed cleanly once without failing or retrying publication!
	var webhookHits atomic.Int32
	var webhookRequestID atomic.Value
	failingWebhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHits.Add(1)
		webhookRequestID.Store(r.Header.Get("X-Request-ID"))
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failingWebhook.Close()

	var reporterHits atomic.Int32
	var reporterBody atomic.Value
	failingReporter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reporterHits.Add(1)
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		reporterBody.Store(payload)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer failingReporter.Close()

	const password = "sufficiently long password"
	client := tests.Uninstalled(t, laraveltest.Env(map[string]string{
		"SETUP_TOKEN":              setupToken,
		"AUTH_MODE":                "on",
		"ERROR_REPORTING_ENABLED":  "true",
		"ERROR_REPORTING_ENDPOINT": failingReporter.URL,
	}))
	client.Post("/setup", url.Values{
		"setup_token": {setupToken}, "mode": {"on"}, "name": {"CMS Admin"}, "email": {"admin@example.com"},
		"password": {password}, "password_confirmation": {password},
		"site_name": {"Ops Studio"}, "site_language": {"en"}, "site_timezone": {"UTC"},
	}).AssertRedirect("/setup/complete")
	admin, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("load admin: %v", err)
	}
	auth := client.ActingAs(&admin)

	pt := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	titleID := pt.Fields[0].ID

	if _, err := delivery.SavePolicy(client.Context(), delivery.PolicyInput{
		TypeID:        pt.ID,
		PublicRead:    true,
		AllowedFields: []string{"title"},
		APIVersion:    1,
	}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	// Register failing webhook with secret + sensitive custom header.
	_, _, err = integrations.CreateWebhookWithOptions(client.Context(), integrations.WebhookOptions{
		Name:         "Failing Downstream Hook",
		URL:          failingWebhook.URL,
		Events:       []string{"entry.publish"},
		Headers:      map[string]string{"X-Api-Key": "wh-header-secret-777"},
		Secret:       "wh-signing-secret-888",
		AllowPrivate: true,
	})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}

	initVals, _ := json.Marshal(map[string]any{titleID: "Published Despite Outage"})
	auth.Post("/dashboard/content/"+pt.ID, url.Values{
		"schemaRevision": {pt.CandidateID}, "operationId": {"x12-art-1"}, "changesJson": {string(initVals)}, "clearJson": {"[]"},
	}).AssertValid()
	var docID, draftID string
	auth.Get("/dashboard/content/" + pt.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("entries.0.id", func(v string) bool { docID = v; return v != "" }).
			Where("entries.0.draftId", func(v string) bool { draftID = v; return v != "" }).Etc()
	})

	// Publish with an explicit inbound X-Request-ID while BOTH webhook and error-reporting provider fail!
	pubRes := auth.WithHeader("X-Request-ID", "req-publish-x12-999").
		Post("/dashboard/content/"+pt.ID+"/"+docID+"/publish", url.Values{
			"schemaRevision": {pt.CandidateID}, "expectedDraft": {draftID}, "expectedPublished": {""},
		})
	pubRes.AssertRedirect("/dashboard/content/" + pt.ID + "/" + docID + "/edit")
	if gotReqID := pubRes.Header.Get("X-Request-ID"); gotReqID != "req-publish-x12-999" {
		t.Fatalf("expected echoed X-Request-ID header, got %q", gotReqID)
	}

	// Verify entry is live and published (publication was NOT rolled back or retried).
	scope := models.FullAccess(admin.Email)
	entry, err := entries.Get(client.Context(), scope, pt.ID, docID, "")
	if err != nil {
		t.Fatalf("get entry: %v", err)
	}
	if entry.PublicationState != "published" || entry.PublishedID != draftID {
		t.Fatalf("expected published entry despite telemetry outage, got state=%q pub=%q", entry.PublicationState, entry.PublishedID)
	}
	client.Get("/api/v2/articles").AssertOK().AssertSee("Published Despite Outage")

	// Verify webhook was called once with correlated X-Request-ID, and error reporter received a redacted report.
	if webhookHits.Load() != 1 {
		t.Fatalf("expected 1 webhook call (no publish retry), got %d", webhookHits.Load())
	}
	if gotHookReqID, _ := webhookRequestID.Load().(string); gotHookReqID != "req-publish-x12-999" {
		t.Fatalf("expected webhook to receive correlated X-Request-ID, got %q", gotHookReqID)
	}
	if reporterHits.Load() != 1 {
		t.Fatalf("expected 1 error report attempt on webhook failure, got %d", reporterHits.Load())
	}
	reportedPayload, _ := reporterBody.Load().(map[string]any)
	rawReported, _ := json.Marshal(reportedPayload)
	if reportedPayload["requestId"] != "req-publish-x12-999" {
		t.Fatalf("expected error report correlated to requestId, got %s", string(rawReported))
	}
	for _, secretVal := range []string{"wh-header-secret-777", "wh-signing-secret-888"} {
		if strings.Contains(string(rawReported), secretVal) {
			t.Fatalf("error report leaked webhook secret %q: %s", secretVal, string(rawReported))
		}
	}

	// Reporter stats must record the provider outage cleanly without crashing or retrying.
	appReporter := laravel.ServicesOf[*observability.Reporter](client.Context())
	if appReporter == nil || appReporter.Stats().Failed != 1 {
		t.Fatalf("expected reporter stats to record 1 isolated provider failure, got %+v", appReporter.Stats())
	}
}
