package jobs

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	timeutil "github.com/Marcuss-ops/PipelineGen/pkg/timeutil"
)

// seedRunningTypedJob inserts a RUNNING row with an explicit started_at so a
// test can place an interactive job in the past (the stale-generate guard).
func seedRunningTypedJob(t *testing.T, db *sql.DB, id, jobType string, startedAgo time.Duration) {
	t.Helper()
	now := time.Now().UTC()
	created := timeutil.FormatRFC3339(now.Add(-startedAgo))
	started := timeutil.FormatRFC3339(now.Add(-startedAgo))
	if _, err := db.ExecContext(context.Background(),
		`INSERT INTO jobs (id, type, status, priority, payload_json, created_at, updated_at, started_at, revision)
		 VALUES (?, ?, 'RUNNING', 100, '{}', ?, ?, ?, 1)`,
		id, jobType, created, created, started); err != nil {
		t.Fatalf("seed running job %s: %v", id, err)
	}
}

// TestClaimNextDefersBackgroundJobsWhileGenerateRuns pins the Ticket 09
// contract: a RUNNING script.generate owns the host's CPU/Ollama/translator
// pools, so the feeder lane must not claim asset.text.materialize (or
// system.cleanup) until it finishes. Before this guard, 177 nine-language
// materialize jobs ran beside one generate and drove TTS to 92 s/chunk.
func TestClaimNextDefersBackgroundJobsWhileGenerateRuns(t *testing.T) {
	db := newBrokerTestDB(t)
	store := NewSQLiteStore(db, zap.NewNop())
	ctx := context.Background()

	seedRunningTypedJob(t, db, "job-generate-running", job.TypeScriptGenerate, 0)
	seedAgedQueuedJob(t, db, "job-materialize", job.TypeAssetTextMaterialize, 0, 0, "{}")
	seedAgedQueuedJob(t, db, "job-cleanup", job.TypeSystemCleanup, 0, 0, "{}")

	for _, types := range [][]string{
		{job.TypeAssetTextMaterialize},
		{job.TypeSystemCleanup},
		nil, // the general pool must also skip the contended types
	} {
		claimed, err := store.ClaimNext(ctx, "worker-deferral", time.Minute, types)
		if err != nil {
			t.Fatalf("ClaimNext(%v): %v", types, err)
		}
		if claimed != nil {
			t.Fatalf("ClaimNext(%v) = %s, want nil while script.generate is RUNNING", types, claimed.ID)
		}
	}

	// The interactive lane is not affected by its own RUNNING job.
	seedAgedQueuedJob(t, db, "job-generate-item", job.TypeScriptGenerateItem, 50, 0, "{}")
	claimed, err := store.ClaimNext(ctx, "worker-interactive", time.Minute, []string{job.TypeScriptGenerateItem})
	if err != nil {
		t.Fatalf("ClaimNext(script.generate_item): %v", err)
	}
	if claimed == nil || claimed.ID != "job-generate-item" {
		t.Fatalf("ClaimNext(script.generate_item) = %+v, want job-generate-item", claimed)
	}

	// Once the interactive run is terminal, the feeder lane resumes.
	if _, err := db.ExecContext(ctx,
		`UPDATE jobs SET status = 'SUCCEEDED'
		 WHERE id IN ('job-generate-running', 'job-generate-item')`); err != nil {
		t.Fatalf("complete generate: %v", err)
	}
	claimed, err = store.ClaimNext(ctx, "worker-deferral", time.Minute, []string{job.TypeAssetTextMaterialize})
	if err != nil {
		t.Fatalf("ClaimNext after generate finished: %v", err)
	}
	if claimed == nil || claimed.ID != "job-materialize" {
		t.Fatalf("ClaimNext after generate finished = %+v, want job-materialize", claimed)
	}
}

// TestClaimNextStaleGenerateDoesNotStarveBackgroundJobs pins the bounded
// deferral: a generate that has been RUNNING for longer than a full long-form
// run must not hold the feeder lane forever.
func TestClaimNextStaleGenerateDoesNotStarveBackgroundJobs(t *testing.T) {
	db := newBrokerTestDB(t)
	store := NewSQLiteStore(db, zap.NewNop())
	ctx := context.Background()

	seedRunningTypedJob(t, db, "job-generate-stale", job.TypeScriptGenerate, 2*time.Hour)
	seedAgedQueuedJob(t, db, "job-materialize", job.TypeAssetTextMaterialize, 0, 0, "{}")

	claimed, err := store.ClaimNext(ctx, "worker-stale", time.Minute, []string{job.TypeAssetTextMaterialize})
	if err != nil {
		t.Fatalf("ClaimNext: %v", err)
	}
	if claimed == nil || claimed.ID != "job-materialize" {
		t.Fatalf("ClaimNext = %+v, want job-materialize (a 2h-old generate must not defer the feeder lane)", claimed)
	}
}

// TestClaimNextKeepsUnrelatedTypesClaimableWhileGenerateRuns proves the guard
// is scoped to the contended background types: the general pool still takes
// unrelated work.
func TestClaimNextKeepsUnrelatedTypesClaimableWhileGenerateRuns(t *testing.T) {
	db := newBrokerTestDB(t)
	store := NewSQLiteStore(db, zap.NewNop())
	ctx := context.Background()

	seedRunningTypedJob(t, db, "job-generate-running", job.TypeScriptGenerate, 0)
	seedAgedQueuedJob(t, db, "job-materialize", job.TypeAssetTextMaterialize, 0, 0, "{}")
	seedAgedQueuedJob(t, db, "job-image", job.TypeImageGenerateGoogle, 0, 0, "{}")

	claimed, err := store.ClaimNext(ctx, "worker-general", time.Minute, nil)
	if err != nil {
		t.Fatalf("ClaimNext: %v", err)
	}
	if claimed == nil || claimed.ID != "job-image" {
		t.Fatalf("ClaimNext = %+v, want job-image (unrelated work stays claimable)", claimed)
	}
}
