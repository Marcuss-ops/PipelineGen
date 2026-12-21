// Package scriptgeneration — runner_lifecycle_test.go covers the
// pure-domain lifecycle helpers from model.go: IsRunCompletable,
// ResumeFrom, StageIndex, Stage.IsTerminal, RetryDelay,
// ShouldRetry, ResolveDocsConfig. These are pure functions with
// no I/O and no goroutines — the lifecycle state-machine of the
// GenerationRun.
//
// godlike/06 SSOT invariants asserted:
//
//   - IsRunCompletable gates on (result != nil) ∧ (len(Scenes) > 0)
//     ∧ (every scene has text for every requested language) ∧
//     (every requested language has a document with ID and link).
//   - ResumeFrom maps terminal state to StageCompleted; FAILED +
//     non-empty FailedStage → that stage; RUNNING → CurrentStage;
//     PENDING → StageNormalizing; nil → StageNormalizing.
//   - StageIndex maps stage strings to a 0-based index 0..6 with
//     -1 for terminal/unknown.
//   - Stage.IsTerminal is true ONLY for StageCompleted + StageFailed.
//   - RetryDelay is exponential capped at 120s:
//     attempt 0→5s, 1→10s, 2→20s, 3→40s, 4→80s, 5+→120s.
//   - ShouldRetry requires Status FAILED | RUNNING ∧ AttemptCount
//     < MaxRetries ∧ NextRetryAt ≤ now (or nil).
//   - ResolveDocsConfig prefers the canonical Docs struct; falls
//     back to the deprecated DocsEnabled + DriveFolderID +
//     top-level Languages.
package scriptgeneration

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

func TestRenderSetSatisfiesExpectation(t *testing.T) {
	tests := []struct {
		name       string
		expected   int
		successful int
		failed     int
		want       bool
	}{
		{name: "exact render set", expected: 3, successful: 3, want: true},
		{name: "unexpected additional renders", expected: 3, successful: 6, want: false},
		{name: "missing render", expected: 3, successful: 2, want: false},
		{name: "any failed render", expected: 3, successful: 3, failed: 1, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderSetSatisfiesExpectation(tt.expected, tt.successful, tt.failed); got != tt.want {
				t.Fatalf("renderSetSatisfiesExpectation(%d, %d, %d) = %t, want %t", tt.expected, tt.successful, tt.failed, got, tt.want)
			}
		})
	}
}

// TestCertifyLocalizedRenderSetPrunesStaleFailures pins the r5 regression:
// 67 certified renders plus 4 failure receipts from an earlier attempt were
// counted as 67 successful + 4 failed, and the exact render-set gate rejected
// a run that had delivered every expected unit.
func TestCertifyLocalizedRenderSetPrunesStaleFailures(t *testing.T) {
	const expected = 67
	renders := make([]LocalizedRenderResult, 0, expected)
	for i := 0; i < expected; i++ {
		renders = append(renders, LocalizedRenderResult{
			SceneID:  fmt.Sprintf("scene-%02d", i),
			Language: "it",
			ClipID:   "clip",
		})
	}
	failures := make([]LocalizedRenderFailure, 0, 4)
	for i := 0; i < 4; i++ {
		failures = append(failures, LocalizedRenderFailure{
			SceneID:   renders[i].SceneID,
			Language:  renders[i].Language,
			ClipID:    renders[i].ClipID,
			ErrorCode: "RENDER_FAILED",
			Error:     "stale attempt before the successful retry",
		})
	}
	result := &GenerateResult{
		ExpectedRenderCount:     expected,
		LocalizedRenders:        renders,
		LocalizedRenderFailures: failures,
		RenderMetrics:           &RenderMetrics{},
	}

	actual, failed := certifyLocalizedRenderSet(result)
	if actual != expected || failed != 0 {
		t.Fatalf("certified set = %d successful / %d failed, want %d / 0", actual, failed, expected)
	}
	if len(result.LocalizedRenderFailures) != 0 {
		t.Fatalf("stale failures survived certification: %+v", result.LocalizedRenderFailures)
	}
	if !renderSetSatisfiesExpectation(expected, actual, failed) {
		t.Fatal("a fully certified run with stale failure receipts must pass the exact render-set gate")
	}
}

// TestCertifyLocalizedRenderSetKeepsRealFailure is the negative half: a unit
// that was never certified remains a failure, is counted once even if the
// checkpoint carries duplicate receipts, and still fails the gate.
func TestCertifyLocalizedRenderSetKeepsRealFailure(t *testing.T) {
	const expected = 67
	renders := make([]LocalizedRenderResult, 0, expected-1)
	for i := 0; i < expected-1; i++ {
		renders = append(renders, LocalizedRenderResult{
			SceneID:  fmt.Sprintf("scene-%02d", i),
			Language: "it",
			ClipID:   "clip",
		})
	}
	missing := LocalizedRenderFailure{
		SceneID:   fmt.Sprintf("scene-%02d", expected-1),
		Language:  "it",
		ClipID:    "clip",
		ErrorCode: "RENDER_FAILED",
		Error:     "chronon rejected the scene",
	}
	result := &GenerateResult{
		ExpectedRenderCount:     expected,
		LocalizedRenders:        renders,
		LocalizedRenderFailures: []LocalizedRenderFailure{missing, missing},
		RenderMetrics:           &RenderMetrics{},
	}

	actual, failed := certifyLocalizedRenderSet(result)
	if actual != expected-1 || failed != 1 {
		t.Fatalf("certified set = %d successful / %d failed, want %d / 1", actual, failed, expected-1)
	}
	if renderSetSatisfiesExpectation(expected, actual, failed) {
		t.Fatal("a run missing one real render must not pass the exact render-set gate")
	}
}

func TestResumeFrom(t *testing.T) {
	t.Run("nil run", func(t *testing.T) {
		assert.Equal(t, StageNormalizing, ResumeFrom(nil))
	})

	t.Run("completed run", func(t *testing.T) {
		run := &GenerationRun{Status: RunStatusCompleted}
		assert.Equal(t, StageCompleted, ResumeFrom(run))
	})

	t.Run("failed at GENERATING_SCENE_TEXT", func(t *testing.T) {
		run := &GenerationRun{
			Status:      RunStatusFailed,
			FailedStage: StageGeneratingSceneText,
		}
		assert.Equal(t, StageGeneratingSceneText, ResumeFrom(run))
	})

	t.Run("failed with empty stage falls back to NORMALIZING", func(t *testing.T) {
		run := &GenerationRun{
			Status:      RunStatusFailed,
			FailedStage: "",
		}
		assert.Equal(t, StageNormalizing, ResumeFrom(run))
	})

	t.Run("running at TRANSLATING_SCENES", func(t *testing.T) {
		run := &GenerationRun{
			Status:       RunStatusRunning,
			CurrentStage: StageTranslatingScenes,
		}
		assert.Equal(t, StageTranslatingScenes, ResumeFrom(run))
	})

	t.Run("pending run", func(t *testing.T) {
		run := &GenerationRun{
			Status: RunStatusPending,
		}
		assert.Equal(t, StageNormalizing, ResumeFrom(run))
	})
}

// TestFinalJobRetryReusesCompletedArtifacts pins the demolition of whole-job
// regeneration: a run whose final job failed resumes at the publish stage, so
// scene text, translation, voiceover and overlay compilation are all behind the
// resume point and must not run again. The retry only re-submits the final job
// with the artifacts already checkpointed.
func TestFinalJobRetryReusesCompletedArtifacts(t *testing.T) {
	run := &GenerationRun{Status: RunStatusFailed, FailedStage: StagePublishingDocuments}
	resumeIdx := StageIndex(ResumeFrom(run))
	if resumeIdx != StageIndex(StagePublishingDocuments) {
		t.Fatalf("resume index = %d, want publish stage %d", resumeIdx, StageIndex(StagePublishingDocuments))
	}
	for _, stage := range []Stage{
		StageNormalizing,
		StagePreflight,
		StageGeneratingSceneText,
		StageTranslatingScenes,
		StageGeneratingVoiceovers,
		StageCompilingAudio,
	} {
		if !stageSkipped(resumeIdx, stage) {
			t.Fatalf("stage %s would run again on a final-job retry", stage)
		}
	}
	if stageSkipped(resumeIdx, StagePublishingDocuments) {
		t.Fatal("the publish stage itself must run on a final-job retry")
	}
}

func TestStageIndex(t *testing.T) {
	assert.Equal(t, 0, StageIndex(StageNormalizing), "NORMALIZING should be index 0")
	assert.Equal(t, 1, StageIndex(StagePreflight))
	assert.Equal(t, 2, StageIndex(StageGeneratingSceneText))
	assert.Equal(t, 3, StageIndex(StageTranslatingScenes))
	assert.Equal(t, 4, StageIndex(StageGeneratingVoiceovers))
	assert.Equal(t, 5, StageIndex(StageCompilingAudio))
	assert.Equal(t, 6, StageIndex(StagePublishingDocuments))
	assert.Equal(t, -1, StageIndex(StageCompleted), "terminal stages should return -1")
	assert.Equal(t, -1, StageIndex(StageFailed), "terminal stages should return -1")
	assert.Equal(t, -1, StageIndex("UNKNOWN"), "unknown stage should return -1")
}

func TestStageIsTerminal(t *testing.T) {
	assert.True(t, StageCompleted.IsTerminal(), "COMPLETED should be terminal")
	assert.True(t, StageFailed.IsTerminal(), "FAILED should be terminal")
	assert.False(t, StageNormalizing.IsTerminal(), "NORMALIZING should not be terminal")
	assert.False(t, StageGeneratingSceneText.IsTerminal())
	assert.False(t, StageTranslatingScenes.IsTerminal())
	assert.False(t, StageGeneratingVoiceovers.IsTerminal())
	assert.False(t, StageCompilingAudio.IsTerminal())
	assert.False(t, StagePublishingDocuments.IsTerminal())
}

func TestRetryDelay(t *testing.T) {
	assert.Equal(t, 5*time.Second, RetryDelay(0), "attempt 0: 5s base delay")
	assert.Equal(t, 10*time.Second, RetryDelay(1), "attempt 1: 10s")
	assert.Equal(t, 20*time.Second, RetryDelay(2), "attempt 2: 20s")
	assert.Equal(t, 40*time.Second, RetryDelay(3), "attempt 3: 40s")
	assert.Equal(t, 80*time.Second, RetryDelay(4), "attempt 4: 80s")
	assert.Equal(t, 120*time.Second, RetryDelay(5), "attempt 5: capped at 120s")
	assert.Equal(t, 120*time.Second, RetryDelay(10), "attempt 10: capped at 120s")
}

func TestFailRunWithRetryUsesThreeTotalExecutions(t *testing.T) {
	runner, repo, _, _, _, _ := newTestRunner()
	runID := "run-three-total-executions"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Status: RunStatusRunning, CurrentStage: StageRenderingVideo, AttemptCount: MaxRetries - 1,
	}))

	runner.failRunWithRetry(context.Background(), runID, StageRenderingVideo,
		&retry.TransientInfrastructureError{Err: errors.New("renderer transient failure")})

	failed, err := repo.Get(context.Background(), runID)
	require.NoError(t, err)
	require.Equal(t, MaxRetries, failed.AttemptCount)
	require.Nil(t, failed.NextRetryAt, "the third failed execution is terminal")
}

func TestShouldRetry(t *testing.T) {
	t.Run("permanent provider preflight failure has no retry schedule", func(t *testing.T) {
		result := PreflightResult{Failures: []PreflightFailure{{
			Category: "vidrush_provider", AssetID: "image_generation", Detail: "provider not registered",
		}}}
		runner, repo, _, _, _, _ := newTestRunner()
		runID := "run-permanent-provider-preflight"
		require.NoError(t, repo.Create(context.Background(), &GenerationRun{
			ID: runID, Status: RunStatusRunning, CurrentStage: StagePreflight,
		}))

		runner.failRunWithRetry(context.Background(), runID, StagePreflight, result.AsError())

		failed, err := repo.Get(context.Background(), runID)
		require.NoError(t, err)
		require.Equal(t, RunStatusFailed, failed.Status)
		require.Equal(t, "MEDIA_PREFLIGHT_FAILED", failed.ErrorCode)
		require.Nil(t, failed.NextRetryAt)
		require.Equal(t, 1, failed.AttemptCount)
	})

	future := time.Now().Add(1 * time.Hour)
	past := time.Now().Add(-1 * time.Hour)

	t.Run("nil run", func(t *testing.T) {
		assert.False(t, ShouldRetry(nil))
	})

	t.Run("completed run", func(t *testing.T) {
		run := &GenerationRun{Status: RunStatusCompleted}
		assert.False(t, ShouldRetry(run))
	})

	t.Run("max retries exhausted", func(t *testing.T) {
		run := &GenerationRun{
			Status:       RunStatusFailed,
			AttemptCount: MaxRetries,
		}
		assert.False(t, ShouldRetry(run))
	})

	t.Run("retry in future not yet", func(t *testing.T) {
		run := &GenerationRun{
			Status:       RunStatusFailed,
			AttemptCount: 1,
			NextRetryAt:  &future,
		}
		assert.False(t, ShouldRetry(run), "should not retry before NextRetryAt")
	})

	t.Run("retry window open", func(t *testing.T) {
		run := &GenerationRun{
			Status:       RunStatusFailed,
			AttemptCount: 1,
			NextRetryAt:  &past,
		}
		assert.True(t, ShouldRetry(run), "should retry when NextRetryAt is in the past")
	})

	t.Run("no next retry set", func(t *testing.T) {
		run := &GenerationRun{
			Status:       RunStatusFailed,
			AttemptCount: 1,
			NextRetryAt:  nil,
		}
		assert.True(t, ShouldRetry(run), "should retry when NextRetryAt is nil")
	})

	t.Run("running with retries left", func(t *testing.T) {
		run := &GenerationRun{
			Status:       RunStatusRunning,
			AttemptCount: 1,
		}
		assert.True(t, ShouldRetry(run), "RUNNING status with retries left should allow retry")
	})
}

// ── Checkpoint write-amplification instrumentation ───────────────────
//
// Why it exists: the voiceover phase checkpoints the whole GenerateResult once
// per completed (scene, language) unit, so a 5-scene × 9-language run performs
// 45 serializations of the same growing document. Before that granularity can
// be reduced (scene-complete / language-complete / phase boundary), the
// amplification must be MEASURABLE: attempts vs. writes, bytes shipped, the
// save wall time, and the hidden per-unit apply-lock wait that no stage timer
// covered.
//
// Every assertion is a DELTA: the collectors are process-global, so a test that
// pinned absolute values would break the moment another test in the package
// checkpointed the same repository.

// TestCheckpointRecordsAttemptWriteAndDuration pins the single-owner contract of
// Runner.checkpoint: one attempt and one successful write per call, with the
// save wall time observed.
func TestCheckpointRecordsAttemptWriteAndDuration(t *testing.T) {
	repo := newInMemRunRepository()
	req := defaultTestRequest()
	runID := "run-checkpoint-metrics"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Request: req, Status: RunStatusPending, CurrentStage: StageNormalizing,
	}))
	runner := &Runner{repo: repo, log: zap.NewNop()}

	attemptsBefore := testutil.ToFloat64(observability.ScriptCheckpointAttemptTotal)
	writesBefore := testutil.ToFloat64(observability.ScriptCheckpointWriteTotal)
	secondsBefore := histogramSampleTotal(t, observability.ScriptCheckpointSeconds)

	require.NoError(t, runner.checkpoint(context.Background(), runID, &GenerateResult{Scenes: []Scene{{ID: "s1", Index: 0}}}))

	require.Equal(t, attemptsBefore+1, testutil.ToFloat64(observability.ScriptCheckpointAttemptTotal),
		"every checkpoint call is an attempt, persisted or not")
	require.Equal(t, writesBefore+1, testutil.ToFloat64(observability.ScriptCheckpointWriteTotal),
		"a successful save is a write")
	require.Equal(t, secondsBefore+1, histogramSampleTotal(t, observability.ScriptCheckpointSeconds),
		"the save wall time must be observed once per checkpoint")
}

// TestCheckpointAttemptAndWriteDivergeOnFailure pins the reason attempts and
// writes are separate counters: a save that cannot be persisted is still an
// attempt, and the divergence is exactly what surfaces dropped checkpoints
// instead of hiding them behind a single "writes" counter.
func TestCheckpointAttemptAndWriteDivergeOnFailure(t *testing.T) {
	// The repository has no row for this run id, so SavePartialResult fails.
	runner := &Runner{repo: newInMemRunRepository(), log: zap.NewNop()}

	attemptsBefore := testutil.ToFloat64(observability.ScriptCheckpointAttemptTotal)
	writesBefore := testutil.ToFloat64(observability.ScriptCheckpointWriteTotal)

	require.Error(t, runner.checkpoint(context.Background(), "run-missing", &GenerateResult{}))

	require.Equal(t, attemptsBefore+1, testutil.ToFloat64(observability.ScriptCheckpointAttemptTotal))
	require.Equal(t, writesBefore, testutil.ToFloat64(observability.ScriptCheckpointWriteTotal),
		"a failed save must never count as a write")
}

// TestObserveCheckpointWaitRecordsTheLockBarrier pins the metric that closes the
// blind spot called out by the orchestration audit: the per-unit apply-lock wait
// was never measured by the stage timer, so worker contention was invisible.
func TestObserveCheckpointWaitRecordsTheLockBarrier(t *testing.T) {
	before := histogramSampleTotal(t, observability.ScriptCheckpointWaitSeconds)
	observeCheckpointWait(time.Now())
	require.Equal(t, before+1, histogramSampleTotal(t, observability.ScriptCheckpointWaitSeconds))
}

// failRunContextRepo records the context FailRun actually received. The
// in-memory repository ignores ctx, which is exactly why the production bug was
// invisible to tests: the call failed on a canceled ctx before reaching SQL.
type failRunContextRepo struct {
	*inMemRunRepository
	ctxErr error
}

func (r *failRunContextRepo) FailRun(ctx context.Context, input FailRunInput) error {
	r.ctxErr = ctx.Err()
	return r.inMemRunRepository.FailRun(ctx, input)
}

// TestFailRunWithRetry_PersistsVerdictOnCanceledContext pins ticket 03: a user
// cancellation cancels the job context, and the old code handed that same
// canceled ctx to FailRun. The verdict was lost (`failed to persist run
// failure error=context canceled`) and the run stayed FAILED without
// finished_at, stage or error code.
func TestFailRunWithRetry_PersistsVerdictOnCanceledContext(t *testing.T) {
	repo := &failRunContextRepo{inMemRunRepository: newInMemRunRepository()}
	runID := "run-canceled-persist"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Status: RunStatusRunning, CurrentStage: StageGeneratingVoiceovers,
	}))
	runner := &Runner{repo: repo, log: zap.NewNop()}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runner.failRunWithRetry(ctx, runID, StageGeneratingVoiceovers, errors.New("context canceled"))

	require.NoError(t, repo.ctxErr,
		"FailRun must receive a context detached from the canceled job context")
	failed, err := repo.Get(context.Background(), runID)
	require.NoError(t, err)
	require.Equal(t, RunStatusFailed, failed.Status)
	require.Equal(t, StageGeneratingVoiceovers, failed.FailedStage)
	require.Equal(t, "context canceled", failed.ErrorMessage)
}
