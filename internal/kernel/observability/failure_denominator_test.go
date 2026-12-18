package observability

import (
	"testing"
	"time"
)

func TestFailureDenominatorSeparatesAttemptsAndUniqueJobs(t *testing.T) {
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	attempts := []FailureAttempt{
		// job-a: fails once then succeeds -> 2 attempts, 1 unique job.
		{JobID: "job-a", AttemptID: "a1", Status: StatusFailed, ErrorCode: "REMOTE_TIMEOUT", StartedAt: base, FinishedAt: base.Add(time.Minute), WallMs: 60_000, RequestedLanguages: []string{"en"}, AudioRenderMs: 10_000, TTSMs: 2_000, TTSCalls: 5, RenderWorkMs: 30_000},
		{JobID: "job-a", AttemptID: "a2", Status: StatusSucceeded, StartedAt: base.Add(2 * time.Minute), FinishedAt: base.Add(3 * time.Minute), WallMs: 60_000, RequestedLanguages: []string{"en"}, AudioRenderMs: 12_000, TTSMs: 3_000, TTSCalls: 5, RenderWorkMs: 40_000},
		// job-b: fails twice with the same cause -> 2 attempt failures, 1 unique failed job.
		{JobID: "job-b", AttemptID: "b1", Status: StatusFailed, ErrorCode: "RENDER_IPC", StartedAt: base, FinishedAt: base.Add(time.Minute), WallMs: 50_000, RequestedLanguages: []string{"en", "es"}},
		{JobID: "job-b", AttemptID: "b2", Status: StatusFailed, ErrorCode: "RENDER_IPC", StartedAt: base.Add(2 * time.Minute), FinishedAt: base.Add(3 * time.Minute), WallMs: 50_000, RequestedLanguages: []string{"en", "es"}},
		// job-c: still running -> excluded from both denominators.
		{JobID: "job-c", AttemptID: "c1", Status: StatusRunning, StartedAt: base, RequestedLanguages: []string{"en"}},
		// job-d: failed then cancelled -> 2 attempts, 1 unique cancelled job.
		{JobID: "job-d", AttemptID: "d1", Status: StatusFailed, ErrorCode: "RENDER_IPC", StartedAt: base, FinishedAt: base.Add(time.Minute), RequestedLanguages: []string{"en"}},
		{JobID: "job-d", AttemptID: "d2", Status: StatusCancelled, StartedAt: base.Add(time.Minute), FinishedAt: base.Add(2 * time.Minute), RequestedLanguages: []string{"en"}},
		// job-e: 100 MB over 10 s GPU measurement plus logical render units.
		{JobID: "job-e", AttemptID: "e1", Status: StatusSucceeded, FinishedAt: base.Add(3 * time.Minute), GPUBytesMeasured: true, GPUBytes: 100_000_000, GPUWindowMS: 10_000, GPUSampleCount: 3, RenderLogicalUnits: 42},
	}

	got := BuildFailureDenominatorReport(attempts)

	if got.SchemaVersion != FailureDenominatorSchemaVersion {
		t.Fatalf("schema version = %d", got.SchemaVersion)
	}
	// Attempt denominator: 8 rows, 7 terminal, 4 failed, 2 succeeded, 1 cancelled.
	if got.PerAttempt.TotalRows != 8 || got.PerAttempt.TerminalAttempts != 7 || got.PerAttempt.Failed != 4 || got.PerAttempt.Succeeded != 2 || got.PerAttempt.Cancelled != 1 || got.PerAttempt.ExcludedInProgress != 1 {
		t.Fatalf("per-attempt = %+v", got.PerAttempt)
	}
	if got.PerAttempt.FailureRatePct != 4.0*100/7.0 {
		t.Fatalf("attempt failure rate = %v, want %v", got.PerAttempt.FailureRatePct, 4.0*100/7.0)
	}

	// Unique job denominator: 5 jobs total, 4 terminal (a,b,d,e), 2 succeeded,
	// 1 failed, 1 cancelled; a, b and d are retried.
	if got.PerUniqueJob.UniqueJobs != 5 || got.PerUniqueJob.TerminalJobs != 4 || got.PerUniqueJob.FailedJobs != 1 || got.PerUniqueJob.SucceededJobs != 2 || got.PerUniqueJob.CancelledJobs != 1 || got.PerUniqueJob.ExcludedInProgress != 1 {
		t.Fatalf("per-unique-job = %+v", got.PerUniqueJob)
	}
	if got.PerUniqueJob.RetriedJobs != 3 {
		t.Fatalf("retried jobs = %d, want 3 (job-a, job-b, job-d)", got.PerUniqueJob.RetriedJobs)
	}
	if got.PerUniqueJob.FailureRatePct != 25 {
		t.Fatalf("unique job failure rate = %v, want 25", got.PerUniqueJob.FailureRatePct)
	}

	var renderCause, timeoutCause *FailureCauseCount
	for i := range got.Causes {
		switch got.Causes[i].Cause {
		case "RENDER_IPC":
			renderCause = &got.Causes[i]
		case "REMOTE_TIMEOUT":
			timeoutCause = &got.Causes[i]
		}
	}
	if renderCause == nil || renderCause.Attempts != 3 || renderCause.UniqueJobs != 1 || renderCause.AttemptPct != 3.0*100/7.0 || renderCause.UniqueJobPct != 25 {
		t.Fatalf("RENDER_IPC cause = %+v", renderCause)
	}
	if timeoutCause == nil || timeoutCause.Attempts != 1 || timeoutCause.UniqueJobs != 0 || timeoutCause.AttemptPct != 1.0*100/7.0 {
		t.Fatalf("REMOTE_TIMEOUT cause = %+v", timeoutCause)
	}

	// EN-only cost: terminal attempt of each unique job whose requested
	// languages are exactly [en]: job-a (a2) and job-d (d2). Retry a1 is not
	// double billed; job-b (en+es), job-c (in progress), job-e (no languages)
	// are excluded.
	if got.ENOnlyCost.UniqueJobs != 2 {
		t.Fatalf("EN-only jobs = %d, want 2", got.ENOnlyCost.UniqueJobs)
	}
	if got.ENOnlyCost.AudioRenderMs != 12_000 {
		t.Fatalf("EN-only audio render ms = %d, want 12000 (terminal attempt only)", got.ENOnlyCost.AudioRenderMs)
	}
	if got.ENOnlyCost.TTSMs != 3_000 || got.ENOnlyCost.TTSCalls != 5 {
		t.Fatalf("EN-only TTS cost = %+v", got.ENOnlyCost)
	}

	// Measured GPU bandwidth stays distinct from logical loads.
	if !got.GPUBandwidth.Measured || got.GPUBandwidth.MBps == nil {
		t.Fatalf("GPU bandwidth not measured: %+v", got.GPUBandwidth)
	}
	if *got.GPUBandwidth.MBps != 10 {
		t.Fatalf("GPU bandwidth = %v MB/s, want 10", *got.GPUBandwidth.MBps)
	}
	if got.GPUBandwidth.LogicalUnits != 42 {
		t.Fatalf("logical units = %d, want 42", got.GPUBandwidth.LogicalUnits)
	}

	// Unmeasured resource samples never fabricate a bandwidth.
	unmeasured := BuildFailureDenominatorReport([]FailureAttempt{{JobID: "j", AttemptID: "a", Status: StatusSucceeded}})
	if unmeasured.GPUBandwidth.Measured || unmeasured.GPUBandwidth.MBps != nil {
		t.Fatalf("unmeasured GPU must not fabricate bandwidth: %+v", unmeasured.GPUBandwidth)
	}
}
