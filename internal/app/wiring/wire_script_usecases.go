// Package app — wire_script_usecases.go.
//
// AZIONE 2 (July 2026): extracted from wire_script.go. This file owns:
//
//  1. buildScriptUseCases — canonical factory constructing the
//     script-domain use cases consumed by the HTTP handler +
//     the script.generate job handler. Returns the slim 3-tuple
//     (oneUC, manyUC, genJobHandler). Takes the
//     output of buildScriptSourceResolvers plus the ppReg
//     frozen by the orchestrator.
//
//  2. wireScriptChildJobAuditP04 — P0 #4 per-item retry pattern:
//     registers script.generate_item handler + wires the fanout
//     broker adapter to GenerateManyUseCase.
//
//  3. scriptItemFanoutBrokerAdapter — Pattern 0 adapter bridging
//     jobs.Service.Enqueue to the canonical FanoutItemBroker port
//     consumed by GenerateManyUseCase.ExecuteFanout.
//
// PR-script-deps-slim (July 2026, P1): sectionRegen +
// cacheEvictionUC were RETIRED from buildScriptUseCases —
// the corresponding HTTP routes (RegenerateSection +
// EvictCache) were always 503 because the handler fields
// were never assigned; per godlike/07 no-fake-availability
// the dead construction is dropped from the factory return
// tuple.
//
// Both retired stubs are now FULLY REMOVED from the project
// (SectionRegenerator in the previous push, CacheEvictionUseCase
// in this push). See the deprecation note in
// script_runtime_ports.go for SectionRegenerator; see
// engine.go’s memoryGateChecker doc for CacheEvictionUseCase.
//
// Package boundary: same `package app` as wire_script.go. The
// factory is a pure-builder; P04 audit wiring + broker adapter
// live in the same file because they are the only consumers of
// the use-case cluster this factory constructs.
//
// Cross-references:
//   - internal/app/wire_script.go: the caller (wireScriptFlow
//     invokes buildScriptUseCases then wireScriptChildJobAuditP04).
//   - internal/app/wire_script_resolvers.go: the sibling factory
//     that produces normCfg, sourceReg, clipSourceBuilder,
//     clipSearchPort (AZIONE 2 companion file).
//   - internal/capabilities/scripts/usecase: use-case constructors.
//   - internal/capabilities/scripts/jobs: GenerateJobHandler,
//     ScriptGenerateItemPayload, FanoutItemBroker port.
//   - internal/capabilities/scripts/ports: VoiceoverGroupsAdapter.
//   - internal/capabilities/assets/destination: Resolver (canonical
//     concrete post-2026-07-22 PR-VOICEOVER-GROUPSRESOLVER-RETIRE;
//     retired the legacy type-alias shim at
//     internal/capabilities/voiceover/groups_resolver.go).
//   - internal/capabilities/jobs/queue: appjobs.Service (Enqueue surface).
//   - internal/kernel/job: EnqueueRequest, TypeScriptGenerateItem.
//   - internal/kernel/script: GenerationItemV2, Preset.
package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/destination"
	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	adapters "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters"
	processor "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor"
	jobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/jobs"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	usecase "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/diskbudget"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec"
	topicsourcecache "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/topicsourcecache"

	"go.uber.org/zap"
)

// buildVisualNERBackend returns the canonical BrainRust extractor. Both
// generated narration and entity search share this adapter.
func buildVisualNERBackend(cfg *config.Config, log *zap.Logger) (scriptgen.NERBackend, error) {
	if cfg == nil {
		return nil, fmt.Errorf("build VisualNER backend: config is required")
	}
	binaryPath := strings.TrimSpace(cfg.External.RustVisualNERPath)
	if binaryPath == "" {
		binaryPath = "bin/visualner"
	}
	backend, err := rustexec.NewVisualNERAdapter(rustexec.NewExecutor(binaryPath, cfg.External.FfmpegPath, log))
	if err != nil {
		return nil, fmt.Errorf("build BrainRust VisualNER backend: %w", err)
	}
	return backend, nil
}

// buildScriptUseCases constructs the script-domain use-case cluster
// consumed by the HTTP handler + the script.generate job handler.
// The factory is a pure-builder — zero side effects (no job
// registration, no module wiring). The orchestrator (wireScriptFlow)
// is responsible for registering jobs, wiring the handler, and
// mounting the HTTP module.
//
// PR-script-deps-slim (July 2026, P1): returns the slim 3-tuple
// (oneUC, manyUC, genJobHandler). The pre-slim 6-tuple
// also returned SectionRegenerator + CacheEvictionUseCase; those
// were RETIRED because the corresponding HTTP routes
// (RegenerateSection + EvictCache) were always 503 — the
// ScriptFlowHandler never assigned the fields. Both retired stubs
// have now been fully removed (file + service entry + port/bundle).
func buildScriptUseCases(
	cfg *config.Config,
	root *ComposeRoot,
	normCfg processor.NormalizationConfig,
	sourceReg *processor.SourceRegistry,
	ppReg *adapters.PostProcessorRegistry,
	clipSearchPort scriptports.AssetSearchPort,
	clipSourceBuilder *usecase.ClipSourceBuilder,
	log *zap.Logger,
) (
	*gencore.GenerateOneUseCase,
	*usecase.GenerateManyUseCase,
	*jobs.GenerateJobHandler,
	error,
) {
	engine := root.AI.ScriptEngine

	// ── GenerateOneUseCase (single-item pipeline) ───────────────
	oneUC := gencore.NewGenerateOneUseCase(normCfg, sourceReg, engine, ppReg, log)
	visualNER, nerErr := buildVisualNERBackend(cfg, log)
	if nerErr != nil {
		return nil, nil, nil, fmt.Errorf("wireScriptFlow: build NER backend: %w", nerErr)
	}
	phraseSelector, phraseErr := rustexec.NewSemanticEngineAdapter(rustexec.NewSemanticEngineExecutor(cfg.External.RustSemanticEnginePath, cfg.External.FfmpegPath, log))
	if phraseErr != nil {
		return nil, nil, nil, fmt.Errorf("wireScriptFlow: build phrase selector: %w", phraseErr)
	}
	// The editorial gate is Rust-owned since the 2026-11-18 cutover: script-qa's
	// `quality_gate` operation is the only implementation, so it is wired
	// unconditionally. There is no Go fallback and no opt-in switch.
	oneUC.SetQualityGate(phraseSelector)
	log.Info("wireScriptFlow: Rust quality_gate wired",
		zap.String("binary", cfg.External.RustSemanticEnginePath))
	if enricher, enrichErr := scriptgen.NewSceneIRSegmentEnricher(visualNER, phraseSelector); enrichErr != nil {
		return nil, nil, nil, fmt.Errorf("wireScriptFlow: build SceneIR enricher: %w", enrichErr)
	} else {
		oneUC.SetSegmentEnricher(enricher)
		log.Info("wireScriptFlow: batch SceneIR/VisualNER enricher wired", zap.String("backend", "brainrust"))
	}
	if cfg.External.RustMusclesPath != "" {
		oneUC.SetAudioProcessor(rustexec.NewConfiguredVideoProcessor(cfg.External.RustMusclesPath, cfg.External.FfmpegPath, root.MediaExec.Policy, root.MediaExec.Profile, log))
		log.Info("wireScriptFlow: canonical Rust audio renderer wired to GenerateOneUseCase")
	}
	oneUC.SetVidRushCache(vidrushCachePort(root, log))
	if root.AI.MemorySvc != nil {
		oneUC.SetMemoryService(root.AI.MemorySvc)
		log.Info("wireScriptFlow: gemmamemory service wired to GenerateOneUseCase")
	}
	if root.CacheDB != nil && root.CacheDB.DB != nil {
		oneUC.SetTopicSourceCache(topicsourcecache.NewRepository(root.CacheDB.DB))
	}

	// ── Voiceover group → folder routing ────────────────────────
	voRootID := strings.TrimSpace(cfg.Drive.VoiceoverFolder())
	if voRootID != "" && root.Search != nil && root.Search.AssetTreeService != nil {
		if gr, grErr := destination.NewResolver(root.Search.AssetTreeService, log); grErr == nil {
			voAdapter := scriptports.NewVoiceoverGroupsAdapter(gr)
			oneUC.SetVoiceoverRouting(voAdapter, voRootID)
			log.Info("wireScriptFlow: voiceover_group -> folder_id resolver wired (fix/voiceover-group-resolver)",
				zap.String("voiceover_root", voRootID))
		} else {
			log.Warn("wireScriptFlow: failed to build voiceover groups resolver — voiceover_group routing disabled",
				zap.Error(grErr))
		}
	}

	// ── GenerateManyUseCase (multi-item fanout) ─────────────────
	manyUC := usecase.NewGenerateManyUseCase(log)
	manyUC.SetConcurrency(normCfg.MaxBatchWorkers)

	// ── Generate job handler ────────────────────────────────────
	genJobHandler := jobs.NewGenerateJobHandler(oneUC, manyUC, log)
	genJobHandler.SetArtifactTempRoot(cfg.Storage.TempPath())
	// One lane per process. A multi-worker deployment needs the documented
	// job_lanes row variant instead; until then this bounds THIS process.
	genJobHandler.SetLongformLane(
		cfg.Jobs.ScriptLongformMaxConcurrent,
		cfg.Jobs.ScriptLongformMinScenes,
		cfg.Jobs.ScriptLongformRetrySeconds,
	)
	genJobHandler.SetVerbatimLane(
		cfg.Jobs.ScriptVerbatimMaxConcurrent,
		cfg.Jobs.ScriptLongformMinScenes,
		cfg.Jobs.ScriptLongformRetrySeconds,
	)
	// Shared mount admission gate (#136): heavy longform jobs reserve bytes on
	// the data mount before starting so a near-full disk defers new work
	// instead of hitting ENOSPC mid-render. Disable only in an authorized
	// emergency rollback (config flag), never delete the gate in code.
	if cfg.Jobs.DiskAdmissionEnabled {
		gate, gateErr := diskbudget.New(diskbudget.Config{
			Path:              cfg.Storage.DataDir,
			WarningPercent:    float64(cfg.Jobs.DiskAdmissionWarningPercent),
			StopPercent:       float64(cfg.Jobs.DiskAdmissionStopPercent),
			HysteresisPercent: float64(cfg.Jobs.DiskAdmissionHysteresisPercent),
			ReserveBytes:      int64(cfg.Jobs.DiskAdmissionReserveMB) << 20,
			ReservationTTL:    time.Duration(cfg.Jobs.DiskAdmissionTTLSeconds) * time.Second,
		}, diskbudget.Options{})
		if gateErr != nil {
			log.Warn("wireScriptFlow: disk admission gate disabled — invalid config", zap.Error(gateErr))
		} else {
			genJobHandler.SetDiskAdmissionGate(newDiskAdmissionAdapter(gate), int64(cfg.Jobs.DiskAdmissionEstimateMB)<<20)
			log.Info("wireScriptFlow: shared disk admission gate wired",
				zap.String("path", cfg.Storage.DataDir),
				zap.Int("stop_percent", cfg.Jobs.DiskAdmissionStopPercent),
				zap.Int("reserve_mb", cfg.Jobs.DiskAdmissionReserveMB),
				zap.Int("estimate_mb", cfg.Jobs.DiskAdmissionEstimateMB))
		}
	}
	// Wake a longform job parked on the lane-busy deferral the moment the
	// running longform releases its slot (no waiting for the retry cadence).
	if root != nil && root.Jobs != nil && root.Jobs.Repo != nil {
		repo := root.Jobs.Repo
		genJobHandler.SetLongformLaneOnRelease(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, err := repo.RequeueDeferredLongform(ctx, "script longform lane busy"); err != nil && log != nil {
				log.Warn("script longform lane release wake-up failed", zap.Error(err))
			}
		})
	}

	return oneUC, manyUC, genJobHandler, nil
}

// wireScriptChildJobAuditP04 wires the P0 #4 per-item retry pattern:
// child handler registration + fanout broker adapter.
// Extracted from wire_script.go (AZIONE 2, July 2026).
func wireScriptChildJobAuditP04(
	jobsSvc *appjobs.Service,
	oneUC *gencore.GenerateOneUseCase,
	manyUC *usecase.GenerateManyUseCase,
	normCfg processor.NormalizationConfig,
	log *zap.Logger,
) error {
	if jobsSvc == nil {
		return fmt.Errorf("P0 #4 audit wiring: jobs service is required (nil-broken composition root)")
	}
	if oneUC == nil {
		return fmt.Errorf("P0 #4 audit wiring: GenerateOneUseCase is required (nil-broken composition)")
	}
	if manyUC == nil {
		return fmt.Errorf("P0 #4 audit wiring: GenerateManyUseCase is required (nil-broken composition)")
	}

	// 1. Construct the per-item child worker.
	itemHandler := jobs.NewScriptGenerateItemJobHandler(
		oneUC, // satisfies GenerateOneExecutor port via Go interface satisfaction
		log,
	)
	if err := itemHandler.Register(jobsSvc); err != nil {
		return fmt.Errorf("register script.generate_item handler: %w", err)
	}

	// 2. Wire the FanoutItemBroker adapter (emits N child jobs to the
	//    broker when the multi-item path fans out).
	broker := newScriptItemFanoutBrokerAdapter(jobsSvc, log)
	manyUC.SetFanoutBroker(broker)
	if log != nil {
		log.Info("P0 #4 audit wiring: FanoutItemBroker wired to GenerateManyUseCase",
			zap.Int("max_concurrency", normCfg.MaxBatchWorkers))
	}

	// 3. ScriptParentAggregator is constructed + lifecycle-owned in
	//    startBackgroundJobs (go) — NOT here. The aggregator
	//    ticker uses the server's runtime context (signal.NotifyContext),
	//    not context.Background(). See Commit 4 (P0 #9 lifecycle ownership).

	return nil
}

// scriptItemFanoutBrokerAdapter is the thin Pattern-0 adapter that
// bridges jobs.Service.Enqueue to the canonical FanoutItemBroker port
// consumed by GenerateManyUseCase.ExecuteFanout.
// Extracted from wire_script.go (AZIONE 2, July 2026).
type scriptItemFanoutBrokerAdapter struct {
	jobsSvc *appjobs.Service
	log     *zap.Logger
}

// newScriptItemFanoutBrokerAdapter constructs the adapter.
func newScriptItemFanoutBrokerAdapter(jobsSvc *appjobs.Service, log *zap.Logger) *scriptItemFanoutBrokerAdapter {
	return &scriptItemFanoutBrokerAdapter{jobsSvc: jobsSvc, log: log}
}

// EnqueueScriptItem satisfies the FanoutItemBroker port. Marshals
// the item to JSON inside a typed ScriptGenerateItemPayload, builds
// a typed EnqueueRequest for the per-item child type, and returns the
// broker-assigned job ID.
func (a *scriptItemFanoutBrokerAdapter) EnqueueScriptItem(
	ctx context.Context,
	parentJobID string,
	itemIndex int,
	item scriptpkg.GenerationItemV2,
	preset scriptpkg.Preset,
) (string, error) {
	typedPayload := jobs.ScriptGenerateItemPayload{
		ParentJobID: parentJobID,
		Item:        item,
		Preset:      preset,
		ItemIndex:   itemIndex,
	}
	payloadBytes, err := json.Marshal(typedPayload)
	if err != nil {
		return "", fmt.Errorf("marshal item payload: %w", err)
	}

	activeKey := fmt.Sprintf("script:item:%s:%d:%s", parentJobID, itemIndex, item.ID)
	correlationID := fmt.Sprintf("%s:item:%d:%s", parentJobID, itemIndex, item.ID)

	req := &job.EnqueueRequest{
		Type:          scriptpkg.TypeGenerateItem,
		Payload:       json.RawMessage(payloadBytes),
		ActiveKey:     activeKey,
		CorrelationID: correlationID,
	}
	ret, err := a.jobsSvc.Enqueue(ctx, req)
	if err != nil {
		return "", fmt.Errorf("enqueue script.generate_item: %w", err)
	}
	if ret == nil || ret.ID == "" {
		return "", fmt.Errorf("enqueue script.generate_item returned empty ID")
	}
	if a.log != nil {
		a.log.Info("P0 #4 audit: child job enqueued",
			zap.String("child_job_id", ret.ID),
			zap.String("parent_job_id", parentJobID),
			zap.String("item_id", item.ID))
	}
	return ret.ID, nil
}
