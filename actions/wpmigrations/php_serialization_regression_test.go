package wpmigrations

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestSerializedMetadataImportSafety(t *testing.T) {
	target := models.PostType{ID: "target", Fields: []models.Field{{ID: "value", Key: "value", Kind: "text"}}}
	rule := TypeMappingRule{SourcePostType: "post", TargetTypeID: target.ID, Fields: []FieldMappingRule{{SourcePath: "meta.value", DestinationFieldID: "value", Transform: "copy"}}}
	cases := []struct {
		name       string
		payload    string
		want       string
		diagnostic string
	}{
		{"multilingual", `a:2:{i:0;s:5:"café";i:1;s:6:"日本";}`, "[café 日本]", ""},
		{"short byte length", `s:4:"café";`, "", "rejected malformed PHP serialized value"},
		{"long byte length", `s:6:"café";`, "", "rejected malformed PHP serialized value"},
		{"object", `O:8:"stdClass":0:{}`, "", "rejected unsafe PHP serialized object payload"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wxr := fmt.Sprintf(`<rss xmlns:wp="http://wordpress.org/export/1.2/"><channel><item><wp:post_id>1</wp:post_id><wp:post_type>post</wp:post_type><wp:status>publish</wp:status><wp:postmeta><wp:meta_key>value</wp:meta_key><wp:meta_value><![CDATA[%s]]></wp:meta_value></wp:postmeta></item></channel></rss>`, tc.payload)
			snapshot, err := ParseSource([]byte(wxr))
			if err != nil || len(snapshot.Posts) != 1 {
				t.Fatalf("parse snapshot: %v, posts: %d", err, len(snapshot.Posts))
			}
			result := transformPost(snapshot, snapshot.Posts[0], rule, target, nil)
			if tc.diagnostic != "" {
				if !result.FatalError || len(result.Values) != 0 || !strings.Contains(strings.Join(result.Diagnostics, " "), tc.diagnostic) {
					t.Fatalf("expected rejected value and diagnostic, got %+v", result)
				}
				if strings.Contains(strings.Join(result.Diagnostics, " "), tc.payload) {
					t.Fatal("diagnostic exposed rejected payload")
				}
				return
			}
			parsed, ok := snapshot.Posts[0].Meta["value"].([]any)
			if !ok || len(parsed) != 2 || parsed[0] != "café" || parsed[1] != "日本" {
				t.Fatalf("multilingual metadata changed during parsing: %#v", snapshot.Posts[0].Meta["value"])
			}
			var got string
			if result.FatalError || json.Unmarshal(result.Values["value"], &got) != nil || got != tc.want {
				t.Fatalf("multilingual text changed: %s, diagnostics: %v", result.Values["value"], result.Diagnostics)
			}
		})
	}
}
