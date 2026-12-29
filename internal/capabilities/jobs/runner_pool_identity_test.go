package jobs

import (
	"fmt"
	"testing"
)

// Dedicated lanes used to restart worker numbering at <host>_<pid>_1, so the
// general, interactive and extraction pools shared broker identities. That
// makes lease/session attribution ambiguous and can render the non-YouTube
// lanes unable to keep their own claims.
func TestRunnerPoolWorkerIDsAreDisjoint(t *testing.T) {
	pools := map[string][]*Worker{
		"general":     NewRunner(nil, nil, nil, RunnerConfig{Workers: 3, PoolID: "general"}).buildWorkers(),
		"interactive": NewRunner(nil, nil, nil, RunnerConfig{Workers: 2, PoolID: "interactive"}).buildWorkers(),
		"extract":     NewRunner(nil, nil, nil, RunnerConfig{Workers: 2, PoolID: "youtube-extract"}).buildWorkers(),
	}
	owner := make(map[string]string)
	for pool, workers := range pools {
		for _, w := range workers {
			if prev, exists := owner[w.id]; exists {
				t.Fatalf("worker ID %q used by both %s and %s", w.id, prev, pool)
			}
			owner[w.id] = pool
		}
	}
}

func TestRunnerLegacyWorkerIDShapeIsPreserved(t *testing.T) {
	workers := NewRunner(nil, nil, nil, RunnerConfig{Workers: 1}).buildWorkers()
	want := fmt.Sprintf("%s_1", workerIDPrefix)
	if workers[0].id != want {
		t.Fatalf("worker ID = %q, want legacy %q", workers[0].id, want)
	}
}
