package wpmigrations

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/halowebid/halo-cms/models"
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

func TestSnapshotMediaPreview(t *testing.T) {
	source := `{"sites":[{"posts":[{"id":421,"type":"property","status":"publish"},{"id":422,"type":"property","status":"publish"}],"media_references":[{"id":94,"path":"property:421.rooms[0].photos[1]"},{"id":94,"path":"property:421.sections[2].image"}]}],"media_manifest":%s}`
	target := models.PostType{ID: "target", Key: "properties", ActiveID: "active"}
	mapping := MigrationMapping{Types: []TypeMappingRule{{SourcePostType: "property", TargetTypeID: "target"}}}
	for _, tc := range []struct {
		name, manifest, reason string
		errors                 int
	}{
		{"present", `{"attachments":[{"id":94,"path":"uploads/garden.synthetic","present":true}]}`, "", 0},
		{"missing", `{"attachments":[{"id":94,"present":false}]}`, "missing", 1},
		{"unknown", `{"attachments":[{"id":94}]}`, "unknown", 1},
		{"absent", `null`, "unknown", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, err := ParseSource([]byte(fmt.Sprintf(source, tc.manifest)))
			if err != nil {
				t.Fatal(err)
			}
			saved, err := json.Marshal(snap)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(saved, &snap); err != nil {
				t.Fatal(err)
			}
			report := PreviewMapping(snap, mapping, map[string]models.PostType{"target": target}, nil, nil)
			if report.ErrorCount != tc.errors || report.CreatedCount != 2-tc.errors {
				t.Fatalf("report: %+v", report)
			}
			if tc.reason != "" {
				if report.Records[0].Action != "error" || len(report.Records[0].Diagnostics) != 2 {
					t.Fatalf("record: %+v", report.Records[0])
				}
				for i, path := range []string{"property:421.rooms[0].photos[1]", "property:421.sections[2].image"} {
					diag := report.Records[0].Diagnostics[i]
					if !strings.Contains(diag, path) || !strings.Contains(diag, tc.reason) || !strings.Contains(diag, "94") {
						t.Fatalf("diagnostic: %s", diag)
					}
				}
				transformed := transformPost(snap, snap.Posts[0], mapping.Types[0], target, nil)
				if !transformed.FatalError {
					t.Fatal("execute must not import affected row")
				}
			}
		})
	}
}

func TestExcludedRowReportsMediaFindings(t *testing.T) {
	source := `{"sites":[{"posts":[{"id":421,"type":"property","status":"draft"}],"media_references":[{"id":94,"path":"property:421.image"}]}]}`
	snap, err := ParseSource([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	target := models.PostType{ID: "target", Key: "properties", ActiveID: "active"}
	mapping := MigrationMapping{Types: []TypeMappingRule{{SourcePostType: "property", TargetTypeID: "target", IncludeStatuses: []string{"publish"}}}}
	report := PreviewMapping(snap, mapping, map[string]models.PostType{"target": target}, nil, nil)
	if report.SkippedCount != 1 || len(report.Records[0].Diagnostics) != 2 || !strings.Contains(report.Records[0].Diagnostics[1], "property:421.image") {
		t.Fatalf("report: %+v", report)
	}
}

func TestSnapshotRejectsInvalidMedia(t *testing.T) {
	for _, source := range []string{
		`{"sites":[{"posts":[],"media_references":[{"id":1,"path":"property:1.image"}]}]}`,
		`{"sites":[{"posts":[{"id":1,"type":"property"}],"media_references":[{"id":0,"path":"property:1.image"}]}]}`,
		`{"sites":[{"posts":[]}],"media_manifest":{"attachments":[{"id":1},{"id":1}]}}`,
	} {
		if _, err := ParseSource([]byte(source)); err == nil {
			t.Fatalf("accepted invalid media: %s", source)
		}
	}
}
