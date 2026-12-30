package wpmigrations

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSnapshotDeltaTracksChangesWithoutTimestamps(t *testing.T) {
	before := NormalizedSnapshot{Timezone: "UTC", Posts: []NormalizedPost{
		{ID: "1", Type: "post", Meta: map[string]any{"price": "1"}, Terms: map[string][]string{"category": {"old"}}},
		{ID: "2", Type: "post"},
	}, MediaManifest: MediaManifest{Attachments: []MediaAttachment{{ID: 4, Path: "old.jpg"}}}}
	after := NormalizedSnapshot{Timezone: "Asia/Jakarta", Posts: []NormalizedPost{
		{ID: "1", Type: "post", Meta: map[string]any{"price": "2"}, Terms: map[string][]string{"category": {"new"}}},
		{ID: "3", Type: "post"},
	}, MediaManifest: MediaManifest{Attachments: []MediaAttachment{{ID: 4, Path: "new.jpg"}, {ID: 5, Path: "added.jpg"}}}}
	report := SnapshotDelta(before, after)
	if !reflect.DeepEqual(report.PostsAdded, []DeltaPost{{Type: "post", ID: "3"}}) || !reflect.DeepEqual(report.PostsMissing, []DeltaPost{{Type: "post", ID: "2"}}) || !reflect.DeepEqual(report.PostsChanged, []DeltaPost{{Type: "post", ID: "1"}}) {
		t.Fatalf("post changes: %+v", report)
	}
	if !reflect.DeepEqual(report.MetadataChanged, []DeltaPost{{Type: "post", ID: "1"}}) || !reflect.DeepEqual(report.TermsChanged, []DeltaPost{{Type: "post", ID: "1"}}) || !reflect.DeepEqual(report.MediaAdded, []int{5}) || !reflect.DeepEqual(report.MediaChanged, []int{4}) || !reflect.DeepEqual(report.SettingsChanged, []string{"timezone"}) {
		t.Fatalf("missing non-timestamp changes: %+v", report)
	}
}

func TestSnapshotDeltaStableAndChangeOnly(t *testing.T) {
	before := NormalizedSnapshot{Posts: []NormalizedPost{{ID: "2", Type: "post"}, {ID: "1", Type: "post"}}, MediaManifest: MediaManifest{Attachments: []MediaAttachment{{ID: 3}, {ID: 1}}}}
	after := NormalizedSnapshot{Posts: []NormalizedPost{before.Posts[1], before.Posts[0]}, MediaManifest: MediaManifest{Attachments: []MediaAttachment{before.MediaManifest.Attachments[1], before.MediaManifest.Attachments[0]}}}
	report := SnapshotDelta(before, after)
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "{}" {
		t.Fatalf("unchanged snapshot: %s", raw)
	}
	before.MediaManifest.Attachments = append(before.MediaManifest.Attachments, MediaAttachment{ID: 8})
	report = SnapshotDelta(before, after)
	if !reflect.DeepEqual(report.MediaMissing, []int{8}) {
		t.Fatalf("missing media: %+v", report)
	}
}
