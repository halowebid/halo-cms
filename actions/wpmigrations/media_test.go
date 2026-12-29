package wpmigrations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMediaInventoryFixture(t *testing.T) {
	fixture := filepath.Join("..", "..", "tests", "fixtures", "wordpress")
	data, err := os.ReadFile(filepath.Join(fixture, "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := ParseSource(data)
	if err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(fixture, "media.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest MediaManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(fixture, "variants.json"))
	if err != nil {
		t.Fatal(err)
	}
	var variants struct {
		MissingAsset struct {
			ID int `json:"missing_asset"`
		} `json:"missing-asset"`
	}
	if err := json.Unmarshal(data, &variants); err != nil {
		t.Fatal(err)
	}

	clean, err := InventoryMedia(snapshot, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if len(clean.Assets) != 2 || len(clean.Findings) != 0 {
		t.Fatalf("clean inventory: %+v", clean)
	}
	for i := range manifest.Attachments {
		if manifest.Attachments[i].ID == variants.MissingAsset.ID {
			present := false
			manifest.Attachments[i].Present = &present
		}
	}
	report, err := InventoryMedia(snapshot, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Assets) != 2 || len(report.Findings) != 2 {
		t.Fatalf("missing inventory: %+v", report)
	}
	for i, path := range []string{"property:421.rooms[0].photos[1]", "property:421.sections[2].image"} {
		finding := report.Findings[i]
		if finding.AttachmentID != 94 || finding.Placement != path || finding.Reason != "missing" {
			t.Fatalf("finding: %+v", finding)
		}
	}
	if len(report.Assets[1].Placements) != 2 {
		t.Fatalf("asset placements: %+v", report.Assets)
	}
}

func TestMediaInventoryUnknownAndDuplicateManifest(t *testing.T) {
	snapshot := NormalizedSnapshot{MediaReferences: []MediaReference{{ID: 94, Path: "property:421.image"}}}
	report, err := InventoryMedia(snapshot, MediaManifest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Assets) != 1 || len(report.Findings) != 1 || report.Findings[0].Reason != "unknown" {
		t.Fatalf("unknown inventory: %+v", report)
	}
	_, err = InventoryMedia(snapshot, MediaManifest{Attachments: []MediaAttachment{{ID: 94}, {ID: 94}}})
	if err == nil {
		t.Fatal("expected duplicate attachment IDs to fail")
	}
}
