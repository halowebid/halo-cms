package wpmigrations

import (
	"cmp"
	"context"
	"encoding/json"
	"reflect"
	"slices"
)

type migrationProfile struct {
	ID             string
	Fingerprint    string
	Mapping        MigrationMapping
	approvedReview string
}

type ProfilePreview struct {
	SiteID        string           `json:"siteId"`
	PilotReviewID string           `json:"pilotReviewId"`
	Compatibility string           `json:"compatibility"`
	Mapping       MigrationMapping `json:"mapping"`
	Report        MigrationReport  `json:"report"`
}

func profileFingerprint(snapshot NormalizedSnapshot) (string, error) {
	inventory := BuildInventory(snapshot)
	type sourceType struct {
		Name string
		Keys []string
	}
	type sourceTable struct {
		Name    string
		Columns []string
	}
	types := make([]sourceType, 0, len(inventory.PostTypes))
	for _, source := range inventory.PostTypes {
		keys := slices.Clone(source.MetaKeys)
		slices.Sort(keys)
		types = append(types, sourceType{source.PostType, keys})
	}
	slices.SortFunc(types, func(a, b sourceType) int { return cmp.Compare(a.Name, b.Name) })
	tables := make([]sourceTable, 0, len(inventory.CustomTables))
	for _, table := range inventory.CustomTables {
		columns := slices.Clone(table.Columns)
		slices.Sort(columns)
		tables = append(tables, sourceTable{table.Name, columns})
	}
	slices.SortFunc(tables, func(a, b sourceTable) int { return cmp.Compare(a.Name, b.Name) })
	plugins := slices.Clone(inventory.Plugins)
	slices.Sort(plugins)
	keys := slices.Clone(inventory.ACFFieldKeys)
	slices.Sort(keys)
	data, err := json.Marshal(struct {
		Types   []sourceType
		Tables  []sourceTable
		Plugins []string
		Keys    []string
	}{types, tables, plugins, keys})
	return string(data), err
}

func cloneProfileMapping(mapping MigrationMapping) (MigrationMapping, error) {
	data, err := json.Marshal(mapping)
	if err != nil {
		return MigrationMapping{}, err
	}
	var copy MigrationMapping
	err = json.Unmarshal(data, &copy)
	return copy, err
}

func newProfile(id string, pilot NormalizedSnapshot, mapping MigrationMapping) (migrationProfile, error) {
	if id == "" || len(mapping.Types) == 0 {
		return migrationProfile{}, invalid("A profile and mapping are required.")
	}
	fingerprint, err := profileFingerprint(pilot)
	if err != nil {
		return migrationProfile{}, err
	}
	copy, err := cloneProfileMapping(mapping)
	if err != nil {
		return migrationProfile{}, err
	}
	return migrationProfile{ID: id, Fingerprint: fingerprint, Mapping: copy}, nil
}

func (profile migrationProfile) fork(destination migrationPlan) (ProfilePreview, error) {
	siteID, snapshot, mapping, targets := destination.site.ID, destination.snapshot, destination.mapping, destination.targets
	if siteID == "" || profile.approvedReview == "" || profile.ID == "" || len(mapping.Types) == 0 {
		return ProfilePreview{}, invalid("An approved pilot, site and mapping are required.")
	}
	inventory, err := json.Marshal(BuildInventory(snapshot))
	if err != nil {
		return ProfilePreview{}, err
	}
	for _, rule := range mapping.Types {
		if rule.TargetTypeID == "" || targets[rule.TargetTypeID].ActiveID == "" {
			return ProfilePreview{}, invalid("An active destination is required for each source type.")
		}
	}
	if err := validateMapping(mapping, string(inventory), targets); err != nil {
		return ProfilePreview{}, err
	}
	fingerprint, err := profileFingerprint(snapshot)
	if err != nil {
		return ProfilePreview{}, err
	}
	copy, err := cloneProfileMapping(mapping)
	if err != nil {
		return ProfilePreview{}, err
	}
	report := destination.preview
	if report.TotalRecords == report.ExcludedCount || report.ErrorCount != 0 {
		return ProfilePreview{}, invalid("The destination preview has missing or invalid records.")
	}
	compatibility := "override"
	if reflect.DeepEqual(mapping, profile.Mapping) {
		if fingerprint != profile.Fingerprint {
			return ProfilePreview{}, invalid("The source fingerprint changed; review an override first.")
		}
		compatibility = "exact"
	}
	return ProfilePreview{SiteID: siteID, PilotReviewID: profile.approvedReview, Compatibility: compatibility, Mapping: copy, Report: report}, nil
}

// Compare the saved destination mapping without reusing the pilot's import approval.
func CompareProfile(ctx context.Context, pilotID, siteID string) (ProfilePreview, error) {
	if pilotID == siteID {
		return ProfilePreview{}, ErrRehearsalConflict
	}
	pilot, err := loadPlan(ctx, pilotID)
	if err != nil {
		return ProfilePreview{}, err
	}
	if pilot.site.ReviewRoundID == "" {
		return ProfilePreview{}, ErrRehearsalConflict
	}
	report, err := ReconcileSite(ctx, pilotID)
	if err != nil {
		return ProfilePreview{}, err
	}
	if !report.ReviewApproved {
		return ProfilePreview{}, ErrRehearsalConflict
	}
	drill, err := LoadRehearsal(ctx, pilotID, pilot.site.ReviewRoundID)
	if err != nil {
		return ProfilePreview{}, err
	}
	if drill.State != "closed" || drill.ReviewID != report.ReviewID {
		return ProfilePreview{}, ErrRehearsalConflict
	}
	profile, err := newProfile(pilotID, pilot.snapshot, pilot.mapping)
	if err != nil {
		return ProfilePreview{}, err
	}
	profile.approvedReview = report.ReviewID
	destination, err := loadPlan(ctx, siteID)
	if err != nil {
		return ProfilePreview{}, err
	}
	return profile.fork(destination)
}
