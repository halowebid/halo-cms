package feature_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/media"
)

type redirectSafetyTransport struct {
	hosts []string
}

func (transport *redirectSafetyTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.hosts = append(transport.hosts, request.URL.Hostname())
	return &http.Response{
		StatusCode: http.StatusFound,
		Header:     http.Header{"Location": {"https://blocked.example/image.png"}},
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    request,
	}, nil
}

func TestMediaURLRedirectRejectsDisallowedHostBeforeRequest(t *testing.T) {
	client, _, admin := setupDeliveryEnv(t)
	transport := &redirectSafetyTransport{}
	_, err := media.IngestFromURL(client.Context(), media.URLIngestInput{
		URL:          "https://allowed.example/image.png",
		Name:         "Image",
		Actor:        admin.ID,
		AllowedHosts: []string{"allowed.example"},
		HTTPClient:   &http.Client{Transport: transport},
	})
	if err == nil {
		t.Fatal("expected redirect to disallowed host to fail")
	}
	if len(transport.hosts) != 1 || transport.hosts[0] != "allowed.example" {
		t.Fatalf("expected only the allowed host to be contacted, got %v", transport.hosts)
	}
	client.AssertDatabaseCount("media_assets", 0)
}
