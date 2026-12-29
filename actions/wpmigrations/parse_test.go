package wpmigrations

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseFixtureSnapshotAndBuildInventory(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "wordpress", "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := ParseSource(data)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Installation != "north" || snap.Prefix != "news_7_" {
		t.Fatalf("unexpected snapshot identity: %+v", snap)
	}
	inv := BuildInventory(snap)
	if inv.AttachmentCount != 2 || len(inv.PostTypes) != 1 || inv.PostTypes[0].PostType != "property" || inv.PostTypes[0].Count != 4 {
		t.Fatalf("unexpected inventory counts: %+v", inv)
	}
	if len(inv.CustomTables) != 1 || inv.CustomTables[0].Name != "news_7_viewings" || inv.CustomTables[0].Rows != 2 {
		t.Fatalf("expected news_7_viewings custom table with 2 rows, got %+v", inv.CustomTables)
	}
	if !slices.Contains(inv.ACFFieldKeys, "field_price") || !slices.Contains(inv.ACFFieldKeys, "field_rooms") {
		t.Fatalf("expected ACF keys in inventory, got %+v", inv.ACFFieldKeys)
	}
}

func TestParseWXRWithPHPSerializedArraysAndRejectXXE(t *testing.T) {
	wxr := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:wp="http://wordpress.org/export/1.2/" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:dc="http://purl.org/dc/elements/1.1/">
<channel>
  <title>Legacy Magazine</title>
  <language>en</language>
  <item>
    <title>Hello WordPress</title>
    <dc:creator>alice</dc:creator>
    <wp:post_id>101</wp:post_id>
    <wp:post_name>hello-wordpress</wp:post_name>
    <wp:post_type>post</wp:post_type>
    <wp:status>publish</wp:status>
    <content:encoded><![CDATA[<!-- wp:paragraph --><p>Welcome!</p><!-- /wp:paragraph --><!-- wp:embed --><p>Embed</p><!-- /wp:embed -->]]></content:encoded>
    <category domain="category" nicename="news">News</category>
    <wp:postmeta>
      <wp:meta_key>tags_list</wp:meta_key>
      <wp:meta_value><![CDATA[a:2:{i:0;s:4:"news";i:1;s:5:"guide";}]]></wp:meta_value>
    </wp:postmeta>
    <wp:postmeta>
      <wp:meta_key>_price</wp:meta_key>
      <wp:meta_value>field_price</wp:meta_value>
    </wp:postmeta>
    <wp:postmeta>
      <wp:meta_key>bad_object</wp:meta_key>
      <wp:meta_value><![CDATA[O:8:"stdClass":0:{}]]></wp:meta_value>
    </wp:postmeta>
  </item>
</channel>
</rss>`

	snap, err := ParseSource([]byte(wxr))
	if err != nil {
		t.Fatal(err)
	}
	if snap.Installation != "Legacy Magazine" || len(snap.Posts) != 1 {
		t.Fatalf("unexpected WXR snapshot: %+v", snap)
	}
	post := snap.Posts[0]
	tags, ok := post.Meta["tags_list"].([]any)
	if !ok || len(tags) != 2 || tags[0] != "news" || tags[1] != "guide" {
		t.Fatalf("expected decoded PHP array, got %#v", post.Meta["tags_list"])
	}
	if rawObj, ok := post.Meta["bad_object"].(string); !ok || rawObj != `O:8:"stdClass":0:{}` {
		t.Fatalf("expected PHP object to stay raw string, got %#v", post.Meta["bad_object"])
	}
	inv := BuildInventory(snap)
	if len(inv.Warnings) < 2 {
		t.Fatalf("expected WXR coverage + unsupported wp:embed warnings, got %+v", inv.Warnings)
	}

	xxe := `<?xml version="1.0"?><!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><rss><channel><item><title>&xxe;</title></item></channel></rss>`
	if _, err := ParseSource([]byte(xxe)); err == nil {
		t.Fatal("expected XXE DOCTYPE payload to be rejected")
	}
}
