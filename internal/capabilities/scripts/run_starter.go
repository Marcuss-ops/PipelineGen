// Package scriptgeneration — run_starter.go defines the
// GenerationRunStarter which creates a GenerationRun BEFORE
// any external I/O and launches the Runner.Execute() in a
// background goroutine for durable stage execution.
//
// After the runner is launched it executes the pipeline asynchronously:
//
//	Normalize → GenerateText → Translate → Voiceover →
//	CompileAudio → UpsertDocs → Complete
//
// Verdetto § "La POST deve creare il run prima di qualsiasi I/O":
//
//	POST /api/v1/script/generate
//	  ├─ valida il contratto
//	  ├─ calcola/legge Idempotency-Key
//	  ├─ crea pipeline_run          ← starter.Start(ctx, req)
//	  ├─ registra il comando         ← submitter.Submit()
//	  ├─ avvia runner in background  ← go runner.Execute()
//	  └─ restituisce 202 Accepted    ← current_stage in response
package scriptgeneration

import (
	"context"
	"fmt"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// GenerationRunStarter creates a GenerationRun before the submission
// I/O and launches the Runner.Execute() in a background goroutine.
// The handler creates the run with Start(), then calls submitter.Submit(),
// then returns 202 with current_stage.
type GenerationRunStarter struct {
	runner *Runner
	repo   RunRepository
}

// NewGenerationRunStarterWithRepo constructs the transport-side starter with
// durable run persistence. The runner is optional because the canonical job
// worker may own execution; the run must still be created before submission.
func NewGenerationRunStarterWithRepo(runner *Runner, repo RunRepository) *GenerationRunStarter {
	if repo == nil {
		panic("scriptgeneration: RunRepository is required")
	}
	return &GenerationRunStarter{runner: runner, repo: repo}
}

// Start creates a GenerationRun with the pipeline's initial stage
// and launches the Runner.Execute() in a background goroutine.
// The run is created in-memory (no DB write); the runner persist
// checkpoint stages as it executes.
//
// Returns the run so the handler can include current_stage in the
// 202 Accepted response.
func (s *GenerationRunStarter) Start(ctx context.Context, req contract.GenerateRequest) (*GenerationRun, error) {
	runID := deterministicRunID(req.IdempotencyKey)
	// Replays must reuse the existing run just as the submission service
	// reuses the existing operation/job. The optional interface keeps the
	// domain port backwards-compatible with lightweight test repositories.
	if s.repo != nil && !req.ForceRefresh {
		if finder, ok := s.repo.(interface {
			GetByIdempotencyKey(context.Context, string) (*GenerationRun, error)
		}); ok {
			existing, err := finder.GetByIdempotencyKey(ctx, req.IdempotencyKey)
			if err != nil {
				return nil, err
			}
			if existing != nil {
				return existing, nil
			}
		}
	}

	now := time.Now().UTC()
	itemID := strings.TrimSpace(req.GenerationItemID)
	if itemID == "" {
		itemID = strings.TrimSpace(req.IdempotencyKey)
	}
	episodeID := strings.TrimSpace(req.EpisodeID)
	if episodeID == "" {
		episodeID = scriptpkg.EpisodeID(req.Project, itemID)
	}
	revision := scriptpkg.NormalizeEpisodeRevision(req.EpisodeRevision)
	attemptNumber := req.AttemptNumber
	if attemptNumber < 1 {
		attemptNumber = 1
	}
	run := &GenerationRun{
		ID:                   runID,
		Request:              req,
		EpisodeID:            episodeID,
		EpisodeRevision:      revision,
		AttemptKind:          scriptpkg.NormalizeAttemptKind(req.AttemptKind, revision),
		AttemptNumber:        attemptNumber,
		IdempotencyKeySource: strings.TrimSpace(req.IdempotencyKeySource),
		Status:               RunStatusPending,
		CurrentStage:         StageNormalizing,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	if s.repo != nil {
		if err := s.repo.Create(ctx, run); err != nil {
			return nil, err
		}
	}

	// Launch the runner in a background goroutine.
	// The runner reads the run from repo, sets RUNNING status,
	// and executes stages with checkpoint persistence after each.
	if s.runner != nil {
		concurrent.SafeGo("internal/capabilities/scripts/run_starter.go:115", func() {
			runID, request := run.ID, req
			defer func() {
				if rec := recover(); rec != nil {
					if err := s.failRunOnPanic(runID, rec); err != nil && s.runner.log != nil {
						s.runner.log.Error("scriptgeneration: failed to persist runner panic",
							zap.String("run_id", runID),
							zap.Error(err),
						)
					}
				}
			}()
			s.runner.Execute(context.Background(), runID, request)
		})
	}

	return run, nil
}

// deterministicRunID derives a stable run identity from the idempotency key so
// a crash between Start and Submit cannot create a second run on retry
// (SG-01). Empty keys fall back to a random UUID.
func deterministicRunID(idempotencyKey string) string {
	key := strings.TrimSpace(idempotencyKey)
	if key == "" {
		return "run_" + uuid.New().String()
	}
	return "run_" + uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)).String()
}

// failRunOnPanic persists a terminal failure when the background runner
// panics. It deliberately uses only the RunRepository boundary so failure
// bookkeeping cannot itself depend on the runner being in a usable state.
func (s *GenerationRunStarter) failRunOnPanic(runID string, rec any) error {
	if s == nil || s.repo == nil {
		return nil
	}
	ctx := context.Background()
	stage := StageNormalizing
	attempt := 1
	if run, err := s.repo.Get(ctx, runID); err == nil && run != nil {
		if run.CurrentStage != "" {
			stage = run.CurrentStage
		}
		attempt = run.AttemptCount + 1
	}
	return s.repo.FailRun(ctx, FailRunInput{
		RunID:        runID,
		FailedStage:  stage,
		ErrorCode:    "RUNNER_PANIC",
		ErrorMessage: fmt.Sprintf("script generation runner panicked: %v", rec),
		AttemptCount: attempt,
	})
}

// SetJobID persists the worker-assigned job identity after submission.
func (s *GenerationRunStarter) SetJobID(ctx context.Context, runID, jobID string) error {
	if s == nil || s.repo == nil {
		return nil
	}
	setter, ok := s.repo.(interface {
		SetJobID(context.Context, string, string) error
	})
	if !ok {
		return nil
	}
	return setter.SetJobID(ctx, runID, jobID)
}

// ReconcileJobID looks up the run by idempotency key and records the job id.
// It is used when the post-submit SetJobID write failed: the job is already
// committed, so the ledger converges instead of marking the run FAILED
// (SG-01). Returns nil when no run matches the key.
func (s *GenerationRunStarter) ReconcileJobID(ctx context.Context, idempotencyKey, jobID string) error {
	if s == nil || s.repo == nil || strings.TrimSpace(idempotencyKey) == "" || strings.TrimSpace(jobID) == "" {
		return nil
	}
	finder, ok := s.repo.(interface {
		GetByIdempotencyKey(context.Context, string) (*GenerationRun, error)
	})
	if !ok {
		return nil
	}
	run, err := finder.GetByIdempotencyKey(ctx, idempotencyKey)
	if err != nil || run == nil {
		return err
	}
	if run.JobID == jobID {
		return nil
	}
	return s.SetJobID(ctx, run.ID, jobID)
}

// Fail marks a submission-created run as failed when the enqueue transaction
// or the post-submit correlation step fails. It is intentionally best-effort
// at the HTTP boundary: the original error remains the client-facing error.
func (s *GenerationRunStarter) Fail(ctx context.Context, runID string, err error) error {
	if s == nil || s.repo == nil {
		return nil
	}
	if err == nil {
		err = context.Canceled
	}
	return s.repo.FailRun(ctx, FailRunInput{
		RunID:        runID,
		FailedStage:  StageNormalizing,
		ErrorCode:    "SUBMISSION_FAILED",
		ErrorMessage: err.Error(),
	})
}
