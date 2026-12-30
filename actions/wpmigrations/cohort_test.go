package wpmigrations

import (
	"sync"
	"testing"
)

func TestCohortScheduling(t *testing.T) {
	unapproved, err := NewFixtureCohort(2, 1, []FixtureSite{{ID: "pilot", Source: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(unapproved.Launch()) != 0 {
		t.Fatal("unapproved pilot launched")
	}
	if _, err = NewFixtureCohort(0, 1, []FixtureSite{{ID: "pilot", Source: "src"}}); err == nil {
		t.Fatal("invalid limit accepted")
	}
	cohort, err := NewFixtureCohort(2, 1, []FixtureSite{approvedSite("pilot", "a"), approvedSite("one", "a"), approvedSite("two", "b"), approvedSite("waiting", "a")})
	if err != nil {
		t.Fatal(err)
	}
	if got := cohort.Launch(); len(got) != 1 || got[0] != "pilot" {
		t.Fatalf("pilot launch: %v", got)
	}
	if err = cohort.Finish("pilot", "verified"); err != nil {
		t.Fatal(err)
	}
	if got := cohort.Launch(); len(got) != 2 {
		t.Fatalf("independent sites not launched: %v", got)
	}
	if err = cohort.Finish("one", "blocked"); err != nil {
		t.Fatal(err)
	}
	if err = cohort.Finish("two", "verified"); err != nil {
		t.Fatal(err)
	}
	cohort.PauseSharedFault()
	if got := cohort.Launch(); len(got) != 0 {
		t.Fatalf("paused cohort launched: %v", got)
	}
	if err = cohort.Finish("one", "verified"); err == nil {
		t.Fatal("non-running site finished")
	}
}

func approvedSite(id, source string) FixtureSite {
	return FixtureSite{ID: id, Source: source, ReviewID: "review-" + id, Approval: ReconciliationReport{SiteID: id, ReviewID: "review-" + id, ReadyForCutover: true, ReviewApproved: true}}
}
func TestCohortRejectsCrossSiteAndStaleReview(t *testing.T) {
	pilot := approvedSite("pilot", "a")
	for _, other := range []FixtureSite{approvedSite("other", "a"), approvedSite("pilot", "a")} {
		other.ReviewID = "new"
		other.Approval = pilot.Approval
		if other.ID != "pilot" {
			other.ReviewID = pilot.ReviewID
		}
		cohort, err := NewFixtureCohort(2, 1, []FixtureSite{other})
		if err != nil {
			t.Fatal(err)
		}
		if len(cohort.Launch()) != 0 {
			t.Fatal("launched a stale or foreign review")
		}
	}
}
func TestCohortConcurrentLaunch(t *testing.T) {
	c, err := NewFixtureCohort(2, 1, []FixtureSite{approvedSite("pilot", "a"), approvedSite("one", "a"), approvedSite("two", "a"), approvedSite("three", "b"), approvedSite("four", "c")})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Launch()) != 1 {
		t.Fatal("pilot did not start")
	}
	if err := c.Finish("pilot", "verified"); err != nil {
		t.Fatal(err)
	}
	launched := make(chan string, 32)
	var workers sync.WaitGroup
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for _, id := range c.Launch() {
				launched <- id
			}
		}()
	}
	workers.Wait()
	close(launched)
	if len(launched) != 2 || <-launched != "one" || <-launched != "three" {
		t.Fatal("concurrency limits did not hold")
	}
}
