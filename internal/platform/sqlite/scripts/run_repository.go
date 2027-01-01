package scripts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	runport "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports/run"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"go.uber.org/zap"
)

type workflowCheckpoint struct {
	Request              runport.GenerateRequest `json:"request"`
	Result               *runport.GenerateResult `json:"result,omitempty"`
	Status               runport.RunStatus       `json:"status"`
	CurrentStage         runport.Stage           `json:"current_stage"`
	ErrorCode            string                  `json:"error_code,omitempty"`
	ErrorMessage         string                  `json:"error_message,omitempty"`
	FailedStage          runport.Stage           `json:"failed_stage,omitempty"`
	AttemptCount         int                     `json:"attempt_count"`
	NextRetryAt          *time.Time              `json:"next_retry_at,omitempty"`
	EpisodeID            string                  `json:"episode_id,omitempty"`
	EpisodeRevision      string                  `json:"episode_revision,omitempty"`
	AttemptKind          string                  `json:"attempt_kind,omitempty"`
	AttemptNumber        int                     `json:"attempt_number,omitempty"`
	IdempotencyKeySource string                  `json:"idempotency_key_source,omitempty"`
}

type SQLiteRunRepository struct {
	db  *sql.DB
	log *zap.Logger
}

func NewSQLiteRunRepository(db *sql.DB, log *zap.Logger) (*SQLiteRunRepository, error) {
	if db == nil {
		return nil, errors.New("scriptgeneration: canonical run repository requires observability DB")
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &SQLiteRunRepository{db: db, log: log}, nil
}

func (r *SQLiteRunRepository) Create(ctx context.Context, run *runport.GenerationRun) error {
	return r.create(ctx, run, false)
}

func (r *SQLiteRunRepository) create(ctx context.Context, run *runport.GenerationRun, placeholder bool) error {
	if run == nil || run.ID == "" {
		return errors.New("scriptgeneration: Create requires a run with ID")
	}
	body, err := marshalCheckpoint(run)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	created, updated := run.CreatedAt, run.UpdatedAt
	if created.IsZero() {
		created = now
	}
	if updated.IsZero() {
		updated = now
	}
	jobID := run.JobID
	if jobID == "" {
		jobID = run.ID
	}
	attemptID := run.ID + ":script"
	status := canonicalStatus(run.Status)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("scriptgeneration: begin run create: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO job_attempts (attempt_id,job_id,run_id,attempt_number,status,created_at,updated_at) VALUES (?,?,?,?,?,?,?) ON CONFLICT(attempt_id) DO NOTHING`, attemptID, jobID, run.ID, run.AttemptCount+1, status, formatTime(created), formatTime(updated))
	if err != nil {
		return fmt.Errorf("scriptgeneration: create attempt: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO run_observability (run_id,job_id,job_type,attempt_id,status,created_at,started_at,report_json,workflow_payload_json,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT(run_id) DO UPDATE SET workflow_payload_json=excluded.workflow_payload_json,updated_at=excluded.updated_at WHERE ?=0`, run.ID, jobID, "script.generate", attemptID, status, formatTime(created), formatTime(created), "{}", string(body), formatTime(updated), placeholder)
	if err != nil {
		return fmt.Errorf("scriptgeneration: create run: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("scriptgeneration: commit run create: %w", err)
	}
	return nil
}

// EnsureSubmissionRun materializes the durable run ledger row for a committed
// submission. It is idempotent: an existing run only gets its job correlation
// repaired, while a missing run is recreated from the outbox payload (SG-01).
func (r *SQLiteRunRepository) EnsureSubmissionRun(ctx context.Context, runID, jobID, idempotencyKey string) error {
	if strings.TrimSpace(runID) == "" || strings.TrimSpace(jobID) == "" {
		return errors.New("scriptgeneration: EnsureSubmissionRun requires run and job IDs")
	}
	run, err := r.Get(ctx, runID)
	if err != nil {
		return err
	}
	if run != nil {
		if run.JobID != jobID {
			if run.JobID == run.ID || run.JobID == "" || run.Request.Source.Type != "" {
				return r.BindSubmissionJobID(ctx, runID, jobID)
			}
			// Only an incomplete legacy placeholder may be relinked.
			return r.SetJobID(ctx, runID, jobID)
		}
		return nil
	}
	now := time.Now().UTC()
	if err := r.create(ctx, &runport.GenerationRun{
		ID:           runID,
		JobID:        jobID,
		Status:       runport.RunStatusPending,
		CurrentStage: runport.StageNormalizing,
		Request:      runport.GenerateRequest{IdempotencyKey: strings.TrimSpace(idempotencyKey)},
		CreatedAt:    now,
		UpdatedAt:    now,
	}, true); err != nil {
		return err
	}
	return r.BindSubmissionJobID(ctx, runID, jobID)
}

func (r *SQLiteRunRepository) SetJobID(ctx context.Context, runID, jobID string) error {
	if runID == "" || jobID == "" {
		return errors.New("scriptgeneration: SetJobID requires run and job IDs")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("scriptgeneration: begin set job id: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := formatTime(time.Now().UTC())
	if _, err := tx.ExecContext(ctx, `UPDATE job_attempts SET job_id=?,updated_at=? WHERE run_id=?`, jobID, now, runID); err != nil {
		return fmt.Errorf("scriptgeneration: set attempt job id: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE run_observability SET job_id=?,updated_at=? WHERE run_id=?`, jobID, now, runID); err != nil {
		return fmt.Errorf("scriptgeneration: set run job id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("scriptgeneration: commit set job id: %w", err)
	}
	return nil
}

func (r *SQLiteRunRepository) Get(ctx context.Context, runID string) (*runport.GenerationRun, error) {
	if runID == "" {
		return nil, errors.New("scriptgeneration: Get requires run ID")
	}
	return r.scan(ctx, `WHERE run_id=?`, runID)
}

// submissionRunPredicate restricts run_observability to the rows THIS
// repository owns. Create stamps every submission run with
// attempt_id = run_id + ":script"; the observability recorder's own job-attempt
// rows never carry that marker.
const submissionRunPredicate = `WHERE job_id=? AND attempt_id=run_id||':script'`

// GetByJobID resolves the submission run that owns jobID.
//
// job_id is NOT unique in run_observability: the observability recorder owns a
// second row for every job attempt, so one script.generate job has (at least)
// two rows sharing this job_id — the run Create wrote at submission time and
// the worker's attempt row. Both can land in the same second, and the worker
// row's created_at ("...T12:02:23Z") sorts AFTER the submission row's
// nanosecond stamp ("...T12:02:23.027707553Z") as TEXT, so the old unfiltered
// `ORDER BY created_at DESC` returned the WORKER row. The durable lane then
// executed and finalised that row, and the submission run every operator
// surface reads (GET /full, the run ledger) stayed RUNNING forever — the
// ghost-run ledger: 1397 script.generate runs left RUNNING between 2026-09-01
// and 2026-10-10, 571 of them for jobs that had already SUCCEEDED.
//
// Selecting on the submission marker first makes job → run correlation
// deterministic instead of "whichever row was written last". Jobs that never
// went through the HTTP starter have no submission row; they keep the
// historical correlation (any row for that job) so the durable lane still
// receives a run.
func (r *SQLiteRunRepository) GetByJobID(ctx context.Context, jobID string) (*runport.GenerationRun, error) {
	if jobID == "" {
		return nil, errors.New("scriptgeneration: GetByJobID requires job ID")
	}
	run, err := r.scan(ctx, submissionRunPredicate+` ORDER BY created_at DESC LIMIT 1`, jobID)
	if err != nil || run != nil {
		return run, err
	}
	return r.scan(ctx, `WHERE job_id=? ORDER BY created_at DESC LIMIT 1`, jobID)
}

func (r *SQLiteRunRepository) GetByIdempotencyKey(ctx context.Context, key string) (*runport.GenerationRun, error) {
	if key == "" {
		return nil, nil
	}
	return r.scan(ctx, `WHERE attempt_id=run_id||':script' AND json_extract(workflow_payload_json,'$.request.idempotency_key')=? ORDER BY created_at DESC LIMIT 1`, key)
}

func (r *SQLiteRunRepository) UpdateStage(ctx context.Context, runID string, status runport.RunStatus, stage runport.Stage) error {
	if status == runport.RunStatusFailed {
		// FailRun owns the failure facts (error code/message/stage). A bare
		// UpdateStage to FAILED produces the undiagnosable
		// NO_ERROR_CODE/UNKNOWN_STAGE row (2026-12-23, 19 jobs).
		return fmt.Errorf("scriptgeneration: UpdateStage cannot mark a run FAILED without failure facts; use FailRun (run=%s)", runID)
	}
	run, err := r.Get(ctx, runID)
	if err != nil || run == nil {
		return err
	}
	run.Status, run.CurrentStage, run.UpdatedAt = status, stage, time.Now().UTC()
	body, err := marshalCheckpoint(run)
	if err != nil {
		return err
	}
	if _, err = r.db.ExecContext(ctx, `UPDATE run_observability SET status=?,workflow_payload_json=?,updated_at=? WHERE run_id=?`, canonicalStatus(status), string(body), formatTime(run.UpdatedAt), runID); err != nil {
		return err
	}
	// The submission attempt is created with attempt_id = run_id + ":script"
	// and is owned by this repository, not by the observability recorder.
	// Close it when the run reaches its terminal success state.
	if status == runport.RunStatusCompleted {
		if _, err := r.db.ExecContext(ctx, `UPDATE job_attempts SET status='SUCCEEDED', finished_at=?, updated_at=? WHERE attempt_id=?`, formatTime(run.UpdatedAt), formatTime(run.UpdatedAt), runID+":script"); err != nil {
			return fmt.Errorf("scriptgeneration: close attempt: %w", err)
		}
	}
	return nil
}

func (r *SQLiteRunRepository) FailRun(ctx context.Context, input runport.FailRunInput) error {
	run, err := r.Get(ctx, input.RunID)
	if err != nil || run == nil {
		return err
	}
	previousUpdatedAt := formatTime(run.UpdatedAt)
	previousStatus := canonicalStatus(run.Status)
	run.Status, run.CurrentStage, run.FailedStage = runport.RunStatusFailed, runport.StageFailed, input.FailedStage
	run.ErrorCode, run.ErrorMessage, run.AttemptCount, run.NextRetryAt, run.UpdatedAt = input.ErrorCode, input.ErrorMessage, input.AttemptCount, input.NextRetryAt, time.Now().UTC()
	body, err := marshalCheckpoint(run)
	if err != nil {
		return err
	}
	// A TERMINAL failure closes the run: without finished_at the ledger kept
	// 174 rows that looked "still running" (ticket audit-lean-180/03). A
	// failure with a retry scheduled stays open, because the same run may be
	// resumed and must not look complete.
	var finishedAt any
	if input.NextRetryAt == nil {
		finishedAt = formatTime(run.UpdatedAt)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Idempotent terminal transition: the old guard on status+updated_at lost
	// the verdict whenever a concurrent heartbeat/stage update moved
	// updated_at, leaving the run FAILED with no error (NO_ERROR_CODE).
	// A succeeded run is never flipped; an already-failed run keeps its
	// verdict (a second identical failure is a no-op, not a lost transition).
	updated, err := tx.ExecContext(ctx, `UPDATE run_observability SET status='FAILED',error_code=?,error=?,workflow_payload_json=?,updated_at=?,finished_at=COALESCE(finished_at,?) WHERE run_id=? AND status <> 'SUCCEEDED' AND status <> 'FAILED'`, input.ErrorCode, input.ErrorMessage, string(body), formatTime(run.UpdatedAt), finishedAt, input.RunID)
	if err != nil {
		return err
	}
	rows, err := updated.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		var currentStatus string
		if scanErr := tx.QueryRowContext(ctx, `SELECT status FROM run_observability WHERE run_id=?`, input.RunID).Scan(&currentStatus); scanErr != nil {
			return fmt.Errorf("scriptgeneration: run failure transition lost for %s: %w", input.RunID, scanErr)
		}
		if currentStatus == "FAILED" {
			// The verdict is already recorded; keep the first one.
			return tx.Commit()
		}
		return fmt.Errorf("scriptgeneration: run failure transition refused for %s (status=%s)", input.RunID, currentStatus)
	}
	_ = previousStatus
	_ = previousUpdatedAt
	// A terminal failure closes the durable submission attempt too. A retry
	// keeps the attempt RUNNING because the same run will be resumed.
	if input.NextRetryAt == nil {
		if _, err := tx.ExecContext(ctx, `UPDATE job_attempts SET status='FAILED', finished_at=?, error_code=?, error=?, updated_at=? WHERE attempt_id=?`, formatTime(run.UpdatedAt), input.ErrorCode, input.ErrorMessage, formatTime(run.UpdatedAt), input.RunID+":script"); err != nil {
			return fmt.Errorf("scriptgeneration: close attempt: %w", err)
		}
	}
	return tx.Commit()
}

func (r *SQLiteRunRepository) SavePartialResult(ctx context.Context, runID string, result *runport.GenerateResult) error {
	run, err := r.Get(ctx, runID)
	if err != nil || run == nil {
		return err
	}
	run.Result = result
	run.UpdatedAt = time.Now().UTC()
	body, err := marshalCheckpoint(run)
	if err != nil {
		return err
	}
	// Write-amplification instrumentation: record the payload SQLite is about
	// to receive, so a per-unit checkpoint granularity is measurable in bytes
	// and not only in call count.
	observability.ScriptCheckpointBytesTotal.Add(float64(len(body)))
	_, err = r.db.ExecContext(ctx, `UPDATE run_observability SET workflow_payload_json=?,updated_at=? WHERE run_id=?`, string(body), formatTime(run.UpdatedAt), runID)
	return err
}

func (r *SQLiteRunRepository) scan(ctx context.Context, suffix, arg string) (*runport.GenerationRun, error) {
	var id, jobID, status, created, updated, payload string
	var started, finished sql.NullString
	var colErrorCode, colError sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT run_id,job_id,status,created_at,updated_at,started_at,finished_at,workflow_payload_json,error_code,error FROM run_observability `+suffix, arg).Scan(&id, &jobID, &status, &created, &updated, &started, &finished, &payload, &colErrorCode, &colError)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cp workflowCheckpoint
	if err := json.Unmarshal([]byte(payload), &cp); err != nil {
		return nil, fmt.Errorf("decode script workflow checkpoint: %w", err)
	}
	createdAt, err := parseTime(created)
	if err != nil {
		return nil, err
	}
	updatedAt, err := parseTime(updated)
	if err != nil {
		return nil, err
	}
	run := &runport.GenerationRun{ID: id, JobID: jobID, Request: cp.Request, Status: cp.Status, CurrentStage: cp.CurrentStage, Result: cp.Result, ErrorCode: cp.ErrorCode, ErrorMessage: cp.ErrorMessage, FailedStage: cp.FailedStage, AttemptCount: cp.AttemptCount, NextRetryAt: cp.NextRetryAt, EpisodeID: cp.EpisodeID, EpisodeRevision: cp.EpisodeRevision, AttemptKind: cp.AttemptKind, AttemptNumber: cp.AttemptNumber, IdempotencyKeySource: cp.IdempotencyKeySource, CreatedAt: createdAt, UpdatedAt: updatedAt}
	// The error columns are authoritative when the JSON checkpoint lags (or
	// when only the columns were written): a column-only failure must be
	// visible to the reader, never look like NO_ERROR_CODE.
	if strings.TrimSpace(colErrorCode.String) != "" {
		run.ErrorCode = colErrorCode.String
	}
	if strings.TrimSpace(colError.String) != "" {
		run.ErrorMessage = colError.String
	}
	if run.Status == "" {
		run.Status = scriptStatus(status)
	}
	if run.CurrentStage == "" {
		run.CurrentStage = runport.StageNormalizing
	}
	return run, nil
}

func marshalCheckpoint(run *runport.GenerationRun) ([]byte, error) {
	return json.Marshal(workflowCheckpoint{Request: run.Request, Result: run.Result, Status: run.Status, CurrentStage: run.CurrentStage, ErrorCode: run.ErrorCode, ErrorMessage: run.ErrorMessage, FailedStage: run.FailedStage, AttemptCount: run.AttemptCount, NextRetryAt: run.NextRetryAt, EpisodeID: run.EpisodeID, EpisodeRevision: run.EpisodeRevision, AttemptKind: run.AttemptKind, AttemptNumber: run.AttemptNumber, IdempotencyKeySource: run.IdempotencyKeySource})
}
func canonicalStatus(s runport.RunStatus) string {
	if s == runport.RunStatusCompleted {
		return "SUCCEEDED"
	}
	if s == runport.RunStatusFailed {
		return "FAILED"
	}
	return "RUNNING"
}
func scriptStatus(s string) runport.RunStatus {
	if s == "SUCCEEDED" {
		return runport.RunStatusCompleted
	}
	if s == "FAILED" {
		return runport.RunStatusFailed
	}
	return runport.RunStatusRunning
}
func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func parseTime(v string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		t, err = time.Parse("2006-01-02 15:04:05", v)
	}
	return t, err
}

var _ runport.RunRepository = (*SQLiteRunRepository)(nil)

// GetSubmissionByJobID is the execution lookup. A worker's observation row
// must never substitute for a not-yet-linked submission.
func (r *SQLiteRunRepository) GetSubmissionByJobID(ctx context.Context, jobID string) (*runport.GenerationRun, error) {
	if jobID == "" {
		return nil, errors.New("scriptgeneration: submission job ID is required")
	}
	return r.scan(ctx, submissionRunPredicate+" ORDER BY created_at DESC LIMIT 1", jobID)
}

// BindSubmissionJobID closes the claim-before-link race without allowing
// another job to take over an already bound run.
func (r *SQLiteRunRepository) BindSubmissionJobID(ctx context.Context, runID, jobID string) error {
	if runID == "" || jobID == "" {
		return errors.New("scriptgeneration: missing binding identity")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := formatTime(time.Now().UTC())
	res, err := tx.ExecContext(ctx, `UPDATE run_observability SET job_id=?,updated_at=? WHERE run_id=? AND attempt_id=run_id||':script' AND job_id IN ('',run_id,?)`, jobID, now, runID, jobID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("scriptgeneration: submission %s unavailable or already bound", runID)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE job_attempts SET job_id=?,updated_at=? WHERE attempt_id=?`, jobID, now, runID+":script"); err != nil {
		return err
	}
	return tx.Commit()
}
