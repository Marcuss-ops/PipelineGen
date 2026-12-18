// Package scriptgeneration — runner.go owns durable stage orchestration and
// the public Runner contract. Phase implementations live in runner_phase_*.go.
// On retry, Execute reads the run from the repo and skips checkpointed stages.
package scriptgeneration

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"

	capcheckpoint "github.com/Marcuss-ops/PipelineGen/internal/capabilities/checkpoint"
	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptrunner "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runner"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/semanticcache"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/semanticplan"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	semantic "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
	"go.uber.org/zap"
)

// Runner executes the durable script generation stages.
// Each stage is checkpointed so a retry resumes from the last
// failed stage.
type Runner struct {
	repo                  RunRepository
	textGen               TextGenerator
	translator            Translator
	voiceoverGen          VoiceoverGenerator
	combinedAudioRenderer CombinedAudioRenderer
	// audioAssetSource turns the run's BGM/SFX asset_ids into verified
	// local paths + certified durations before the audio plan is compiled.
	// Nil means the audio intent block is not resolvable — a run that
	// carries BGM/SFX intents fails closed in the audio-compile phase.
	audioAssetSource        contract.AudioAssetSource
	overlayBackgroundSource OverlayBackgroundSource
	// overlayClipFetcher materializes the certified per-item overlay renders
	// that the local final-video join places on the plan timeline. Nil keeps
	// the historical audio-only deliverable (no join, no failure).
	overlayClipFetcher  OverlayClipFetcher
	overlayJoinEncoder  mediaexec.EncoderPolicy
	overlayJoinTempRoot string
	workspaceTempRoot   string
	scriptPersistence   ScriptPersistence
	recorder            ExecutionRecorder
	sceneCommitObserver SceneCommitObserver
	vidRushBarrier      VidRushBarrier
	vidRushTiming       VidRushTimingRecorder
	// jobStageSink mirrors durable run stages into job_stage_status rows of
	// the single-item job; jobStages maps runID -> open job stage state.
	jobStageSink    job.JobStageStatusStore
	jobProgressSink JobProgressSink
	jobStages       sync.Map
	vidRushPipeline *VidRushPipeline
	// semanticCache deduplicates the pure VisualNER and phrase-selection
	// calls across scenes and retries served by this long-lived Runner.
	semanticCache     *semanticcache.SemanticCache
	phraseAligner     contract.PhraseAligner
	localizedIdentity LocalizedIdentityMatcher
	finalJobSubmitter FinalJobSubmitter
	// overlayModelHandoff unloads resident inference models after image
	// verification has completed and before GPU overlay rendering begins.
	overlayModelHandoff         func(context.Context) error
	finalJobCapabilityPreflight func(context.Context, contract.GenerateRequest) error
	// finalJobAssetWarmer is the t=0 prewarm hook. It is advisory: a nil hook
	// or a failed request never changes the run's outcome.
	finalJobAssetWarmer   func(context.Context, string, contract.GenerateRequest)
	sceneSemanticAnalyzer SceneSemanticAnalyzer

	// ttsConcurrency bounds the TTS voiceover worker pool: the voiceover
	// phase fans out scene×language synthesis to at most this many concurrent
	// calls. It defaults to DefaultTTSConcurrency; SetTTSConcurrency overrides
	// it. Rust final-audio render stays single-threaded.
	ttsConcurrency int
	// nlpConcurrency bounds the NLP/entity-extraction fan-out: how many
	// scene enrichments the SceneReadyCoordinator and the translated-NLP pass
	// may run at once. It defaults to DefaultNLPConcurrency; SetNLPConcurrency
	// overrides it. It MUST be the authoritative bound on this fan-out: the
	// configured scripts.nlp_concurrency already governs the Ollama gate, so
	// hard-coding the constant here would silently ignore an operator lowering
	// the pool to stop extraction from competing with TTS/LLM inference on the
	// same host.
	nlpConcurrency int
	// translationConcurrency bounds concurrent scene×language translation calls.
	translationConcurrency int
	// translationTimeout bounds ONE translation request, batched or per-scene.
	// Zero means DefaultTranslationTimeout; SetTranslationTimeout overrides it.
	// It is deliberately separate from the generation client's timeout: the
	// generation budget is minutes, a translation is a short round-trip.
	translationTimeout time.Duration
	// overlayRenderConcurrency bounds the multilingual overlay render fan-out:
	// how many per-language OverlayPlans the overlay_render phase may have in
	// flight against RenderingGen at once. It defaults to
	// DefaultOverlayRenderConcurrency (2); SetOverlayRenderConcurrency overrides
	// it. It is the bounded admission bound for the stage that used to be a
	// serial per-language render loop, so N languages no longer wait
	// sequentially on Chronon. Raising it must be certified for
	// byte-determinism before the operator moves beyond 2.
	overlayRenderConcurrency int

	// audioRenderOverlap runs frozen-plan audio compile alongside the already
	// dispatched localized scene renders. The serial path remains available as
	// an operator rollback; pending joins are scoped by run ID.
	audioRenderOverlap bool
	pendingRenderMu    sync.Mutex
	pendingRenderJoins map[string]*localizedRenderJoin

	// vidRushRegistry is the per-run VidRush wiring registry. beginVidRush
	// registers the fresh coordinator for its run so concurrent runs on this
	// shared Runner never observe each other's coordinator (the pre-registry
	// design stored the coordinator in the single observer/barrier/timing
	// fields, so run B overwrote run A's wiring and A's scene commits landed
	// in B's coordinator, failing closed with a run mismatch). The single
	// fields below remain as the injection seam for tests and as the fallback
	// when a run has no registered wiring.
	vidRushRegistry *vidrush.WiringRegistry

	// overlayCanvas is the target render canvas for the derived OverlayPlan.
	// Zero means the production contract default (1920×1080 @ 24 FPS) applies.
	overlayCanvas OverlayCanvasSpec

	// overlayRegistry is the canonical entity type→template registry used
	// by the overlay intent planner. Nil means overlay intent planning is
	// skipped (no overlay intents created).
	overlayRegistry *capmodel.ChrononOverlayRegistry

	// overlayPrepareEnqueuer submits the overlay.prepare job for the run's
	// pre-timing OverlayIntents. Nil means prepare is not registered (a
	// legitimate no-op for environments without a RenderingGen queue);
	// non-nil is fail-closed (an enqueue error fails the run).
	overlayPrepareEnqueuer OverlayPrepareEnqueuer
	overlayRenderEnqueuer  OverlayRenderEnqueuer
	// localizedRenderEnqueuer is the per-(scene, language) localized render
	// fan-out. Nil means render is not registered (no-op); non-nil is
	// fail-closed. It is the seam the SceneTextReady fan-out fires the moment
	// one scene's translation + TTS for a language are ready.
	localizedRenderEnqueuer LocalizedRenderEnqueuer
	frameCertificateReader  FrameCertificateReader

	// checkpoints is the optional durable per-unit checkpoint resolver. Nil
	// keeps the legacy best-effort idempotency (restored partial result
	// only); when wired, unit reuse (resume) is additionally gated by the
	// durable checkpoint — input fingerprint + artifact verification +
	// processor version — and completed units are recorded durably.
	checkpoints *capcheckpoint.Resolver

	// artifactCheckpoints is the optional per-artifact body store. During the
	// first rollout only localized_render is dual-written, behind
	// artifactCheckpointDualWrite, and resumed behind artifactCheckpointResume.
	// The whole-result envelope stays the first recovery authority until the
	// cutover flag removes the per-unit envelope write; stage boundaries keep
	// persisting the envelope in every mode.
	artifactCheckpoints         ArtifactCheckpointRepository
	artifactCheckpointDualWrite bool
	artifactCheckpointResume    bool
	artifactCheckpointCutover   bool
	artifactCheckpointVerifier  capcheckpoint.ArtifactVerifier

	// finalAudioCache reuses a certified master keyed by the audio PLAN, so a
	// retry or a revision that leaves the plan untouched does not re-mix and
	// re-encode it. The durable checkpoint above is job-scoped and can never
	// hit across runs; this cache is content-scoped by construction. Nil
	// disables reuse.
	finalAudioCache *scriptaudio.FinalAudioCache
	// finalAudioCacheAllRuns lets the plan-keyed master cache serve runs that
	// are not final_job. The plan hash is the work identity, so an eval loop
	// that re-runs the same payload must not re-mix and re-encode it; the
	// historical final_job-only gate remains available as a rollback switch
	// (PIPELINEGEN_FINAL_AUDIO_CACHE_ALL_RUNS=0).
	finalAudioCacheAllRuns bool

	// localizedRenderMu fences appends of certified localized-render videos
	// onto the run result. The fan-out enqueues from concurrent TTS workers
	// outside the per-phase apply lock, so the result slice needs its own
	// fence (a data race on LocalizedRenders would corrupt the run record).
	localizedRenderMu sync.Mutex

	// localizedRenderCoalesce merges narrated clip renders of the same clip,
	// language and no-burn-subtitle policy into one max-window render. The
	// window is settable before the first enqueue (tests) and defaults to
	// defaultLocalizedRenderCoalesceWindow. The mutex guards lazy creation.
	localizedRenderCoalesceWindow time.Duration
	localizedRenderCoalesceMu     sync.Mutex
	localizedRenderCoalesce       *localizedRenderCoalescer

	// geocoder resolves grounded place annotations to WGS84 when the request
	// explicitly enables media_plan.provider_policy.geocoding. Nil with an enabled
	// policy fails closed (geocoding.go); nil with the policy absent is the
	// default offline deployment — no enrichment, no maps.
	geocoder capabilitygeocoding.Geocoder
	// mapPlates is the run's ONLY map source: the certified basemap plate
	// resolver wired from the operator manifest. Nil means no map overlay is
	// ever emitted (the planner's fail-closed default).
	mapPlates           capabilityoverlay.PlateResolver
	overlayPlanCompiler OverlayPlanCompiler
	// recorderMu serializes calls into the execution recorder. Production
	// recorders are expected to be durable, but the port is not required to
	// implement internal concurrency; serialization also keeps the lineage
	// contract deterministic during the parallel render fan-out.
	recorderMu sync.Mutex

	// voiceoverPublishDrainer drains the async voiceover publish pool
	// (P0.4: separate TTS pool from publish pool). After the voiceover
	// phase completes, the runner calls Wait() to ensure all Drive
	// uploads + timing publishes + DB commits have finished before
	// audio compile and docs stages read the results. Nil means
	// synchronous publish (backward compat).
	voiceoverPublishDrainer interface{ Wait() }

	// mediaPreflight runs the fail-fast asset verification after normalize
	// and before scene-text generation (P0.5). When wired, it verifies clip
	// assets, fixed-media original audio/source windows, BGM/SFX assets,
	// Drive folders, and watermark assets. Fixed-media requests fail closed
	// when the preflight is not wired; non-fixed legacy tests may omit it.
	mediaPreflight MediaPreflight
	// semanticSearchPlanner executes the semantic production plan's exact
	// source queries against the real retrieval provider and records the
	// measured outcomes. Nil keeps planning offline: the plan and its
	// feedback stay pending, no second provider call is issued.
	semanticSearchPlanner *semanticplan.SemanticSearchBatchPlanner

	log *zap.Logger
}

// SetOverlayModelHandoff wires the explicit inference-to-renderer GPU handoff.
// A nil callback keeps CPU-only and test runtimes unchanged.
func (r *Runner) SetOverlayModelHandoff(handoff func(context.Context) error) {
	if r == nil {
		return
	}
	r.overlayModelHandoff = handoff
}

type vidRushSceneWaiter interface {
	WaitForScene(context.Context, string, int) (scriptpkg.VidRushSegmentResult, error)
}

// NewRunner constructs the Runner with all required ports.
func NewRunner(
	repo RunRepository,
	textGen TextGenerator,
	translator Translator,
	voiceoverGen VoiceoverGenerator,
) *Runner {
	if repo == nil {
		panic("scriptgeneration: RunRepository is required for Runner")
	}
	return &Runner{
		repo:                     repo,
		textGen:                  textGen,
		translator:               translator,
		voiceoverGen:             voiceoverGen,
		recorder:                 noopExecutionRecorder{},
		vidRushRegistry:          vidrush.NewWiringRegistry(),
		semanticCache:            semanticcache.NewSemanticCache(0, 0),
		ttsConcurrency:           DefaultTTSConcurrency,
		nlpConcurrency:           DefaultNLPConcurrency,
		translationConcurrency:   DefaultTranslationConcurrency,
		overlayRenderConcurrency: DefaultOverlayRenderConcurrency,
		audioRenderOverlap:       true,
		pendingRenderJoins:       make(map[string]*localizedRenderJoin),
		log:                      zap.NewNop(),
	}
}

func (r *Runner) beginVidRush(ctx context.Context, runID string, req contract.GenerateRequest) (*VidRushIncrementalCoordinator, error) {
	// Request-level semantic gate: plain text/audio runs have no consumer
	// for per-scene VidRush enrichment, so they skip extraction, provider
	// search, and materialization entirely. Explicit entities/images/media
	// plans still opt in; explicit disabled always wins.
	if !req.NeedsSemanticEnrichment() {
		return nil, nil
	}
	p := r.vidRushPipeline
	if p == nil {
		return nil, nil
	}
	// Fase 1-5 semantic cutover (big-bang): build the SceneIRSegmentEnricher
	// + SemanticProviderResolver from the new ports. The new chain
	// compiles a SceneIR (immutable identity), extracts source-grounded
	// entities via VisualNER, resolves candidates LOCAL FIRST via
	// stockintelligence, ranks via MediaSampler, and certifies via MediaCert.
	nerPort := p.NERPort
	phraseSelector := p.PhraseSelector
	if r.semanticCache != nil {
		nerPort = r.semanticCache.WrapNER(nerPort)
		phraseSelector = r.semanticCache.WrapPhraseSelector(phraseSelector)
	}
	enricher, err := NewSceneIRSegmentEnricher(nerPort, phraseSelector)
	if err != nil {
		return nil, fmt.Errorf("vidrush pipeline: %w", err)
	}
	providerResolver := p.ProviderResolver
	if p.StockResolverPort != nil && p.SamplerPort != nil {
		semanticResolver, err := NewSemanticProviderResolver(p.StockResolverPort, p.SamplerPort)
		if err != nil {
			return nil, fmt.Errorf("vidrush pipeline: %w", err)
		}
		if p.ProviderResolver != nil {
			providerResolver, err = NewSemanticAndFanoutResolver(semanticResolver, p.ProviderResolver)
			if err != nil {
				return nil, fmt.Errorf("vidrush pipeline: %w", err)
			}
		} else {
			providerResolver = semanticResolver
		}
	}
	// Preserve the canonical stock resolver when it is wired; provider
	// registrations, not a vendor-specific special case, control its inputs.
	if p.PlanResolver == nil {
		return nil, fmt.Errorf("scriptgeneration: vidrush pipeline requires a plan resolver")
	}
	plan, err := p.PlanResolver.ResolveVidRushPlan(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("resolve vidrush plan: %w", err)
	}
	// The ingress media policy is an explicit caller contract. Keep it
	// authoritative at the coordinator boundary as well: plan builders may
	// enrich editorial fields, but they must not silently re-enable a provider
	if plan != nil {
		// The run request is the authoritative carrier for Drive output
		// routing. Keep a resolver implementation that returns only the
		// semantic/media portion from losing the folder before the
		// materializer reaches the finalizer.
		if strings.TrimSpace(plan.DriveFolderID) == "" {
			plan.DriveFolderID = textutil.FirstNonEmpty(req.Render.DriveFolderID)
		}
		if r.log != nil {
			r.log.Info("VidRush plan resolved", zap.String("run_id", runID), zap.String("drive_folder_id", strings.TrimSpace(plan.DriveFolderID)), zap.String("title", plan.Title), zap.String("language", plan.Language))
		}
		requestedPolicy := req.MediaPlan.ProviderPolicy
		if requestedPolicy.YouTube != "" ||
			requestedPolicy.InternetImages != "" || requestedPolicy.ImageGeneration != "" {
			plan.MediaPlan.ProviderPolicy = requestedPolicy
		}
	}
	certSpec := p.CertSpec
	if p.CertSpecResolver != nil {
		certSpec = p.CertSpecResolver.ResolveMediaCertSpec(plan)
	}
	backpressure := p.Backpressure
	coordinatorPlan := plan
	optionalFixedScenes := 0
	if plan != nil && (plan.Intro != nil || plan.Outro != nil) {
		// Fixed intro/outro sections can be committed alongside authored
		// verbatim scenes. Keep them optional at the barrier so its exact body
		// count remains the authored segment count while allowing those fixed
		// scene indexes when present.
		if plan.Intro != nil {
			optionalFixedScenes++
		}
		if plan.Outro != nil {
			optionalFixedScenes++
		}
		if !req.ScriptParams.SourceTextVerbatim {
			// The non-verbatim streamer commits generated body scenes first.
			// Fixed sections are materialized later, after its VidRush barrier,
			// so omit them from its required scene plan.
			streamPlan := *plan
			streamPlan.Intro = nil
			streamPlan.Outro = nil
			coordinatorPlan = &streamPlan
		}
	}
	coordinator := NewVidRushIncrementalCoordinatorWithBackpressure(enricher, coordinatorPlan, backpressure)
	coordinator.optionalFixedScenes = optionalFixedScenes
	coordinator.SetSegmentProviderResolver(providerResolver)
	coordinator.SetSegmentMaterializer(p.Materializer)
	coordinator.SetMetrics(p.Metrics)
	// Fase 2 barrier wrap: when the MediaCertifierPort is wired, wrap the
	// coordinator's barrier so a CERTIFIED=false run fails the job even
	// when the inner barrier returned no error.
	barrier := VidRushBarrier(coordinator)
	if p.CertifierPort != nil && plan.HasVisualMediaPlan() {
		// Fail the run at the first scene that cannot satisfy the image
		// target instead of waiting for every scene, TTS and render.
		coordinator.SetImageFanoutSpec(certSpec)
		certBarrier, err := NewMediaCertBarrier(barrier, p.CertifierPort, certSpec)
		if err != nil {
			return nil, fmt.Errorf("vidrush pipeline: %w", err)
		}
		barrier = certBarrier
	}

	r.registerVidRush(runID, vidrush.Wiring{
		Observer: coordinator,
		Barrier:  barrier,
		Timing:   coordinator,
	})
	return coordinator, nil
}

// endVidRush unregisters only this run's VidRush wiring so the run's
// coordinator is released without touching any other concurrent run's wiring.
func (r *Runner) endVidRush(runID string) {
	r.unregisterVidRush(runID)
}

// registerVidRush records the per-run wiring under its run ID. The registry
// owns the mutex and the map; Runner only holds the reference.
func (r *Runner) registerVidRush(runID string, w vidrush.Wiring) {
	if r.vidRushRegistry == nil {
		r.vidRushRegistry = vidrush.NewWiringRegistry()
	}
	r.vidRushRegistry.Register(runID, w)
}

// unregisterVidRush removes the per-run wiring for runID.
func (r *Runner) unregisterVidRush(runID string) {
	if r.vidRushRegistry != nil {
		r.vidRushRegistry.Unregister(runID)
	}
}

// sceneCommitObserverFor resolves the observer for runID: the per-run wiring
// wins when registered; otherwise the single injected seam (tests) is used.
func (r *Runner) sceneCommitObserverFor(runID string) SceneCommitObserver {
	if r.vidRushRegistry != nil {
		if w, ok := r.vidRushRegistry.Lookup(runID); ok {
			return w.Observer
		}
	}
	return r.sceneCommitObserver
}

// vidRushBarrierFor resolves the barrier for runID: the per-run wiring wins
// when registered; otherwise the single injected seam (tests) is used.
func (r *Runner) vidRushBarrierFor(runID string) VidRushBarrier {
	if r.vidRushRegistry != nil {
		if w, ok := r.vidRushRegistry.Lookup(runID); ok {
			return w.Barrier
		}
	}
	return r.vidRushBarrier
}

// vidRushTimingFor resolves the timing recorder for runID: the per-run wiring
// wins when registered; otherwise the single injected seam (tests) is used.
func (r *Runner) vidRushTimingFor(runID string) VidRushTimingRecorder {
	if r.vidRushRegistry != nil {
		if w, ok := r.vidRushRegistry.Lookup(runID); ok {
			return w.Timing
		}
	}
	return r.vidRushTiming
}

// markGenerationStart reports the start of scene-text generation to the run's
// timing recorder, when one is wired.
func (r *Runner) markGenerationStart(runID string, t time.Time) {
	if rec := r.vidRushTimingFor(runID); rec != nil {
		rec.MarkGenerationStart(t)
	}
}

// markGenerationComplete reports that generation finished emitting stable
// scenes to the run's timing recorder, when one is wired.
func (r *Runner) markGenerationComplete(runID string, t time.Time) {
	if rec := r.vidRushTimingFor(runID); rec != nil {
		rec.MarkGenerationComplete(t)
	}
}

// waitForVidRush awaits the final incremental-VidRush barrier for this run
// when one is wired. A nil barrier is a safe no-op (batch workflows may
// enrich the whole document later); when present, a barrier error fails the
// run fail-closed and no results are returned. On success it returns the
// fenced, canonically ordered per-scene enrichment results so the caller can
// project the durable entity aggregate onto the result surface.
func (r *Runner) waitForVidRush(ctx context.Context, runID string) ([]scriptpkg.VidRushSegmentResult, error) {
	barrier := r.vidRushBarrierFor(runID)
	if barrier == nil {
		return nil, nil
	}
	return barrier.WaitForVidRush(ctx, runID)
}

// waitForVidRushScene resolves the narrow per-scene barrier used by the
// streaming SceneTextReady path. Test seams that only expose the document
// barrier return supported=false; the final document-wide pass remains the
// correctness fallback for those callers.
func (r *Runner) waitForVidRushScene(ctx context.Context, runID string, sceneIndex int) (scriptpkg.VidRushSegmentResult, bool, error) {
	observer := r.sceneCommitObserverFor(runID)
	waiter, ok := observer.(vidRushSceneWaiter)
	if !ok {
		return scriptpkg.VidRushSegmentResult{}, false, nil
	}
	result, err := waiter.WaitForScene(ctx, runID, sceneIndex)
	return result, true, err
}

// Execute runs the complete generation workflow for the given run.
// It reads the run from the repository and resumes from the last
// checkpointed stage, skipping already-completed stages.
//
// Resume flow:
//  1. Read GenerationRun from repo (or use provided req for new runs)
//  2. Determine resume stage via ResumeFrom()
//  3. Skip stages before the resume stage
//  4. Execute from resume stage onward with checkpoint after each
//  5. On failure: persist error, return
//  6. On completion: persist final result, mark COMPLETED
//
// The handler must NOT wait for Execute to complete. This method
// is intended to be launched as a goroutine.
func (r *Runner) Execute(ctx context.Context, runID string, req contract.GenerateRequest) {
	r.ExecuteWithContext(ctx, runID, req, NewExecutionContext(runID, req.IdempotencyKey))
}

// ExecuteWithContext is the worker-facing entry point that preserves the
// broker's root/parent/project/video correlation across every stage.
func (r *Runner) ExecuteWithContext(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext) {
	// One run-scoped cache lets the whole-script semantic analysis hand its
	// per-scene entities to the later SceneIR extraction pass.
	ctx = semantic.WithSceneEntityCache(ctx)
	if !r.prepareExecution(ctx, runID, req, &exec) {
		return
	}
	if r.log != nil {
		r.log.Info("scriptgeneration: invalidation policy",
			zap.String("run_id", runID),
			zap.Bool("force_refresh", req.ForceRefresh),
			zap.Strings("invalidation_scope", append([]string(nil), req.InvalidationScope...)))
	}

	r.bindJobStage(runID, exec.JobID)
	r.runExecution(ctx, runID, req, exec)
	r.closeJobStage(ctx, runID)
	r.unbindJobStage(runID)
}

// prepareExecution normalizes and validates the correlation context before any
// workflow I/O. Keeping this boundary separate makes the public entry point
// intentionally small without changing failure handling.
func (r *Runner) prepareExecution(ctx context.Context, runID string, req contract.GenerateRequest, exec *ExecutionContext) bool {
	if exec.JobID == "" {
		exec.JobID = runID
	}
	if exec.RootJobID == "" {
		exec.RootJobID = exec.JobID
	}
	if exec.CorrelationID == "" {
		exec.CorrelationID = req.IdempotencyKey
	}
	if err := exec.Validate(); err != nil {
		if r.log != nil {
			r.log.Warn("scriptgeneration: invalid execution context", zap.Error(err))
		}
		r.failRunWithRetry(ctx, runID, StageNormalizing, err)
		return false
	}
	return true
}

// runExecution performs the ordered workflow after execution context
// validation. It drives the run through its explicit business phases via a
// run-scoped execution wrapper; the wrapper owns the shared timing, metrics,
// checkpoint, error-classification and logging concerns a single time. Each
// phase is an explicit named step below; a phase returning false stops the
// run (a terminal error was already classified and persisted).
func (r *Runner) runExecution(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext) {
	scriptrunner.NewExecution(r, ctx, runID, req, exec).Run()
}
