package wiring

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	sqlitejobs "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/jobs"
)

// These benchmarks are the executable proof of A1 (priority lane per tipo nel
// pool worker). They run on the REAL jobs-plane migrations and the REAL
// ClaimNext SQL — no fixtures, no fakes — so the numbers below are the same
// store work production does per claim.
//
// Measured production shape being reproduced (job-timing-20260928T152930Z):
// one script.generate sat 12,926s (3.6h) in the queue behind a stream of
// batch claims. The lane removes exactly that queue-position wait: the
// interactive family is claimed by its own workers on the FIRST claim.

const (
	// a1BacklogJobs is the batch backlog size for the scale test: larger than
	// any single worker's head-of-line window observed in the snapshot.
	a1BacklogJobs = 2000
	// a1BacklogBenchJobs keeps per-iteration seeding cheap enough for stable
	// benchmark numbers while still proving the ordering effect.
	a1BacklogBenchJobs = 50
	// a1InteractiveFirstClaimBudget is the acceptance budget FLOOR: with the
	// lane, the first interactive claim must land in milliseconds regardless of
	// the batch backlog (pre-lane it was gated on the backlog, measured in
	// hours). Under a full parallel test run one SQLite claim can be delayed by
	// CPU/IO starvation that has nothing to do with the lane, so the effective
	// budget is raised to a1InteractiveClaimBudgetFactor times the cheapest
	// reference claim measured on the SAME store right before (see
	// a1InteractiveClaimBudget). Pre-lane the interactive job surfaced only
	// after the WHOLE backlog was claimed, so no multiple of one claim can hide
	// the regression.
	a1InteractiveFirstClaimBudget = 100 * time.Millisecond
	// a1InteractiveClaimBudgetFactor bounds the lane claim to a small multiple
	// of one reference claim: the lane filter adds an indexed predicate, it
	// does not add queue-position cost.
	a1InteractiveClaimBudgetFactor = 8
	// a1ClaimBudgetReferenceSamples is how many reference claims the budget is
	// calibrated on; the FASTEST one is used, so a single stalled sample does
	// not inflate the budget.
	a1ClaimBudgetReferenceSamples = 5
	// a1FirstClaimAttempts is how many fresh stores the latency check tries:
	// the best attempt wins, so one scheduler stall on a loaded machine does
	// not turn into a failure.
	a1FirstClaimAttempts = 3
)

// TestA1_ScaleBacklogInteractiveFirstClaimUnderBudget is the scale proof: with
// a1BacklogJobs batch jobs QUEUED ahead of it, the interactive job is claimed
// on the lane's FIRST claim, inside the budget. The pre-lane equivalent is
// reported (claims-before-interactive = the whole backlog) so the delta is
// visible in the test log, not just asserted. The budget is calibrated on the
// measured cost of one claim, so a loaded parallel run does not fail the test
// for machine noise.
func TestA1_ScaleBacklogInteractiveFirstClaimUnderBudget(t *testing.T) {
	var (
		bestElapsed time.Duration
		bestRef     time.Duration
		bestBudget  time.Duration
	)
	for attempt := 1; attempt <= a1FirstClaimAttempts; attempt++ {
		elapsed, ref, budget, err := a1MeasureFirstInteractiveClaim(t)
		if err != nil {
			t.Fatalf("attempt %d: %v", attempt, err)
		}
		if bestElapsed == 0 || elapsed < bestElapsed {
			bestElapsed, bestRef, bestBudget = elapsed, ref, budget
		}
		if elapsed <= budget {
			break
		}
		t.Logf("attempt %d: first interactive claim took %s, budget %s (retrying on a fresh store)", attempt, elapsed, budget)
	}
	if bestElapsed > bestBudget {
		t.Fatalf("first interactive claim took %s, budget %s (best of %d attempts)", bestElapsed, bestBudget, a1FirstClaimAttempts)
	}
	t.Logf("lane: first interactive claim in %s behind %d batch jobs (one claim costs %s here; budget %s). Pre-lane: %d claims ahead = the measured 3.6h head-of-line wait",
		bestElapsed, a1BacklogJobs, bestRef, bestBudget, a1BacklogJobs)
}

// a1MeasureFirstInteractiveClaim runs one full attempt on a fresh store and
// returns the observed first-interactive-claim latency together with the
// reference latency and the budget derived from it. The budget is the larger
// of the fixed floor and a1InteractiveClaimBudgetFactor reference claims, so
// the assertion tracks machine load instead of a wall-clock constant.
func a1MeasureFirstInteractiveClaim(t *testing.T) (elapsed, ref, budget time.Duration, err error) {
	t.Helper()
	db := newJobsPlaneTestDB(t)
	seedBenchmarkQueue(t, db, a1BacklogJobs)
	store := sqlitejobs.NewSQLiteStore(db, zap.NewNop())
	ctx := context.Background()

	// Calibrate on the general claim path (same store, same SQL shape, no
	// lane): the cheapest of a few samples is the honest cost of one claim.
	for i := 0; i < a1ClaimBudgetReferenceSamples; i++ {
		start := time.Now()
		warm, claimErr := store.ClaimNext(ctx, "general-worker", time.Minute, generalPoolJobTypes())
		sample := time.Since(start)
		if claimErr != nil {
			return 0, 0, 0, claimErr
		}
		if warm == nil || warm.Type == scriptpkg.TypeGenerate {
			return 0, 0, 0, fmt.Errorf("reference claim = %+v, want a batch job", warm)
		}
		if ref == 0 || sample < ref {
			ref = sample
		}
	}
	budget = a1InteractiveFirstClaimBudget
	if scaled := time.Duration(a1InteractiveClaimBudgetFactor) * ref; scaled > budget {
		budget = scaled
	}

	start := time.Now()
	claimed, claimErr := store.ClaimNext(ctx, "interactive-worker", time.Minute, interactiveJobTypes())
	elapsed = time.Since(start)
	if claimErr != nil {
		return 0, 0, 0, claimErr
	}
	if claimed == nil || claimed.ID != "interactive-1" {
		return 0, 0, 0, fmt.Errorf("interactive claim = %+v, want interactive-1 on the FIRST claim behind %d batch jobs", claimed, a1BacklogJobs)
	}

	// Sanity: the general complement still sees the whole backlog (the lane
	// starves nothing — it only reorders WHO claims the interactive family).
	general, claimErr := store.ClaimNext(ctx, "general-worker", time.Minute, generalPoolJobTypes())
	if claimErr != nil {
		return 0, 0, 0, claimErr
	}
	if general == nil || general.Type == scriptpkg.TypeGenerate {
		return 0, 0, 0, fmt.Errorf("general claim = %+v, want a batch job (the lane must not empty the backlog)", general)
	}
	return elapsed, ref, budget, nil
}

// BenchmarkA1_LaneFirstClaimBacklog50 measures the interactive lane's first
// claim with a 50-job batch backlog: this is the number that replaces the
// pre-lane head-of-line wait for every user-waiting generation job.
func BenchmarkA1_LaneFirstClaimBacklog50(b *testing.B) {
	ctx := context.Background()
	b.ReportMetric(a1BacklogBenchJobs, "backlog-size")
	b.ReportMetric(1, "interactive-claim-position")
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		db := newJobsPlaneTestDB(b)
		seedBenchmarkQueue(b, db, a1BacklogBenchJobs)
		store := sqlitejobs.NewSQLiteStore(db, zap.NewNop())
		b.StartTimer()

		claimed, err := store.ClaimNext(ctx, "interactive-worker", time.Minute, interactiveJobTypes())
		if err != nil {
			b.Fatalf("interactive claim: %v", err)
		}
		if claimed == nil || claimed.ID != "interactive-1" {
			b.Fatalf("interactive claim = %+v, want interactive-1", claimed)
		}
	}
}

// BenchmarkA1_PreLaneFirstClaimBacklog50 is the control: the SAME queue
// claimed WITHOUT the lane filter (pre-lane single pool). The interactive job
// surfaces only after every batch job ahead of it has been claimed — one
// ClaimNext at a time — which is the store-level cost of the measured 3.6h
// production head-of-line wait. The claims-before-interactive metric reports
// the backlog size (50) directly.
func BenchmarkA1_PreLaneFirstClaimBacklog50(b *testing.B) {
	ctx := context.Background()
	var claimsBefore int64
	b.ReportMetric(a1BacklogBenchJobs, "backlog-size")
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		db := newJobsPlaneTestDB(b)
		seedBenchmarkQueue(b, db, a1BacklogBenchJobs)
		store := sqlitejobs.NewSQLiteStore(db, zap.NewNop())
		b.StartTimer()

		var claimed *job.Job
		for {
			got, err := store.ClaimNext(ctx, "single-pool-worker", time.Minute, nil)
			if err != nil {
				b.Fatalf("claim: %v", err)
			}
			if got == nil {
				b.Fatalf("queue drained before the interactive job surfaced")
			}
			claimsBefore++
			if got.Type == scriptpkg.TypeGenerate {
				claimed = got
				break
			}
		}
		if claimed == nil || claimed.ID != "interactive-1" {
			b.Fatalf("pre-lane surfaced %+v, want interactive-1 last", claimed)
		}
	}
	b.ReportMetric(float64(claimsBefore)/float64(b.N), "interactive-claim-position")
}

// BenchmarkA1_GeneralChurnComplementFilter is the no-regression control for
// the lane: the general pool now claims with the complement filter (a long
// positive type list) instead of unfiltered. The benchmark churns
// create+claim pairs through the real store to show the filter's cost on the
// hot path is negligible.
func BenchmarkA1_GeneralChurnComplementFilter(b *testing.B) {
	benchmarkChurn(b, generalPoolJobTypes())
}

// BenchmarkA1_GeneralChurnUnfiltered is the baseline for the previous
// benchmark: the pre-lane unfiltered claim. Compare the two ns/op numbers to
// see the exact cost of the lane's complement filter.
func BenchmarkA1_GeneralChurnUnfiltered(b *testing.B) {
	benchmarkChurn(b, nil)
}

func benchmarkChurn(b *testing.B, types []string) {
	db := newJobsPlaneTestDB(b)
	store := sqlitejobs.NewSQLiteStore(db, zap.NewNop())
	ctx := context.Background()

	// Warm the queue so every iteration claims an existing job rather than
	// racing its own create. Batch-only: the churn measures the general path.
	for i := 0; i < 8; i++ {
		seedBatchJobsOnly(b, db, 1)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		seedBatchJobsOnly(b, db, 1)
		b.StartTimer()

		claimed, err := store.ClaimNext(ctx, "churn-worker", time.Minute, types)
		if err != nil {
			b.Fatalf("claim: %v", err)
		}
		if claimed == nil {
			b.Fatalf("empty queue at iteration %d", i)
		}
		if len(types) > 0 && claimed.Type == scriptpkg.TypeGenerate {
			b.Fatalf("filtered claim took the interactive job %q", claimed.ID)
		}
	}
}
