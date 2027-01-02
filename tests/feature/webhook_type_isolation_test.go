package feature_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/webtest"
)

type webhookCaptureTransport struct {
	events []string
}

func (transport *webhookCaptureTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.events = append(transport.events, request.Header.Get("X-Halo-Event"))
	return &http.Response{StatusCode: http.StatusNoContent, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: request}, nil
}

func TestWebhookPublishRespectsContentTypeScope(t *testing.T) {
	_, auth, _ := setupDeliveryEnv(t)
	fields := []models.Field{{Key: "title", Label: "Title", Kind: "text", Required: true, Localized: true}}
	articles := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", `["en"]`, "en", fields)
	properties := createAndActivateType(t, auth, "Property", "Properties", "properties", "collection", `["en"]`, "en", fields)

	transport := &webhookCaptureTransport{}
	previousTransport := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = previousTransport })

	auth.Post("/dashboard/integrations/webhooks", url.Values{
		"name": {"Articles only"}, "url": {"https://webhook.example/hook"},
		"eventsCsv": {"entry.publish"}, "typeKeysCsv": {"articles"},
	}).AssertRedirect("/dashboard/integrations")

	for _, contentType := range []models.PostType{properties, articles} {
		transport.events = nil
		values, err := json.Marshal(map[string]string{contentType.Fields[0].ID: contentType.Key})
		if err != nil {
			t.Fatal(err)
		}
		auth.Post("/dashboard/content/"+contentType.ID, url.Values{
			"schemaRevision": {contentType.CandidateID}, "locale": {"en"}, "operationId": {contentType.Key},
			"changesJson": {string(values)}, "clearJson": {"[]"},
		}).AssertValid()
		var entry models.Entry
		auth.Get("/dashboard/content/" + contentType.ID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("entries.0", func(value models.Entry) bool { entry = value; return value.ID != "" }).Etc()
		})
		auth.Post("/dashboard/content/"+contentType.ID+"/"+entry.ID+"/publish", url.Values{
			"schemaRevision": {contentType.CandidateID}, "locale": {"en"}, "expectedDraft": {entry.DraftID}, "expectedPublished": {""},
		}).AssertValid()
		want := 0
		if contentType.Key == "articles" {
			want = 1
		}
		if len(transport.events) != want {
			t.Errorf("after publishing %s, got events %v; want %d deliveries", contentType.Key, transport.events, want)
		}
	}
}
