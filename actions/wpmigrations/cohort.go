package wpmigrations

import (
	"fmt"
	"github.com/halowebid/halo-cms/models"
	"slices"
	"sync"
)

type FixtureSite struct {
	ID       string
	Source   string
	ReviewID string
	Approval ReconciliationReport
	Status   string
}

// FixtureCohort is a local, in-memory scheduling simulation.
type FixtureCohort struct {
	mu           sync.Mutex
	sites        []FixtureSite
	maxRunning   int
	maxPerSource int
	paused       bool
}

func NewFixtureCohort(maxRunning, maxPerSource int, sites []FixtureSite) (*FixtureCohort, error) {
	if maxRunning < 1 || maxPerSource < 1 || len(sites) == 0 {
		return nil, invalid("A pilot and positive concurrency limits are required.")
	}
	seen := make(map[string]bool)
	copy := slices.Clone(sites)
	for i := range copy {
		if copy[i].ID == "" || copy[i].Source == "" || seen[copy[i].ID] || copy[i].Status != "" {
			return nil, invalid("Sites must have unique IDs, sources and no initial status.")
		}
		seen[copy[i].ID] = true
		copy[i].Status = "queued"
	}
	return &FixtureCohort{sites: copy, maxRunning: maxRunning, maxPerSource: maxPerSource}, nil
}

func (cohort *FixtureCohort) Launch() []string {
	cohort.mu.Lock()
	defer cohort.mu.Unlock()
	if cohort.paused || len(cohort.sites) == 0 || cohort.maxRunning < 1 || cohort.maxPerSource < 1 {
		return nil
	}
	running := 0
	bySource := make(map[string]int)
	for _, site := range cohort.sites {
		if site.Status == "running" {
			running++
			bySource[site.Source]++
		}
	}
	var launched []string
	for i := range cohort.sites {
		site := &cohort.sites[i]
		if i > 0 && cohort.sites[0].Status != "verified" && cohort.sites[0].Status != "live" {
			break
		}
		if site.Status != "queued" || site.ReviewID == "" || site.Approval.SiteID != site.ID || site.Approval.ReviewID != site.ReviewID || !site.Approval.ReadyForCutover || !site.Approval.ReviewApproved || running >= cohort.maxRunning || bySource[site.Source] >= cohort.maxPerSource {
			continue
		}
		site.Status = "running"
		running++
		bySource[site.Source]++
		launched = append(launched, site.ID)
	}
	return launched
}

func (cohort *FixtureCohort) Finish(id, status string) error {
	cohort.mu.Lock()
	defer cohort.mu.Unlock()
	if status != "verified" && status != "blocked" && status != "live" {
		return invalid("Invalid fixture outcome.")
	}
	for i := range cohort.sites {
		if cohort.sites[i].ID == id && cohort.sites[i].Status == "running" {
			cohort.sites[i].Status = status
			return nil
		}
	}
	return fmt.Errorf("%w: site is not running", models.ErrInvalid)
}

func (cohort *FixtureCohort) PauseSharedFault() {
	cohort.mu.Lock()
	defer cohort.mu.Unlock()
	cohort.paused = true
}
