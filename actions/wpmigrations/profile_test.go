package wpmigrations

import (
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestCohortProfile(t *testing.T) {
	pilot := NormalizedSnapshot{Plugins: []string{"acf"}, Posts: []NormalizedPost{{ID: "1", Type: "post", Status: "publish", Meta: map[string]any{"old_key": "x"}}}}
	targets := map[string]models.PostType{"type": {ID: "type", ActiveID: "rev", Fields: []models.Field{{ID: "field", Label: "Field", Kind: "text"}}}}
	mapping := MigrationMapping{Types: []TypeMappingRule{{SourcePostType: "post", TargetTypeID: "type", Fields: []FieldMappingRule{{SourcePath: "meta.old_key", DestinationFieldID: "field", Transform: "copy"}}}}}
	profile, err := newProfile("profile", pilot, mapping)
	if err != nil {
		t.Fatal(err)
	}
	forkPreview := func(id string, snapshot NormalizedSnapshot, mapping MigrationMapping, targets map[string]models.PostType) (ProfilePreview, error) {
		plan := migrationPlan{site: siteRow{ID: id}, snapshot: snapshot, mapping: mapping, targets: targets}
		if err := plan.refreshPreview(); err != nil {
			return ProfilePreview{}, err
		}
		return profile.fork(plan)
	}
	if _, err = forkPreview("site", pilot, mapping, targets); err == nil {
		t.Fatal("unapproved pilot must not permit fork")
	}
	profile.approvedReview = "approved"
	site := pilot
	site.Posts = []NormalizedPost{{ID: "1", Type: "post", Status: "publish", Meta: map[string]any{"new_key": "x"}}}
	if _, err = forkPreview("site", site, mapping, targets); err == nil {
		t.Fatal("missing source key accepted")
	}
	override := MigrationMapping{Types: []TypeMappingRule{{SourcePostType: "post", TargetTypeID: "type", Fields: []FieldMappingRule{{SourcePath: "meta.new_key", DestinationFieldID: "field", Transform: "copy"}}}}}
	fork, err := forkPreview("site", site, override, targets)
	if err != nil {
		t.Fatal(err)
	}
	if fork.Compatibility != "override" || fork.Report.TotalRecords != 1 {
		t.Fatalf("bad fork: %+v", fork)
	}
	if mapping.Types[0].Fields[0].SourcePath != "meta.old_key" {
		t.Fatal("profile mapping mutated")
	}
	exact, err := forkPreview("pilot-copy", pilot, mapping, targets)
	if err != nil || exact.Compatibility != "exact" {
		t.Fatalf("exact match: %+v %v", exact, err)
	}
	different := pilot
	different.Plugins = []string{"other"}
	if _, err := forkPreview("changed", different, mapping, targets); err == nil {
		t.Fatal("changed fingerprint accepted without override")
	}
}
