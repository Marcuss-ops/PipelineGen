package performance

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	_ "github.com/mattn/go-sqlite3"
)

func TestFailureDenominatorsSQLiteSeparatesAttemptsAndUniqueJobs(t *testing.T) {
	jobs, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = jobs.Close() }()
	obs, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = obs.Close() }()

	if _, err := jobs.Exec(`CREATE TABLE jobs (id TEXT PRIMARY KEY, payload_json TEXT)`); err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`CREATE TABLE job_attempts (attempt_id TEXT PRIMARY KEY, job_id TEXT NOT NULL, run_id TEXT NOT NULL DEFAULT '', attempt_number INTEGER NOT NULL DEFAULT 1, status TEXT NOT NULL, started_at TEXT, finished_at TEXT, error_code TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE run_observability (run_id TEXT PRIMARY KEY, job_id TEXT NOT NULL, job_type TEXT NOT NULL DEFAULT '', attempt_id TEXT NOT NULL UNIQUE, status TEXT NOT NULL, created_at TEXT NOT NULL, started_at TEXT, finished_at TEXT, report_json TEXT NOT NULL DEFAULT '{}', workflow_payload_json TEXT NOT NULL DEFAULT '{}', updated_at TEXT NOT NULL)`,
		`CREATE TABLE run_resource_reports (run_id TEXT PRIMARY KEY, job_id TEXT NOT NULL, attempt_id TEXT NOT NULL UNIQUE, schema_version INTEGER NOT NULL, report_json TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
	} {
		if _, err := obs.Exec(ddl); err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}

	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	insertAttempt := func(attemptID, jobID, jobType, status, errorCode string, started, finished time.Time, payload string, report kernobs.RunReport) {
		t.Helper()
		startedRaw, finishedRaw := started.UTC().Format(time.RFC3339Nano), finished.UTC().Format(time.RFC3339Nano)
		if _, err := obs.Exec(`INSERT INTO job_attempts (attempt_id,job_id,status,error_code,started_at,finished_at,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?)`,
			attemptID, jobID, status, errorCode, startedRaw, finishedRaw, startedRaw, finishedRaw); err != nil {
			t.Fatalf("insert attempt %s: %v", attemptID, err)
		}
		reportJSON, _ := json.Marshal(report)
		if _, err := obs.Exec(`INSERT INTO run_observability (run_id,job_id,job_type,attempt_id,status,created_at,started_at,finished_at,report_json,workflow_payload_json,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			"run-"+attemptID, jobID, jobType, attemptID, status, startedRaw, startedRaw, finishedRaw, string(reportJSON), payload, finishedRaw); err != nil {
			t.Fatalf("insert run %s: %v", attemptID, err)
		}
	}

	enPayload := `{"request":{"source_language":"en","languages":["en"]},"result":{"audio_metrics":{"total_ms":12000,"tts_ms":3000,"tts_calls":5},"render_metrics":{"expected":40,"work_ms":9000}}}`
	multiPayload := `{"request":{"source_language":"en","languages":["en","es"]},"result":{"audio_metrics":{"total_ms":20000,"tts_ms":4000},"render_metrics":{"expected":80}}}`
	insertAttempt("a1", "job-a", "script.generate", kernobs.StatusFailed, "REMOTE_TIMEOUT", base, base.Add(time.Minute), enPayload, kernobs.RunReport{Status: kernobs.StatusFailed, WallTimeMs: 60_000})
	insertAttempt("a2", "job-a", "script.generate", kernobs.StatusSucceeded, "", base.Add(2*time.Minute), base.Add(3*time.Minute), enPayload, kernobs.RunReport{Status: kernobs.StatusSucceeded, WallTimeMs: 60_000})
	insertAttempt("b1", "job-b", "script.generate", kernobs.StatusFailed, "RENDER_IPC", base, base.Add(time.Minute), multiPayload, kernobs.RunReport{Status: kernobs.StatusFailed, WallTimeMs: 50_000})
	insertAttempt("b2", "job-b", "script.generate", kernobs.StatusFailed, "RENDER_IPC", base.Add(2*time.Minute), base.Add(3*time.Minute), multiPayload, kernobs.RunReport{Status: kernobs.StatusFailed, WallTimeMs: 50_000})
	// text-materialization runs do not always persist workflow_payload_json;
	// the job request remains the canonical source for EN-only classification.
	if _, err := jobs.Exec(`INSERT INTO jobs (id,payload_json) VALUES (?,?)`, "job-c", `{"source_language":"it","target_languages":["en"]}`); err != nil {
		t.Fatal(err)
	}
	insertAttempt("c1", "job-c", "asset.text.materialize", kernobs.StatusSucceeded, "", base, base.Add(time.Minute), `{}`, kernobs.RunReport{Status: kernobs.StatusSucceeded, WallTimeMs: 60_000})

	// Measured GPU series: PCIe 10 MB -> 110 MB over 10s = 10 MB/s.
	report := kernobs.RunResourceReport{
		SchemaVersion: kernobs.RunResourceReportSchemaVersion,
		RunID:         "run-a2", JobID: "job-a", AttemptID: "a2",
		Samples: []kernobs.ResourceSample{
			{SampleID: "s1", ObservedAt: base, PCIeRXBytes: int64Ptr(10_000_000)},
			{SampleID: "s2", ObservedAt: base.Add(10 * time.Second), PCIeRXBytes: int64Ptr(110_000_000)},
		},
	}
	reportJSON, _ := json.Marshal(report)
	if _, err := obs.Exec(`INSERT INTO run_resource_reports (run_id,job_id,attempt_id,schema_version,report_json,created_at,updated_at) VALUES (?,?,?,?,?,?,?)`,
		"run-a2", "job-a", "a2", report.SchemaVersion, string(reportJSON), base.Format(time.RFC3339Nano), base.Format(time.RFC3339Nano)); err != nil {
		t.Fatalf("insert resource report: %v", err)
	}

	src, err := NewSource(jobs, obs)
	if err != nil {
		t.Fatal(err)
	}
	got, err := src.FailureDenominators(context.Background(), FailureDenominatorFilter{})
	if err != nil {
		t.Fatalf("failure denominators: %v", err)
	}
	if got.PerAttempt.TerminalAttempts != 5 || got.PerAttempt.Failed != 3 || got.PerAttempt.Succeeded != 2 {
		t.Fatalf("per-attempt = %+v", got.PerAttempt)
	}
	if got.PerAttempt.FailureRatePct != 60 {
		t.Fatalf("attempt failure rate = %v, want 60", got.PerAttempt.FailureRatePct)
	}
	// 3 unique jobs: job-a and job-c succeeded, job-b failed => 1/3.
	if got.PerUniqueJob.UniqueJobs != 3 || got.PerUniqueJob.TerminalJobs != 3 || got.PerUniqueJob.FailedJobs != 1 || got.PerUniqueJob.SucceededJobs != 2 || got.PerUniqueJob.FailureRatePct != 100.0/3.0 {
		t.Fatalf("per-unique-job = %+v", got.PerUniqueJob)
	}
	if got.PerUniqueJob.RetriedJobs != 2 {
		t.Fatalf("retried jobs = %d, want 2", got.PerUniqueJob.RetriedJobs)
	}
	// EN-only cost: only job-a (a2 terminal attempt) = 1 unique job, 12000ms audio.
	if got.ENOnlyCost.UniqueJobs != 2 || got.ENOnlyCost.AudioRenderMs != 12000 || got.ENOnlyCost.TTSMs != 3000 || got.ENOnlyCost.TTSCalls != 5 || got.ENOnlyCost.WallMs != 120_000 {
		t.Fatalf("EN-only cost = %+v", got.ENOnlyCost)
	}
	if !got.GPUBandwidth.Measured || got.GPUBandwidth.MBps == nil || *got.GPUBandwidth.MBps != 10 {
		t.Fatalf("GPU bandwidth = %+v", got.GPUBandwidth)
	}
	// Logical units: a1+a2 (40+40) + b1+b2 (80+80) = 240, kept separate.
	if got.GPUBandwidth.LogicalUnits != 240 {
		t.Fatalf("logical units = %d, want 240", got.GPUBandwidth.LogicalUnits)
	}
}

func int64Ptr(v int64) *int64 { return &v }

func TestApplyWorkflowCostReadsMaterializeItemSourceLanguages(t *testing.T) {
	t.Run("uniform batch", func(t *testing.T) {
		var attempt kernobs.FailureAttempt
		applyWorkflowCost(&attempt, `{"target_languages":["en"],"items":[{"source_language":"it"},{"source_language":"IT"}]}`)
		if attempt.SourceLanguage != "it" {
			t.Fatalf("source language = %q, want normalized common item language it", attempt.SourceLanguage)
		}
		if len(attempt.RequestedLanguages) != 1 || attempt.RequestedLanguages[0] != "en" {
			t.Fatalf("requested languages = %v, want [en]", attempt.RequestedLanguages)
		}
	})
	t.Run("mixed batch", func(t *testing.T) {
		var attempt kernobs.FailureAttempt
		applyWorkflowCost(&attempt, `{"items":[{"source_language":"it"},{"source_language":"en"}]}`)
		if attempt.SourceLanguage != "" {
			t.Fatalf("mixed batch source language = %q, want unknown", attempt.SourceLanguage)
		}
	})
}
