package authoring

import (
	"fmt"
	"sync"
	"testing"
)

func TestAuthoringCollabMergeConcurrency(t *testing.T) {
	base := map[string]string{
		"p1": "Intro paragraph",
		"p2": "Second paragraph",
		"p3": "Third paragraph",
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			curr := map[string]string{
				"p1": fmt.Sprintf("Intro updated by A-%d", idx),
				"p2": "Second paragraph",
				"p3": "Third paragraph",
			}
			incIndependent := map[string]string{
				"p1": "Intro paragraph",
				"p2": fmt.Sprintf("Second updated by B-%d", idx),
				"p3": "Third paragraph",
			}
			res := MergeParagraphEdits(base, curr, incIndependent)
			if !res.Converged {
				t.Errorf("goroutine %d: expected convergence for independent edits, got conflicts=%+v", idx, res.Conflicts)
			}
			if res.Merged["p1"] != curr["p1"] || res.Merged["p2"] != incIndependent["p2"] {
				t.Errorf("goroutine %d: unexpected merged result %+v", idx, res.Merged)
			}

			incConflict := map[string]string{
				"p1": fmt.Sprintf("Intro conflicting edit B-%d", idx),
				"p2": "Second paragraph",
				"p3": "Third paragraph",
			}
			conflictRes := MergeParagraphEdits(base, curr, incConflict)
			if conflictRes.Converged || len(conflictRes.Conflicts) != 1 || conflictRes.Conflicts[0].ParagraphKey != "p1" {
				t.Errorf("goroutine %d: expected explicit conflict on p1, got %+v", idx, conflictRes)
			}
		}(i)
	}
	wg.Wait()
}
