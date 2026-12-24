// Package scripts — generation_handler.go is the canonical owner of
// the script.generate job-system entry point (godlike/06 SSOT: one
// owner per fact: the broker entrypoint).
//
// PR-GODOBJ-4 KILL list applied (per user spec, July 2026):
//
//	(1) Single + batch paths MUST NOT cohabit in the same body.
//	    This file now only parses the envelope and delegates to
//	    generation_dispatcher.go, which routes to the single or
//	    batch executor.
//	(2) Filesystem ops are NOT in this file. They live in the
//	    single executor (generation_single_executor.go) which
//	    delegates persistence to adapters/artifacts_persistence.go.
//	(3) Envelope construction is in generation_result_mapper.go.
//	    Outcome classification is in generation_outcome.go.
//	    Broker registration is in generation_registration.go.
//
// godlike/07 typed-error contract: the handler returns
// (map[string]any, error). The error is non-nil exactly when the
// worker broker should ROUTE the job through FAILED + retry
// (godlike/07 no-fake-availability).
package jobs

import (
	"context"
	"fmt"
	"strings"
	"time"

	processor "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor"

	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	domainScript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"

	"go.uber.org/zap"
)

// GenerateJobHandler is the application-layer broker-handler for
// `script.generate` jobs. Constructed via NewGenerateJobHandler;
// registered by generation_registration.go::RegisterJobs under
// job.TypeScriptGenerate.
//
// The handler is intentionally thin: it decodes the envelope and
// delegates execution to a GenerationDispatcher. All single/batch
// policy lives in the executors.
type GenerateJobHandler struct {
	log           *zap.Logger
	dispatcher    GenerationDispatcher
	runRepo       scriptgen.RunRepository
	durableRunner *scriptgen.Runner
	tempRoot      string
	// longformLane bounds concurrent heavy script.generate jobs that still
	// call the text model (Ollama). nil means the bound is disabled.
	longformLane *LongformLane
	// verbatimLane bounds concurrent heavy verbatim jobs (source_text_verbatim:
	// no text model). They never touch Ollama, so they must not queue behind a
	// generative longform run; TTS/render fan-out is still bounded here.
	verbatimLane       *LongformLane
	longformMinScenes  int
	longformRetryAfter int
	// diskGate is the optional shared mount-capacity admission gate (#136).
	diskGate          DiskAdmissionGate
	diskEstimateBytes int64
}

// DiskReservation is the minimal lease contract the handler needs: releasing
// once returns the reserved bytes/inodes to the shared mount ledger.
type DiskReservation interface {
	Release()
}

// DiskAdmissionGate is the narrow port implemented by the shared
// internal/platform/diskbudget gate. Keeping it in the jobs package avoids a
// capability→platform import while still making the gate mandatory whenever
// it is wired.
type DiskAdmissionGate interface {
	Acquire(owner string, estimateBytes int64) (DiskReservation, error)
}

// SetDiskAdmissionGate installs the shared disk/inode admission gate for
// heavy longform jobs. estimateBytes is the conservative peak estimate for
// one 90-scene job; <=0 disables the gate check.
func (h *GenerateJobHandler) SetDiskAdmissionGate(gate DiskAdmissionGate, estimateBytes int64) {
	if h == nil {
		return
	}
	h.diskGate = gate
	h.diskEstimateBytes = estimateBytes
}

// SetLongformLane wires the process-wide heavy-job semaphore. maxConcurrent
// <= 0 disables it; minScenes/retrySeconds use the canonical defaults when
// zero.
func (h *GenerateJobHandler) SetLongformLane(maxConcurrent, minScenes, retrySeconds int) {
	if h == nil {
		return
	}
	h.longformLane = NewLongformLane(maxConcurrent)
	if minScenes <= 0 {
		minScenes = 20
	}
	h.longformMinScenes = minScenes
	h.longformRetryAfter = retrySeconds
}

// SetVerbatimLane wires the separate semaphore for heavy VERBATIM jobs
// (source_text_verbatim=true). They never call the text model, so they must
// not consume a longform LLM slot. maxConcurrent <= 0 disables it.
func (h *GenerateJobHandler) SetVerbatimLane(maxConcurrent, minScenes, retrySeconds int) {
	if h == nil {
		return
	}
	h.verbatimLane = NewLongformLane(maxConcurrent)
	if minScenes <= 0 {
		minScenes = 20
	}
	h.longformMinScenes = minScenes
	if retrySeconds > 0 {
		h.longformRetryAfter = retrySeconds
	}
}

// SetLongformLaneOnRelease registers a callback fired when either heavy lane
// releases a slot, used to wake jobs parked on the lane-busy deferral.
func (h *GenerateJobHandler) SetLongformLaneOnRelease(fn func()) {
	if h == nil {
		return
	}
	if h.longformLane != nil {
		h.longformLane.SetOnRelease(fn)
	}
	if h.verbatimLane != nil {
		h.verbatimLane.SetOnRelease(fn)
	}
}

// heavyLaneFor picks the lane that owns this envelope. Verbatim jobs never
// call the text model; everything else keeps the historical longform lane.
func (h *GenerateJobHandler) heavyLaneFor(env *domainScript.GenerationEnvelopeV2) *LongformLane {
	if IsVerbatimEnvelope(env) {
		return h.verbatimLane
	}
	return h.longformLane
}

// NewGenerateJobHandler wires the handler to the unified use cases.
// It internally builds the single/batch executors and the dispatcher.
func NewGenerateJobHandler(
	one *gencore.GenerateOneUseCase,
	many *usecase.GenerateManyUseCase,
	log *zap.Logger,
	runRepo ...scriptgen.RunRepository,
) *GenerateJobHandler {
	var repo scriptgen.RunRepository
	if len(runRepo) > 0 {
		repo = runRepo[0]
	}
	single := NewSingleGenerationExecutor(one, log)
	return &GenerateJobHandler{
		log:     log,
		runRepo: repo,
		dispatcher: NewGenerationDispatcher(
			single,
			NewBatchGenerationExecutor(many, log),
		),
	}
}

// SetArtifactTempRoot wires the single persistent scratch root used for
// generated script/audio/video sidecars in both durable and direct lanes.
// acquireLongformLane returns (release, nil) when the lane slot was obtained,
// (nil, nil) when the job is not longform or the lane is disabled, and
// (nil, deferral) when another longform holds the slot.
func (h *GenerateJobHandler) acquireLongformLane(env *domainScript.GenerationEnvelopeV2) (func(), error) {
	if h == nil || !IsLongformEnvelope(env, h.longformMinScenes) {
		return nil, nil
	}
	lane := h.heavyLaneFor(env)
	if lane == nil && (h.diskGate == nil || h.diskEstimateBytes <= 0) {
		return nil, nil
	}
	laneName := "longform"
	if IsVerbatimEnvelope(env) {
		laneName = "verbatim"
	}
	if lane != nil && !lane.TryAcquire() {
		observability.ScriptLaneDeferredTotal.WithLabelValues(laneName, "lane_busy").Inc()
		if h.log != nil {
			h.log.Info("script_longform_deferred",
				zap.String("lane", laneName),
				zap.Int("lane_capacity", lane.Capacity()),
				zap.String("reason", "longform lane busy"))
		}
		return nil, job.DeferredAfter(longformRetryDelay(h.longformRetryAfter),
			"script longform lane busy: retry when the running longform finishes")
	}
	if lane != nil {
		observability.ScriptLaneAcquiredTotal.WithLabelValues(laneName).Inc()
		if h.log != nil {
			h.log.Info("script_longform_lane_acquired",
				zap.String("lane", laneName),
				zap.Int("lane_capacity", lane.Capacity()))
		}
	}
	var diskLease DiskReservation
	if h.diskGate != nil && h.diskEstimateBytes > 0 {
		owner := fmt.Sprintf("script.generate:%s:%d", "longform", time.Now().UnixNano())
		lease, err := h.diskGate.Acquire(owner, h.diskEstimateBytes)
		if err != nil {
			if lane != nil {
				lane.Release()
			}
			reason := err.Error()
			retryAfter := longformRetryDelay(h.longformRetryAfter)
			// Typed disk denial carries its own retry-after when available.
			if retry, ok := err.(interface{ RetryDelay() time.Duration }); ok && retry.RetryDelay() > 0 {
				retryAfter = retry.RetryDelay()
			}
			observability.ScriptLaneDeferredTotal.WithLabelValues(laneName, "disk_admission").Inc()
			if h.log != nil {
				h.log.Warn("script_longform_deferred",
					zap.String("lane", laneName),
					zap.String("reason", "disk admission denied"),
					zap.String("detail", reason))
			}
			return nil, job.DeferredAfter(retryAfter, "script longform disk admission denied: "+reason)
		}
		diskLease = lease
	}
	release := func() {
		if diskLease != nil {
			diskLease.Release()
		}
		if lane != nil {
			lane.Release()
		}
	}
	return release, nil
}

func (h *GenerateJobHandler) SetArtifactTempRoot(root string) {
	if h == nil {
		return
	}
	h.tempRoot = strings.TrimSpace(root)
	if dispatcher, ok := h.dispatcher.(*generationDispatcher); ok {
		if single, ok := dispatcher.single.(*singleGenerationExecutor); ok {
			single.setArtifactTempRoot(h.tempRoot)
		}
	}
}

// SetRunRepository wires the optional durable run lifecycle observer after
// the composition root has built the SQLite adapter. Keeping this setter
// separate avoids moving repository construction ahead of use-case wiring.
func (h *GenerateJobHandler) SetRunRepository(repo scriptgen.RunRepository) {
	if h != nil {
		h.runRepo = repo
	}
}

// SetDurableRunner wires the canonical single-item generation runtime. The
// worker owns execution after the submission job is committed; the HTTP
// starter deliberately does not launch a second local runner.
func (h *GenerateJobHandler) SetDurableRunner(runner *scriptgen.Runner) {
	if h != nil {
		h.durableRunner = runner
	}
}

// noteRunLedgerFailure surfaces a failed run-ledger operation instead of
// discarding it.
//
// The run ledger is what an operator and GET /full read, so a silently dropped
// write leaves the run described by a stage it has already left — worst of all
// a run the caller was told COMPLETED while the persisted row still says
// RUNNING. These writes are deliberately NOT promoted to job failures (the work
// is done and durable, and the broker's result is authoritative); the point is
// that the inconsistency is visible in the logs rather than invisible in the
// database.
//
// It lives at package scope because both run-ledger owners in this package (the
// script.generate job handler and the batch ParentAggregator that finalises the
// parent run) must answer a dropped write the same way; a per-handler copy of
// the rule is how one of them ends up quietly dropping it again.
func noteRunLedgerFailure(log *zap.Logger, op, runID string, err error) {
	if err == nil || log == nil {
		return
	}
	log.Error("script: run ledger operation failed",
		zap.String("operation", op),
		zap.String("run_id", runID),
		zap.Error(err))
}

// checkPipelineCtx returns a typed cancel-error when the pipeline
// ctx has been cancelled. The label is logged via Warn so operators
// can audit which phase the cancel was observed at. The underlying
// ctx.Err() is wrapped with %w so errors.Is(err, context.Canceled)
// remains reliable for cancellation classification.
func checkPipelineCtx(ctx context.Context, logger *zap.Logger, phase string) error {
	if err := ctx.Err(); err != nil {
		if logger != nil {
			logger.Warn("script.generate: cancelled at phase boundary",
				zap.String("phase", phase),
				zap.Error(err))
		}
		return fmt.Errorf("script.generate cancelled at %s: %w", phase, err)
	}
	return nil
}

// loadRunForJob resolves the canonical run for this job through the run
// ledger, repairs the job_id correlation when a fast worker claimed the job
// before the submission transaction persisted it, and advances a fresh run to
// the running stage. A nil repo returns nil: the ledger is optional here.
func (h *GenerateJobHandler) loadRunForJob(ctx context.Context, j *job.Job) *scriptgen.GenerationRun {
	if h.runRepo == nil {
		return nil
	}
	run, lookupErr := h.runRepo.GetByJobID(ctx, j.ID)
	noteRunLedgerFailure(h.log, "get_by_job_id", j.ID, lookupErr)
	if run == nil && j != nil && j.CorrelationID != "" {
		run = h.recoverRunByIdempotencyKey(ctx, j)
	}
	// The HTTP starter creates the run before the job is committed; the
	// worker is the owner of the execution lifecycle thereafter. Only a fresh
	// run starts at scene generation. On retries, preserve the durable stage:
	// replacing CORE_READY (or a failed-stage checkpoint) here makes
	// ExecuteWithContext replay completed work, including voiceover and overlay
	// rendering.
	if run != nil && run.Status == scriptgen.RunStatusPending && h.runRepo != nil {
		noteRunLedgerFailure(h.log, "stage_running", run.ID,
			h.runRepo.UpdateStage(ctx, run.ID, scriptgen.RunStatusRunning, scriptgen.StageGeneratingSceneText))
	}
	return run
}

// recoverRunByIdempotencyKey resolves the run by the durable Idempotency-Key
// correlation. The submission transaction commits the job before the HTTP
// handler can persist the canonical run job_id, so a fast worker may claim
// this job in the small correlation window; the submission service mirrors
// Idempotency-Key into job.CorrelationID, which is the deterministic
// fallback instead of bypassing the canonical run ledger.
func (h *GenerateJobHandler) recoverRunByIdempotencyKey(ctx context.Context, j *job.Job) *scriptgen.GenerationRun {
	finder, ok := h.runRepo.(interface {
		GetByIdempotencyKey(context.Context, string) (*scriptgen.GenerationRun, error)
	})
	if !ok {
		return nil
	}
	run, idemErr := finder.GetByIdempotencyKey(ctx, j.CorrelationID)
	noteRunLedgerFailure(h.log, "get_by_idempotency_key", j.CorrelationID, idemErr)
	if run == nil || run.JobID != "" {
		return run
	}
	setter, ok := h.runRepo.(interface {
		SetJobID(context.Context, string, string) error
	})
	if !ok {
		return run
	}
	// Best-effort self-healing: the worker already has the authoritative job
	// ID, so close the race for retries and GET /full without changing
	// execution semantics. The write is still surfaced when it fails: a lost
	// correlation is a searchable defect, not an unknown one.
	noteRunLedgerFailure(h.log, "set_job_id", run.ID, setter.SetJobID(ctx, run.ID, j.ID))
	run.JobID = j.ID
	return run
}

// Handle is the queue-worker entry point. It decodes the envelope
// and delegates to the GenerationDispatcher. The dispatcher routes
// single-item envelopes to the SingleGenerationExecutor and
// multi-item envelopes to the BatchGenerationExecutor.
func (h *GenerateJobHandler) Handle(
	ctx context.Context,
	j *job.Job,
	tools *appjobs.JobTools,
) (map[string]any, error) {
	if h == nil || h.dispatcher == nil {
		return nil, fmt.Errorf("generate job handler: not constructed")
	}
	if err := checkPipelineCtx(ctx, h.log, "handler-entry"); err != nil {
		return nil, err
	}
	run := h.loadRunForJob(ctx, j)

	env, err := domainScript.DecodeEnvelopeV2(j.Payload)
	if err != nil {
		if run != nil {
			noteRunLedgerFailure(h.log, "fail_run", run.ID, h.runRepo.FailRun(ctx, scriptgen.FailRunInput{
				RunID:        run.ID,
				FailedStage:  scriptgen.StageFailed,
				ErrorCode:    "INVALID_GENERATION_PAYLOAD",
				ErrorMessage: err.Error(),
			}))
		}
		return nil, fmt.Errorf("generate job handler: decode envelope: %w", err)
	}
	if env.FinalJob && len(env.Items) > 1 {
		const code = "FINAL_JOB_BATCH_UNSUPPORTED"
		const message = "final_job requires a single item; submit one final job per item or use one item with multiple output languages"
		if run != nil && h.runRepo != nil {
			noteRunLedgerFailure(h.log, "fail_run", run.ID, h.runRepo.FailRun(ctx, scriptgen.FailRunInput{
				RunID:        run.ID,
				FailedStage:  scriptgen.StageFailed,
				ErrorCode:    code,
				ErrorMessage: message,
			}))
		}
		return nil, job.NewClassifiedFailure(job.FailureConfiguration, "FINALIZING", code, message)
	}

	// Acquire the heavy-job lane before any LLM/TTS/render work. A busy lane
	// returns a deferral: the job goes back to RETRY_WAIT without consuming an
	// attempt and without holding its lease (ticket 16, P1-6).
	if release, deferred := h.acquireLongformLane(env); deferred != nil {
		return nil, deferred
	} else if release != nil {
		defer release()
	}

	if h.log != nil {
		h.log.Info("handling script.generate job",
			zap.String("job_id", j.ID),
			zap.String("preset", string(env.Preset)),
			zap.Int("items", len(env.Items)))
	}
	// A single final-job request with several output languages is one API/job
	// submission, but its videos are separate durable runs. Keep the run and
	// render lifecycle independent per target, and execute them in the caller's
	// language order so only one final video occupies the render lane at a time.
	if len(env.Items) == 1 && env.FinalJob && len(env.Items[0].Output.Languages) > 1 {
		if run == nil {
			return nil, fmt.Errorf("multilingual final job requires its durable parent run")
		}
		return h.executeFinalJobLanguageRuns(ctx, j, run, tools)
	}
	if h.durableRunner != nil && h.runRepo != nil && len(env.Items) == 1 && run == nil {
		// A single-item durable generation must be submitted through the
		// canonical script endpoint, which commits the complete request to the
		// run ledger before enqueueing. Accepting a generic /api/jobs payload
		// here used to fall through to the legacy dispatcher with no canonical
		// source record; clip runs then reached generation with source.type="".
		return nil, job.NewClassifiedFailure(
			job.FailureConfiguration,
			"RUN_LEDGER",
			"DURABLE_RUN_MISSING",
			"single-item script.generate requires a durable run; submit through POST /api/script/generate",
		)
	}

	// Single-item jobs use the durable capability runtime so the same
	// CanonicalTimeline and RenderPlan flow reaches the canonical Velox
	// executor. Batch jobs retain the existing fan-out dispatcher until
	// their per-item runtime is migrated to the same port.
	if h.durableRunner != nil && len(env.Items) == 1 && run != nil {
		runRequest, buildErr := buildDurableRunRequest(env, run)
		if buildErr != nil {
			noteRunLedgerFailure(h.log, "fail_run", run.ID, h.runRepo.FailRun(ctx, scriptgen.FailRunInput{RunID: run.ID, FailedStage: scriptgen.StageCompilingAudio, ErrorCode: "INVALID_GENERATION_REQUEST", ErrorMessage: buildErr.Error()}))
			return nil, fmt.Errorf("generate job handler: build durable request: %w", buildErr)
		}
		parentLink := job.ParentLinkFromPayload(j.Payload)
		execution := scriptgen.ExecutionContext{
			RootJobID:     run.ID,
			JobID:         j.ID,
			ParentJobID:   parentLink.ParentJobID,
			ProjectID:     j.Project,
			VideoID:       j.VideoName,
			CorrelationID: j.CorrelationID,
		}
		h.durableRunner.ExecuteWithContext(ctx, run.ID, runRequest, execution)
		updated, getErr := h.runRepo.Get(ctx, run.ID)
		if getErr != nil {
			// The runner often ends with a dead ctx (deadline exhausted while
			// failing the run). A Get against that ctx reports the meaningless
			// `read durable run result: context canceled` and MASKS the real
			// terminal outcome, which the durable ledger already owns (measured
			// on the live ledger: the failure messages of an entire class of runs
			// were drowned in "context canceled"). Retry detached so the job
			// routes on the TRUE durable error, not on the read that raced the
			// cancellation.
			updated, getErr = h.readRunOutcomeDetached(ctx, run.ID)
		}
		if getErr != nil {
			return nil, fmt.Errorf("generate job handler: read durable run result: %w", getErr)
		}
		if updated == nil || updated.Status != scriptgen.RunStatusCompleted {
			if stalled := stalledRunError(updated, time.Now().UTC()); stalled != nil {
				return nil, stalled
			}
			// A failed run that still has its OWN retry budget left is WAITING,
			// not dead. The run scheduled its next attempt (NextRetryAt) before
			// ending this one — the same shape as any other external wait — so the
			// handler hands the JOB's attempt back as a deferral instead of failing
			// it. Failing here is what orphaned the run's schedule: the job went
			// FAILED + dead-lettered while `next_retry_at` pointed at a retry nobody
			// would ever run (ShouldRetry has no production caller; the job attempt
			// IS the driver), and a live `video.create`/generate died with work
			// still in flight.
			//
			// The deferral spends none of the job's retry budget (kernel/job
			// OutcomeDeferred) and the next attempt re-enters ExecuteWithContext,
			// which resumes the run from its checkpoint. The loop is bounded by the
			// RUN's budget, not the job's: once the run has no retry left
			// (NextRetryAt == nil) the failure below is terminal for both.
			if delay, pending := pendingRunRetry(updated); pending && h.log != nil {
				h.log.Info("durable run failed with a retry scheduled — deferring the job instead of failing it",
					zap.String("job_id", j.ID),
					zap.String("run_id", updated.ID),
					zap.Int("run_attempt", updated.AttemptCount),
					zap.Duration("delay", delay))
			}
			outcomeErr := incompleteRunError(updated)
			// A deterministic/configuration failure cannot change on retry: the
			// durable request is immutable by construction. Clear the run's
			// scheduled retry so the ledger does not advertise work nobody will
			// run, then fail the job permanently.
			if classified, ok := job.ClassifiedFailureFrom(outcomeErr); ok && classified.Permanent() {
				if h.log != nil {
					h.log.Warn("durable run failed deterministically — clearing the scheduled retry",
						zap.String("job_id", j.ID),
						zap.String("run_id", updated.ID),
						zap.String("failure_class", string(classified.Class)),
						zap.String("run_stage", classified.Stage),
						zap.String("run_code", classified.Code))
				}
				h.clearRunRetrySchedule(ctx, updated)
			}
			return nil, outcomeErr
		}
		// The durable runner owns generation/render execution, but the broker
		// still requires the same canonical artifact manifest as the legacy
		// dispatcher path. Rehydrate the domain result and use the single
		// artifact persister; never return a successful artifact-producing job
		// without its manifest sidecar.
		domainResult := scriptgen.DurableResultToDomain(updated.Result)
		if domainResult == nil {
			return nil, fmt.Errorf("generate job handler: durable result is empty")
		}
		artifacts, persistErr := processor.PersistGeneratedArtifactsWithOptions(ctx, h.tempRoot, j.ID, domainResult,
			processor.PersistOptionsFromFlags(runRequest.SkipScriptJSONDrivePublication, runRequest.PublishFinalAudioToDrive, runRequest.PublishFinalVideoToDrive, runRequest.Delivery),
			h.log)
		if persistErr != nil {
			return nil, fmt.Errorf("generate job handler: durable artifact persistence: %w", persistErr)
		}
		manifest := buildManifestFromArtifacts(j.ID, artifacts)
		if validateErr := manifest.Validate(); validateErr != nil {
			return nil, fmt.Errorf("generate job handler: durable artifact manifest: %w", validateErr)
		}
		// stage_progress is the same key the batch children publish, so a parent
		// aggregator merges a durable run's stages (including `render`, which
		// only the durable lane produces) exactly like an item child's.
		return map[string]any{
			"run_id":         run.ID,
			"parent_state":   "completed",
			"result":         updated.Result,
			"stage_progress": domainResult.StageProgress,
			job.ManifestKey:  manifest,
		}, nil
	}

	result, dispatchErr := h.dispatcher.Dispatch(ctx, j, env, tools)
	if run != nil {
		if dispatchErr != nil {
			noteRunLedgerFailure(h.log, "fail_run", run.ID, h.runRepo.FailRun(ctx, scriptgen.FailRunInput{
				RunID:        run.ID,
				FailedStage:  scriptgen.StageFailed,
				ErrorCode:    "SCRIPT_GENERATION_FAILED",
				ErrorMessage: dispatchErr.Error(),
			}))
		} else if parentState, _ := result["parent_state"].(string); parentState == "waiting_children" {
			// The parent aggregator owns terminal completion for batches. The
			// run stays RUNNING in the scene-generation phase while children
			// produce their per-item text.
			noteRunLedgerFailure(h.log, "stage_waiting_children", run.ID,
				h.runRepo.UpdateStage(ctx, run.ID, scriptgen.RunStatusRunning, scriptgen.StageGeneratingSceneText))
		} else {
			// The terminal projection: a dropped write here leaves a run the
			// caller was told COMPLETED still persisted as RUNNING.
			noteRunLedgerFailure(h.log, "stage_completed", run.ID,
				h.runRepo.UpdateStage(ctx, run.ID, scriptgen.RunStatusCompleted, scriptgen.StageCompleted))
		}
	}
	return result, dispatchErr
}

// buildDurableRunRequest combines the submitted envelope with the durable
// run's canonical document intent. Submission payload and pipeline_run are
// committed by separate boundaries, so the persisted run—not a potentially
// divergent job envelope—owns whether Docs publication was requested.
func buildDurableRunRequest(_ *domainScript.GenerationEnvelopeV2, run *scriptgen.GenerationRun) (scriptgen.GenerateRequest, error) {
	if run == nil {
		return scriptgen.GenerateRequest{}, fmt.Errorf("generate job handler: durable run is required")
	}
	// The persisted request is the canonical execution payload. Rebuilding it
	// from the job envelope lets a retry execute a payload that differs from
	// the one the run ledger approved. The envelope is only the submission
	// shape; it is never a second source for a durable run.
	return run.Request, nil
}

const runStalledAfter = 30 * time.Minute

// RunStalledError is the typed terminal classification for a RUNNING run whose
// lease has expired. It is deliberately distinct from a retryable failure.
type RunStalledError struct {
	RunID string
	Age   time.Duration
}

func (e *RunStalledError) Error() string {
	if e == nil {
		return "RUN_STALLED"
	}
	return fmt.Sprintf("RUN_STALLED: run %s has been RUNNING for %s without a lease", e.RunID, e.Age.Round(time.Second))
}

func stalledRunError(run *scriptgen.GenerationRun, now time.Time) error {
	if run == nil || run.Status != scriptgen.RunStatusRunning || run.UpdatedAt.IsZero() {
		return nil
	}
	age := now.Sub(run.UpdatedAt)
	if age <= runStalledAfter {
		return nil
	}
	return &RunStalledError{RunID: run.ID, Age: age}
}

// durableRunOutcomeReadTimeout bounds the detached re-read of the durable run
// outcome. It is a pure SQLite read of a row that already exists, so the bound
// only protects against a wedged DB — never against the run itself.
const durableRunOutcomeReadTimeout = 5 * time.Second

// readRunOutcomeDetached re-reads the durable run with the cancellation
// stripped (a bounded context.WithoutCancel): the ctx that drove the attempt
// may already be dead, but the run ledger is not, and the run's own
// error_code/error_message is the outcome the job must route on.
func (h *GenerateJobHandler) readRunOutcomeDetached(ctx context.Context, runID string) (*scriptgen.GenerationRun, error) {
	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), durableRunOutcomeReadTimeout)
	defer cancel()
	return h.runRepo.Get(detached, runID)
}

// incompleteRunError decides what a durable run that did NOT reach COMPLETED
// means for the JOB: a deferred wait, or a real failure.
//
// It is the ONE owner of that translation, so the handler body stays a straight
// line and the decision is unit-testable without a Runner.
func incompleteRunError(updated *scriptgen.GenerationRun) error {
	if updated == nil {
		return fmt.Errorf("generate job handler: durable run did not complete: run ledger row is missing")
	}
	status := strings.TrimSpace(string(updated.Status))
	if status == "" {
		status = "UNKNOWN_STATUS"
	}
	stage := strings.TrimSpace(string(updated.FailedStage))
	if stage == "" {
		stage = "UNKNOWN_STAGE"
	}
	code := strings.TrimSpace(updated.ErrorCode)
	if code == "" {
		code = "NO_ERROR_CODE"
	}
	message := strings.TrimSpace(updated.ErrorMessage)
	if message == "" {
		message = "no error message recorded"
	}
	summary := fmt.Sprintf(
		"run=%s status=%s stage=%s run attempt %d/%d code=%s message=%s",
		updated.ID, status, stage, updated.AttemptCount, scriptgen.MaxRetries, code, message)
	class := classifyRunFailure(stage, code, message)
	// Only a retryable class may become a WAIT. A deterministic or configuration
	// failure is terminal even when the runner scheduled a retry: the request is
	// immutable, so the retry would replay the same verdict and pay the whole
	// downstream cost again.
	if class.Retryable() {
		if delay, pending := pendingRunRetry(updated); pending {
			return job.DeferredAfter(delay, fmt.Sprintf(
				"durable run %s class=%s retry_at=%s", summary, class, updated.NextRetryAt.UTC().Format(time.RFC3339)))
		}
	}
	return job.NewClassifiedFailure(class, stage, code,
		fmt.Sprintf("generate job handler: durable run failed: %s", summary))
}

// clearRunRetryScheduleTimeout bounds the detached write that removes a retry
// schedule the handler has just proven unreachable. The ctx that drove the
// attempt may already be dead; the ledger write must not inherit it.
const clearRunRetryScheduleTimeout = 5 * time.Second

// clearRunRetrySchedule removes the run's scheduled retry while preserving its
// real failure facts (stage/code/message/attempt). Without this, a
// deterministic failure leaves a `next_retry_at` pointing at a retry nobody will
// run — the exact orphan the deferral comment warns about.
func (h *GenerateJobHandler) clearRunRetrySchedule(ctx context.Context, run *scriptgen.GenerationRun) {
	if h == nil || h.runRepo == nil || run == nil {
		return
	}
	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), clearRunRetryScheduleTimeout)
	defer cancel()
	noteRunLedgerFailure(h.log, "clear_permanent_retry", run.ID, h.runRepo.FailRun(detached, scriptgen.FailRunInput{
		RunID:        run.ID,
		FailedStage:  run.FailedStage,
		ErrorCode:    run.ErrorCode,
		ErrorMessage: run.ErrorMessage,
		AttemptCount: run.AttemptCount,
		NextRetryAt:  nil,
	}))
}

// pendingRunRetry reports whether a durable run that did NOT complete is still
// waiting on its own retry, and for how long.
//
// It is the single predicate behind "this failure is a WAIT, not an ending",
// and it is deliberately narrow:
//
//   - only a FAILED run qualifies (a run in any other state has not decided),
//   - only while the RUN still has budget (AttemptCount < MaxRetries) and the
//     runner actually wrote an instant (NextRetryAt != nil) — the runner clears
//     that pointer exactly when the budget is exhausted, which is what makes
//     the deferral loop terminate,
//   - a schedule already due yields a zero delay, and the worker fills the
//     deployment default; the wait is never negative.
//
// The run owns the cadence (RetryDelay in the runner), the job owns the wait
// accounting (kernel/job deferral: no retry consumed); keeping the predicate
// here means the two policies cannot disagree about what "still waiting" means.
func pendingRunRetry(run *scriptgen.GenerationRun) (time.Duration, bool) {
	if run == nil || run.Status != scriptgen.RunStatusFailed {
		return 0, false
	}
	if run.AttemptCount >= scriptgen.MaxRetries || run.NextRetryAt == nil {
		return 0, false
	}
	if delay := time.Until(*run.NextRetryAt); delay > 0 {
		return delay, true
	}
	return 0, true
}
