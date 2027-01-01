package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
)

func TestBlocksLinkDestinations(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	pt := createAndActivateType(t, auth, "Guide", "Guides", "guides", "collection", "", "", []models.Field{{Key: "body", Label: "Body", Kind: "richtext"}})
	path := "/dashboard/content/" + pt.ID
	link := func(href, target string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"root":{"type":"root","children":[{"type":"paragraph","children":[{"type":"link","target":%q,"url":%q,"children":[{"type":"text","text":"Guide"}]}]}]}}`, target, href))
	}
	save := func(i int, body json.RawMessage) url.Values {
		payload, err := json.Marshal(map[string]json.RawMessage{pt.Fields[0].ID: body})
		if err != nil {
			t.Fatal(err)
		}
		return url.Values{"schemaRevision": {pt.CandidateID}, "operationId": {fmt.Sprintf("blocks-link-%d", i)}, "changesJson": {string(payload)}, "clearJson": {"[]"}}
	}
	for i, href := range []string{"ftp://example.com", "javascript:alert(1)", "//example.com", "/\\example.com", "/\texample.com", "#x\ny", "https://", "mailto:", "tel:"} {
		auth.From(path+"/create").Post(path, save(i, link(href, ""))).AssertInvalid("body")
	}
	auth.From(path+"/create").Post(path, save(99, link("/guide", "_top"))).AssertInvalid("body")
	client.AssertDatabaseCount("content_revisions", 0)
	for i, href := range []string{"http://example.com", "https://example.com", "/guide", "#start", "mailto:editor@example.com", "tel:+12025550100"} {
		body := link(href, "_blank")
		auth.Post(path, save(100+i, body)).AssertValid()
		rendered, err := entries.RenderLexicalHTML(body)
		if err != nil || !strings.Contains(rendered, `href="`+href+`"`) || !strings.Contains(rendered, `target="_blank"`) || !strings.Contains(rendered, `rel="noopener noreferrer"`) {
			t.Fatalf("link %s: %s (%v)", href, rendered, err)
		}
	}
}
