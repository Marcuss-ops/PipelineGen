// Package app — wire_script.go canonicalises the ScriptFlow module wiring
// outside of the monolithic registry.go.
package wiring

import (
	"context"
	"fmt"
	"os"
	"strings"

	mediasub "github.com/Marcuss-ops/PipelineGen/internal/app/modules/media"
	scriptwiring "github.com/Marcuss-ops/PipelineGen/internal/app/modules/script"
	vidrushwiring "github.com/Marcuss-ops/PipelineGen/internal/app/modules/vidrush"
	vowiring "github.com/Marcuss-ops/PipelineGen/internal/app/modules/voiceover"
	scriptpreflight "github.com/Marcuss-ops/PipelineGen/internal/app/wiring/scriptpreflight"
	assetspersistence "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	assetsearch "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/search"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/channelprofile"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediamemory"
	opsapp "github.com/Marcuss-ops/PipelineGen/internal/capabilities/operations"
	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	adapters "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters"
	processor "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor"
	finaljob "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob"
	scriptjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/jobs"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/submission"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/audio/voicelanguage"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/embeddings"
	module "github.com/Marcuss-ops/PipelineGen/internal/platform/httpserver"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/httpserver/middleware"
	mediafinaljob "github.com/Marcuss-ops/PipelineGen/internal/platform/media/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec"
	ollamaadapters "github.com/Marcuss-ops/PipelineGen/internal/platform/ollama/adapters"
	ollamaclient "github.com/Marcuss-ops/PipelineGen/internal/platform/ollama/client"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/renderinggen"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/runtimefacts"
	sqlitemedia "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/mediamemory"
	sqlitescripts "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/scripts"
	topicsourcecache "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/topicsourcecache"

	"go.uber.org/zap"
)

// visionVerdictClient returns the dedicated vision client when the AI bundle
// has one, falling back to the script-generation client only for partial
// wiring and legacy configurations. The composition root decides the fallback
// once at boot and logs it; this selector must not silently build a second
// client with a different budget.
func visionVerdictClient(root *ComposeRoot) *ollamaclient.Client {
	if root == nil || root.AI == nil {
		return nil
	}
	if root.AI.VisionVerdictClient != nil {
		return root.AI.VisionVerdictClient
	}
	if root.AI.ScriptGen == nil {
		return nil
	}
	return root.AI.ScriptGen.GetClient()
}

func scriptVisualCandidateScorer(root *ComposeRoot) adapters.SemanticCandidateScorer {
	if root == nil || root.AI == nil {
		return nil
	}
	if root.AI.VisionVerdictScorer != nil {
		return root.AI.VisionVerdictScorer
	}
	client := visionVerdictClient(root)
	if client == nil {
		return nil
	}
	return ollamaadapters.NewOllamaPersonImageScorerWithDownloader(client, func(ctx context.Context, candidate scriptpkg.SegmentAssetCandidate) ([]byte, string, error) {
		return vidrush.DownloadVidRushImageForCandidate(ctx, vidrush.ProviderImageHTTPClient(), candidate, vidrush.DefaultVidRushImagePolicy())
	})
}

// wireScriptFlow constructs and registers the ScriptFlow module.
func wireScriptFlow(ctx context.Context, cfg *config.Config, log *zap.Logger, root *ComposeRoot, registry *module.Registry, searchFanOut assetsearch.SearchFanOut) error {
	_ = ctx
	if cfg == nil {
		return fmt.Errorf("wireScriptFlow: config is required")
	}
	if !cfg.Scripts.Capability.Enabled {
		log.Info("wireScriptFlow: script capability disabled by configuration")
		return nil
	}
	// Channel profiles: operator-editable per-channel render defaults
	// (subtitles, watermark, overlay style, SFX, mix policy, phrase-motion
	// pool) resolved at request build by BuildGenerateRequest. The file is
	// OPTIONAL — absent means "no profiles configured" and the feature stays
	// inert — while a file that exists and does not parse fails closed HERE,
	// before any job can render against a half-readable profile set. Editing
	// the file and restarting the server is the whole runtime knob: nothing
	// about RenderingGen changes, and no renderer redeploy is involved.
	if loaded, loadErr := channelprofile.LoadOptional(scriptwiring.ChannelProfilesPath()); loadErr != nil {
		return fmt.Errorf("wireScriptFlow: %w", loadErr)
	} else if loaded {
		log.Info("wireScriptFlow: channel profiles loaded", zap.Int("profiles", len(channelprofile.Snapshot())))
	}
	ready, err := validateScriptFlowDependencies(cfg, root, log)
	if err != nil {
		return err
	}
	if !ready {
		return nil
	}

	// Prefer the canonical per-item voiceover pipeline. Deployments without
	// PostgreSQL media still need scene TTS for script.generate, so they use a
	// local render-intermediate adapter backed by the same audio Processor.
	var voiceGenerator *vowiring.ScriptVoiceoverGenerator
	voPath := cfg.Storage.VoiceoversPath()
	if root.Domains != nil && root.Domains.VoiceoverProcessItem != nil {
		voiceGenerator = vowiring.NewScriptVoiceoverGenerator(root.Domains.VoiceoverProcessItem, voPath, log)
	} else if root.Domains != nil && root.Domains.AudioProcessor != nil {
		voiceGenerator = vowiring.NewLocalScriptVoiceoverGenerator(root.Domains.AudioProcessor, voPath, log)
		log.Info("wireScriptFlow: local ScriptVoiceoverGenerator wired (PostgreSQL media unavailable)", zap.String("output_dir", voPath))
	}
	if voiceGenerator != nil {
		voiceMap := make(map[string]string)
		pitchMap := make(map[string]string)
		rateMap := make(map[string]string)
		if registry, registryErr := BuildLanguageRegistry(ActiveMultilingualConfig(cfg)); registryErr == nil {
			for _, spec := range registry.EnabledLanguages() {
				if spec.EdgeTTSVoice != "" {
					voiceMap[spec.Code] = spec.EdgeTTSVoice
				}
				if spec.EdgeTTSPitch != "" {
					pitchMap[spec.Code] = spec.EdgeTTSPitch
				}
				if spec.EdgeTTSRate != "" {
					rateMap[spec.Code] = spec.EdgeTTSRate
				}
			}
		}
		voiceGenerator.ConfigureVoices(voiceMap)
		voiceGenerator.ConfigurePitches(pitchMap)
		voiceGenerator.ConfigureRates(rateMap)
		root.AI.ScriptVoiceoverGenerator = voiceGenerator
		log.Info("wireScriptFlow: ScriptVoiceoverGenerator wired", zap.String("output_dir", voPath))
	} else {
		log.Warn("wireScriptFlow: ScriptVoiceoverGenerator NOT wired (no voiceover pipeline) — voiceover stage will be skipped")
	}

	setup := buildScriptSourceSetup(cfg, root, log)
	ppReg, vidRushProviders, vidRushFinalizer, vidRushCache, err := buildScriptPostProcessors(cfg, root, log, setup.sourceReg, setup.metaModel, searchFanOut)
	if err != nil {
		return err
	}
	normCfg, sourceReg, clipSourceBuilder, clipSearchPort, metaModel := setup.normCfg, setup.sourceReg, setup.clipSourceBuilder, setup.clipSearchPort, setup.metaModel
	// Use cases and job registration.
	oneUC, manyUC, genJobHandler, useCaseErr := buildScriptUseCases(
		cfg, root, normCfg, sourceReg, ppReg, clipSearchPort, clipSourceBuilder, log,
	)
	if useCaseErr != nil {
		return fmt.Errorf("wireScriptFlow: build use cases: %w", useCaseErr)
	}
	if root.Jobs == nil || root.Jobs.Service == nil {
		return fmt.Errorf("wireScriptFlow: jobs broker is required (Issue 7 / P1 fail-fast)")
	}
	if err := wireScriptChildJobAuditP04(root.Jobs.Service, oneUC, manyUC, normCfg, log); err != nil {
		return fmt.Errorf("wireScriptFlow: P0 #4 audit wiring: %w", err)
	}
	if err := genJobHandler.RegisterJobs(root.Jobs.Service); err != nil {
		return fmt.Errorf("wireScriptFlow: register script.generate job handler: %w", err)
	}
	log.Info("registered script.generate job handler (unified pipeline, PR8)")
	if err := validateScriptGenerateWiring(root, log); err != nil {
		return fmt.Errorf("wireScriptFlow: %w", err)
	}

	if root.AI != nil && root.AI.ScriptGen != nil {
		root.AI.ScriptGen.SetMetadataModel(metaModel)
	}

	runtime, err := buildScriptFlowRuntime(cfg, root, log, oneUC, genJobHandler, vidRushProviders, vidRushFinalizer, vidRushCache)
	if err != nil {
		return err
	}
	return buildScriptFlowDescriptor(registry, log, cfg, root, oneUC, genJobHandler, runtime)
}

type scriptSourceSetup struct {
	normCfg           processor.NormalizationConfig
	sourceReg         *processor.SourceRegistry
	clipSourceBuilder *usecase.ClipSourceBuilder
	clipSearchPort    scriptports.AssetSearchPort
	metaModel         string
}

func buildScriptSourceSetup(cfg *config.Config, root *ComposeRoot, log *zap.Logger) *scriptSourceSetup {
	// Source resolvers.
	normCfg, sourceReg, clipSourceBuilder, clipSearchPort := buildScriptSourceResolvers(cfg, root, log)
	if root.AI != nil && root.AI.SceneTextGenerator != nil {
		root.AI.SceneTextGenerator.SetSourceRegistry(sourceReg)
		if strings.TrimSpace(cfg.External.RustMusclesPath) != "" {
			prober := rustexec.NewVideoProcessor(cfg.External.RustMusclesPath, cfg.External.FfmpegPath, log)
			root.AI.SceneTextGenerator.SetClipProber(prober)
			log.Info("wireScriptFlow: SceneTextGenerator clip prober wired")
		} else {
			log.Warn("wireScriptFlow: Rust media executor path empty; SceneTextGenerator duration probe unavailable")
		}
	}

	metaModel := strings.TrimSpace(cfg.External.OllamaModel)
	if mm := strings.TrimSpace(cfg.External.OllamaMetadataModel); mm != "" {
		metaModel = mm
	}
	// P0-3/WST-02 (anti-muda): with OLLAMA_MAX_LOADED_MODELS=1 every model
	// switch evicts the resident runner (tens of seconds). The residency policy
	// is now ENFORCED, not logged: the generator maps every per-call model onto
	// cfg.External.OllamaModel, so a distinct metadata model no longer buys an
	// eviction — it is collapsed onto the resident one and the operator is told.
	if metaModel != "" && strings.TrimSpace(cfg.External.OllamaModel) != "" && metaModel != strings.TrimSpace(cfg.External.OllamaModel) {
		log.Warn("wireScriptFlow: distinct metadata model collapsed onto the single resident model (WST-02); set OLLAMA_METADATA_MODEL empty to silence this",
			zap.String("resident_model", cfg.External.OllamaModel), zap.String("metadata_model", metaModel))
	}

	return &scriptSourceSetup{
		normCfg:           normCfg,
		sourceReg:         sourceReg,
		clipSourceBuilder: clipSourceBuilder,
		clipSearchPort:    clipSearchPort,
		metaModel:         metaModel,
	}
}

func buildScriptPostProcessors(cfg *config.Config, root *ComposeRoot, log *zap.Logger, sourceReg *processor.SourceRegistry, metaModel string, searchFanOut assetsearch.SearchFanOut) (*adapters.PostProcessorRegistry, *adapters.VidRushAssetProviderRegistry, scriptports.VidRushArtifactFinalizer, scriptports.VidRushCachePort, error) {
	// Post-processors.
	scriptsRepoAdapter := sqlitescripts.NewRepositoryAdapter(root.Repos.ScriptsRepo)
	ppReg := adapters.NewPostProcessorRegistry(log)
	ppReg.SetCanonicalTimingAdapter(&adapters.CanonicalTimingAdapter{})
	vidRushProviders, vidRushFinalizer := (*adapters.VidRushAssetProviderRegistry)(nil), scriptports.VidRushArtifactFinalizer(nil)
	if root.Drive != nil && root.Drive.Publisher != nil && root.Outbox != nil && root.Outbox.EventsRepo != nil {
		vidRushDeps := vidrushwiring.VidRushMaterializationDeps{
			MediaPG: root.MediaPostgres,
			Delivery: vidrushwiring.VidRushDeliveryPorts{
				Publisher:  root.Drive.Publisher,
				EventsRepo: root.Outbox.EventsRepo,
			},
			ImageSearcher: vidrushInternetImageSearcher(root, log),
			MediaExec:     root.MediaExec,
			DriveReader:   root.Drive.Reader,
		}
		vidRushProviders, vidRushFinalizer = vidrushwiring.BuildVidRushMaterialization(cfg, vidRushDeps, log)
	}
	vidRushCache := vidrushCachePort(root, log)
	if err := registerScriptPostProcessors(ppReg, root, cfg, log, scriptsRepoAdapter, metaModel, searchFanOut, vidRushProviders, vidRushFinalizer, vidRushCache); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("wireScriptFlow: %w", err)
	}
	sourceReg.Freeze()
	ppReg.Freeze()
	if err := validateRequiredProcessors(ppReg); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("wireScriptFlow: %w", err)
	}

	return ppReg, vidRushProviders, vidRushFinalizer, vidRushCache, nil
}

type scriptFlowRuntime struct {
	runRepo               scriptgen.RunRepository
	submissionSvc         *opsapp.Service
	clipsSearcher         scriptapi.ClipSearcher
	preflightAssets       scriptapi.AssetPreflightReader
	preflightSubtitles    scriptgen.ClipSubtitleProber
	preflightStock        scriptapi.StockPreflightReader
	preflightStockFolders scriptapi.StockFolderPreflightReader
	preflightPublishing   scriptapi.PublishingTargetPreflightReader
	preflightDriveFolders scriptapi.DriveSubfolderPreflightReader
	preflightClipSemantic scriptapi.ClipSemanticReader
	adminToken            string
}

func buildScriptFlowRuntime(cfg *config.Config, root *ComposeRoot, log *zap.Logger, oneUC *gencore.GenerateOneUseCase, genJobHandler *scriptjobs.GenerateJobHandler, vidRushProviders *adapters.VidRushAssetProviderRegistry, vidRushFinalizer scriptports.VidRushArtifactFinalizer, vidRushCache scriptports.VidRushCachePort) (*scriptFlowRuntime, error) {
	var clipsSearcher scriptapi.ClipSearcher
	if root.MediaPostgres != nil {
		clipsSearcher = scriptwiring.NewClipsNameSearchAdapter(root.MediaPostgres)
	}

	// Stage 0, server-side (POST /api/script/preflight): the SAME operator
	// inventory read model the console serves, so the preflight cannot see a
	// different catalog than the operator inspecting the asset. Nil when the
	// media plane is closed — the route then answers unverified=true rather
	// than a false green.
	var preflightAssets scriptapi.AssetPreflightReader
	if root.MediaPostgres != nil {
		var bindings mediamemory.BindingRepository
		if root.DB != nil && root.DB.DB != nil {
			bindings = sqlitemedia.NewBindingsRepository(root.DB.DB)
		}
		preflightAssets = scriptpreflight.NewScriptAssetPreflightGateWithBindings(
			pgmedia.NewOperatorInventoryReader(root.MediaPostgres, log), bindings)
	}
	// The subtitle gate is the SAME prober the media runner receives: counting
	// text_tracks rows let a READY-but-brief transcript pass the endpoint and
	// fail the render 25 minutes later (ticket 16, P0-4). A missing text-track
	// repository leaves it nil, and the route answers unverified instead of ok.
	var preflightSubtitles scriptgen.ClipSubtitleProber
	if root.Repos != nil && root.Repos.TextTrackRepo != nil {
		preflightSubtitles = mediasub.NewClipSubtitleProber(root.Repos.TextTrackRepo, root.TextTracks == nil || root.TextTracks.ArgosServer == nil)
	}

	// CS27-06: the stock sources a body binds are part of the same Stage 0
	// verdict. The registry reader is the one the remote handoff resolves, so
	// the preflight and the run can never disagree about whether a Drive file
	// was ingested; the folder reader is the Drive admin surface, so a folder
	// from another project is named here instead of being discovered at 85%.
	var preflightStock scriptapi.StockPreflightReader
	var preflightStockFolders scriptapi.StockFolderPreflightReader
	if root.MediaPostgres != nil {
		searcher := pgmedia.NewMediaSearcher(root.MediaPostgres)
		preflightStock = scriptpreflight.NewScriptStockPreflightGate(searcher, driveFolderNamer(root))
		// The folder gate needs the same registry plus the Drive read surface so
		// it can join every pool candidate to a certified catalog row before
		// submit (tickets 50/54).
		preflightStockFolders = scriptpreflight.NewScriptStockFoldersGate(driveFolderNamer(root), stockPoolFolderLister(root), searcher)
	}

	// A payload that selects a channel by name is delivered through the Master's
	// catalog, so the preflight asks that same catalog whether the name resolves
	// and whether the Master will publish to it. The gate stays unwired — and the
	// named targets are reported unverified — when this deployment resolves names
	// with another catalog (the InstaEdit escape hatch cannot report
	// publishability), because a preflight reading a different view would be the
	// divergence the Master catalog removes.
	// A reused drive_subfolder_name is a delivery collision: the renderer
	// creates-or-reuses the child folder, so the second run writes into the
	// first run's delivery (r6 into r5's folder). The ledger is this instance's
	// own stored result payloads — no Drive read, no second truth.
	var preflightDriveFolders scriptapi.DriveSubfolderPreflightReader
	if root.Jobs != nil && root.Jobs.Repo != nil {
		preflightDriveFolders = scriptpreflight.NewScriptDriveSubfolderPreflightGate(root.Jobs.Repo)
	}

	// Ticket 10 step 5: compare an intro/coda clip with the episode theme.
	// The reader needs both the media catalog (clip text + its pinned text
	// embedding) and the configured embedding service (theme vector); when
	// either is missing the gate stays mounted and reports the clips as
	// CLIP_SEMANTIC_UNMEASURED instead of a silent green.
	var preflightClipSemantic scriptapi.ClipSemanticReader
	if root.MediaPostgres != nil && cfg != nil && strings.TrimSpace(cfg.ClipIndexer.ServerURL) != "" {
		serverURL := cfg.ClipIndexer.ServerURL
		timeout := cfg.ClipIndexer.EmbedTimeout()
		preflightClipSemantic = scriptwiring.NewPostgresClipSemanticReader(root.MediaPostgres, scriptwiring.ClipSemanticEmbedderFunc(
			func(ctx context.Context, text string) ([]float32, error) {
				res, err := embeddings.NewHTTPTextEmbedderWithTimeout(serverURL, timeout).Embed(ctx, text)
				if err != nil {
					return nil, err
				}
				return res.Vector, nil
			}))
		log.Info("wireScriptFlow: clip semantic preflight wired (ticket 10)")
	} else {
		log.Warn("wireScriptFlow: clip semantic preflight not wired (media PostgreSQL or clip indexer missing); intro/coda clips report CLIP_SEMANTIC_UNMEASURED")
	}

	var preflightPublishing scriptapi.PublishingTargetPreflightReader
	if catalog, catalogErr := scriptwiring.MasterSocialCatalogFromEnvironment(log); catalogErr != nil {
		log.Info("wireScriptFlow: publishing preflight catalog unavailable; channel names are not verified before delivery", zap.Error(catalogErr))
	} else if catalog != nil {
		preflightPublishing = scriptpreflight.NewScriptPublishingPreflightGate(catalog)
	}

	adminToken := ""
	if cfg != nil {
		adminToken = cfg.Security.AdminToken
	}

	submissionSvc, err := buildScriptSubmissionService(root, log)
	if err != nil {
		return nil, fmt.Errorf("wireScriptFlow: build script submission service: %w", err)
	}

	// The run repository belongs to generation submission + durable runtime.
	// It is intentionally not threaded into the ScriptFlow HTTP jobs handler;
	// /api/jobs/:id/full is owned by the Jobs module.
	var runRepo scriptgen.RunRepository
	if root.ObservabilityDB != nil {
		repo, err := sqlitescripts.NewSQLiteRunRepository(root.ObservabilityDB.DB, log)
		if err != nil {
			return nil, fmt.Errorf("wireScriptFlow: build script generation run repository: %w", err)
		}
		runRepo = repo
		log.Info("wireScriptFlow: script generation run repository wired")
	} else {
		log.Warn("wireScriptFlow: root.DB is nil — script generation run repository not wired")
	}
	if runRepo == nil {
		return nil, fmt.Errorf("wireScriptFlow: script generation run repository is required for POST /api/script/generate")
	}
	genJobHandler.SetRunRepository(runRepo)

	if strings.TrimSpace(cfg.External.RustMusclesPath) != "" {
		var finalAudioCommitter assetspersistence.AssetCommitter
		if root.Outbox != nil && root.Outbox.EventsRepo != nil {
			if w, werr := newCanonicalAssetCommitter(root.MediaPostgres, log); werr != nil {
				return nil, fmt.Errorf("wireScriptFlow: canonical media writer: %w", werr)
			} else if w != nil {
				finalAudioCommitter = w
			}
		}
		durableRunner, runtimeErr := BuildScriptGenerationRuntime(cfg, root, runRepo, finalAudioCommitter, log, vidRushProviders, vidRushFinalizer, vidRushCache)
		if runtimeErr != nil {
			return nil, fmt.Errorf("wireScriptFlow: build durable script generation runtime: %w", runtimeErr)
		}
		genJobHandler.SetDurableRunner(durableRunner)
		if root.Jobs != nil && root.Jobs.Repo != nil {
			durableRunner.SetJobStageSink(root.Jobs.Repo)
			durableRunner.SetJobProgressSink(root.Jobs.Repo)
		}
		root.ScriptGenerationRunner = durableRunner
		oneUC.SetOverlayBackgroundSource(durableRunner.OverlayBackgroundSource())
		oneUC.SetOverlayPlanCompiler(durableRunner.OverlayPlanCompiler())
		oneUC.SetPhraseAligner(durableRunner.PhraseAligner())
		if overlayEnqueuer := durableRunner.OverlayRenderEnqueuer(); overlayEnqueuer != nil {
			oneUC.SetOverlayRenderEnqueuer(overlayEnqueuer)
			log.Info("wireScriptFlow: batch script.generate_item overlay rendering wired through RenderingGen")
		} else {
			log.Warn("wireScriptFlow: batch overlay rendering unavailable (RenderingGen enqueuer not configured)")
		}
		wireLocalizedRenderEnqueuer(cfg, root, log, durableRunner)
		log.Info("wireScriptFlow: durable single-item runtime wired through canonical RenderPlan executor")
	} else {
		log.Warn("wireScriptFlow: Rust media executor path is empty; durable RenderPlan runtime is unavailable")
	}

	return &scriptFlowRuntime{
		runRepo:               runRepo,
		submissionSvc:         submissionSvc,
		clipsSearcher:         clipsSearcher,
		preflightAssets:       preflightAssets,
		preflightSubtitles:    preflightSubtitles,
		preflightStock:        preflightStock,
		preflightStockFolders: preflightStockFolders,
		preflightPublishing:   preflightPublishing,
		preflightDriveFolders: preflightDriveFolders,
		preflightClipSemantic: preflightClipSemantic,
		adminToken:            adminToken,
	}, nil
}

// driveFolderNamer returns the Drive admin surface when it is wired, else nil so
// the gate skips the best-effort folder check on a degraded deployment instead
// of failing the whole preflight.
func driveFolderNamer(root *ComposeRoot) scriptpreflight.StockFolderNamer {
	if root == nil || root.Drive == nil || root.Drive.Admin == nil {
		return nil
	}
	return root.Drive.Admin
}

// stockPoolFolderLister returns the Drive read surface used to list a stock-pool
// folder, or nil so the pool check degrades to "not verified" on a deployment
// without that integration.
func stockPoolFolderLister(root *ComposeRoot) scriptpreflight.StockPoolFolderLister {
	if root == nil || root.Drive == nil || root.Drive.Reader == nil {
		return nil
	}
	return root.Drive.Reader
}

func buildScriptFlowDescriptor(registry *module.Registry, log *zap.Logger, cfg *config.Config, root *ComposeRoot, oneUC *gencore.GenerateOneUseCase, genJobHandler *scriptjobs.GenerateJobHandler, runtime *scriptFlowRuntime) error {
	runRepo := runtime.runRepo
	submissionSvc := runtime.submissionSvc
	clipsSearcher := runtime.clipsSearcher
	preflightAssets := runtime.preflightAssets
	preflightSubtitles := runtime.preflightSubtitles
	preflightStock := runtime.preflightStock
	preflightStockFolders := runtime.preflightStockFolders
	preflightPublishing := runtime.preflightPublishing
	preflightDriveFolders := runtime.preflightDriveFolders
	preflightClipSemantic := runtime.preflightClipSemantic
	adminToken := runtime.adminToken

	scriptDeps := scriptapi.Dependencies{
		Generate: scriptapi.GenerateDeps{
			Submission:    submissionSvc,
			GenRunStarter: scriptgen.NewGenerationRunStarterWithRepo(nil, runRepo),
			Factory:       submission.NewSubmitRequestFactory(),
			Log:           log,
			Validator:     gencore.NewPayloadValidator(cfg.Scripts),
			ResearchPreflight: func() usecase.ResearchPreflight {
				if root.CacheDB == nil || root.CacheDB.DB == nil {
					return nil
				}
				preflight := usecase.NewResearchSubmissionPreflight(topicsourcecache.NewRepository(root.CacheDB.DB))
				preflight.SetResearchPolicyVersion(researchPolicyVersion(cfg))
				return preflight
			}(),
		},
		Jobs: scriptapi.JobsDeps{
			Jobs: root.Jobs.Facade,
			Log:  log,
		},
		ClipsSearcher: clipsSearcher,
		Preflight: scriptapi.PreflightDeps{
			Assets:  preflightAssets,
			Stock:   preflightStock,
			Folders: preflightStockFolders,
			Delivery: scriptapi.DeliveryPreflightPorts{
				Publishing:   preflightPublishing,
				DriveFolders: preflightDriveFolders,
			},
			Background: scriptpreflight.NewBackgroundAvailabilityGate(
				root.Drive.Reader,
				cfg.Storage.FullPath("cas/sha256"),
				cfg.Storage.BackgroundsPaths()...,
			),
			Script: scriptapi.ScriptPreflightPorts{
				Subtitles:    preflightSubtitles,
				ClipSemantic: preflightClipSemantic,
				Semantic: scriptpreflight.NewSemanticProbe(
					cfg.External.RustSemanticEnginePath,
					cfg.External.FfmpegPath,
					log,
				),
				RecentScripts: func() scriptports.RecentNarrativeReader {
					if root.Repos == nil || root.Repos.ScriptsRepo == nil {
						return nil
					}
					return root.Repos.ScriptsRepo
				}(),
				RecentFailures: func() scriptapi.RecentFailedSubmitReader {
					if root.Jobs == nil || root.Jobs.Repo == nil {
						return nil
					}
					return scriptpreflight.NewRecentFailedSubmitsAdapter(root.Jobs.Repo)
				}(),
				VoiceForLanguage: func(language string) string {
					base := voicelanguage.Base(language)
					for _, spec := range cfg.Media.Multilingual.Languages {
						if voicelanguage.Base(spec.Code) == base {
							return spec.EdgeTTSVoice
						}
					}
					return ""
				},
			},
		},
		AdminToken:  adminToken,
		EnabledFunc: func() bool { return scriptGenerationEnabled(cfg) },
		ModuleOpts: []module.RouteModuleOption{
			module.WithMiddleware(middleware.RequireAdminToken(cfg, log)),
		},
		Logger: log,
	}
	scriptDescriptor, err := scriptapi.Build(scriptDeps)
	if err != nil {
		return fmt.Errorf("wireScriptFlow: %w", err)
	}
	sd, ok := scriptDescriptor.(*scriptapi.ScriptDescriptor)
	if !ok || sd == nil {
		return fmt.Errorf("wireScriptFlow: script.Build returned unexpected descriptor type %T (want *scriptapi.ScriptDescriptor)", scriptDescriptor)
	}
	return tryRegisterModule(registry, log, sd)
}

// newFinalJobPublishingCatalog builds the catalog the final-job handoff resolves
// channel names with. There is no second choice here on purpose: a Master-
// orchestrated job must resolve names against the Master's own catalog, and the
// script module owns which source that is.
func newFinalJobPublishingCatalog(adapter *scriptwiring.RemoteFinalJobAdapter, log *zap.Logger) (scriptwiring.PublishingCatalog, error) {
	if adapter == nil {
		return nil, nil
	}
	return adapter.PublishingCatalog(log)
}

func newRemoteFinalJobAdapter(root *ComposeRoot, tempRoot string) (*scriptwiring.RemoteFinalJobAdapter, error) {
	if root == nil || root.MediaPostgres == nil || root.Drive == nil || root.Drive.Reader == nil {
		return nil, fmt.Errorf("remote final-job handoff requires the media SSOT and Drive stock reader")
	}
	return scriptwiring.NewRemoteFinalJobAdapterFromEnvironment(
		pgmedia.NewMediaSearcher(root.MediaPostgres), root.Drive.Reader, tempRoot,
	)
}

// finalJobHandoffRequired reports whether this process must refuse to boot
// without the remote final-job handoff. Only a mode that executes jobs can
// strand a final_job=true request after its TTS/overlay spend; server,
// scheduler and maintenance modes do not run the runner. The opt-out is an
// explicit, documented escape hatch for environments that intentionally serve
// non-final payloads.
func finalJobHandoffRequired(root *ComposeRoot) bool {
	if strings.TrimSpace(os.Getenv("VELOX_ALLOW_NO_FINAL_JOB")) == "1" {
		return false
	}
	if root == nil {
		return false
	}
	switch strings.TrimSpace(root.Mode) {
	case "all", "worker":
		return true
	}
	return false
}

func wireScriptGenerationFinalJob(runner *scriptgen.Runner, cfg *config.Config, root *ComposeRoot, runRepo scriptgen.RunRepository, log *zap.Logger) error {
	runtimefacts.SetFinalJobHandoffWired(false)
	if scriptwiring.FakeFinalJobRequested() {
		runner.SetFinalJobSubmitter(scriptwiring.NewFakeFinalJobSubmitter())
		log.Warn("remote final-job handoff SIMULATED (" + scriptwiring.FakeFinalJobEnv + "=1): no render will be dispatched; timings cover the LOCAL pipeline only")
		return nil
	}
	remoteFinalJob, err := newRemoteFinalJobAdapter(root, cfg.Storage.TempPath())
	if err != nil {
		// A warning here produced a server that answered /health and /ready 200,
		// passed preflight, then killed every final_job=true run after its
		// expensive stages (2026-12-09 split-brain incident). In a job-running
		// mode the only honest outcome is refusing to start.
		if finalJobHandoffRequired(root) {
			return fmt.Errorf("remote final-job handoff is not wired in --mode %s: final_job=true jobs would fail after TTS/overlay work (fix the media SSOT/Drive credentials or set VELOX_ALLOW_NO_FINAL_JOB=1 to boot without it): %w", root.Mode, err)
		}
		log.Warn("remote final-job handoff unavailable; final_job=true requests will fail closed", zap.Error(err))
		return nil
	}
	if runRepo == nil {
		return fmt.Errorf("remote final-job requires the run repository to checkpoint PREPARE before FINALIZE")
	}
	remoteFinalJob.SetPrepareCheckpoint(func(ctx context.Context, runID string, result *scriptgen.GenerateResult, receipt scriptgen.RemoteFinalJobResult) error {
		if result == nil {
			return fmt.Errorf("cannot checkpoint PREPARED receipt for %s: run result is nil", runID)
		}
		result.RemoteFinalJob = &receipt
		return runRepo.SavePartialResult(ctx, runID, result)
	})
	if cfg == nil || root == nil || strings.TrimSpace(cfg.External.FfmpegPath) == "" || strings.TrimSpace(cfg.External.RustMusclesPath) == "" {
		return fmt.Errorf("remote final-job requires the Rust media preflight, local non-stock fragment certifier, and configured ffmpeg")
	}
	if queueURL := strings.TrimSpace(cfg.External.RenderingGenQueueURL); queueURL != "" {
		remoteFinalJob.SetRendererCapabilitySource(renderinggen.New(queueURL))
	}
	// Resolving a channel name to the opaque destination the Master delivers to
	// reads the Master's unified social catalog, using the handoff's own M2M
	// credential. The catalog is optional on purpose: a deployment that does not
	// wire it still accepts payloads naming destination ids explicitly, and
	// fails closed only when a payload actually asks for a name.
	if catalog, err := newFinalJobPublishingCatalog(remoteFinalJob, log); err != nil {
		return err
	} else if catalog != nil {
		remoteFinalJob.SetPublishingCatalog(catalog)
	}
	fragmentLanes, err := mediafinaljob.FragmentLanes()
	if err != nil {
		return err
	}
	fragmentCacheDir := mediafinaljob.FragmentCacheDir(cfg.Storage.DataDir)
	remoteFinalJob.SetVideoSegmentPreparer(mediafinaljob.NewSegmentPreparer(cfg.External.FfmpegPath, mediaexec.EncoderPolicy{
		Codec: root.MediaExec.Policy.Codec, Preset: root.MediaExec.Policy.Preset, CRF: root.MediaExec.Policy.CRF,
	}, fragmentCacheDir, fragmentLanes, mediafinaljob.PublishFunc(scriptgen.PublishFinalJobLocalObjectVerified)))
	remoteFinalJob.SetMediaPreflighter(rustexec.NewClient(cfg.External.RustMusclesPath, cfg.External.FfmpegPath, log))
	runner.SetFinalJobSubmitter(remoteFinalJob)
	// ST-02/VS-17: finalization.mode selects the final-render owner. Default
	// "remote" keeps the Producer/Master boundary; "local"/"auto" enable the
	// official clip-only assembler.
	finalizationMode, modeErr := cfg.Finalization.Normalize()
	if modeErr != nil {
		return modeErr
	}
	if finalizationMode != "remote" {
		localSubmitter := finaljob.NewLocalClipSubmitter(finaljob.LocalClipFinalizerConfig{
			FFmpegPath: cfg.External.FfmpegPath,
			TempRoot:   cfg.Storage.TempPath(),
		})
		switcher, switchErr := scriptwiring.NewFinalizationModeSubmitter(finalizationMode, remoteFinalJob, localSubmitter, log)
		if switchErr != nil {
			return switchErr
		}
		runner.SetFinalJobSubmitter(switcher)
		log.Info("final job owner configured", zap.String("finalization_mode", finalizationMode))
	}
	runner.SetFinalJobCapabilityPreflight(remoteFinalJob.CheckFinalJobCapabilities)
	// t=0 prewarm: publish fixed media and declare stock sources immediately
	// after MEDIA_PREFLIGHT, while the LLM/TTS/overlay work is still ahead.
	runner.SetFinalJobAssetWarmer(remoteFinalJob.WarmFinalJobAssets)
	// The HTTP preflight answers the same question before submit; without this
	// the Master created an attempt, paid TTS/overlays, and only then learned
	// that no lane could run the plan (2026-12-09).
	scriptapi.SetFinalJobCapabilityProbe(remoteFinalJob.CheckFinalJobCapabilities)
	// TP-05: a delivery blocked on Drive auth is resumed by artifact SHA; the
	// adapter never calls PREPARE/FINALIZE again.
	scriptapi.SetFinalJobDeliveryRestarter(func(ctx context.Context, jobID, expectedSHA string) (scriptapi.FinalJobDeliveryRestartResult, error) {
		res, err := remoteFinalJob.RestartDeliveryBySHA(ctx, jobID, expectedSHA, scriptgen.GenerateRequest{})
		if err != nil {
			return scriptapi.FinalJobDeliveryRestartResult{}, err
		}
		return scriptapi.FinalJobDeliveryRestartResult{
			JobID: res.JobID, Status: res.Status, DeliveryStatus: res.DeliveryStatus,
			DriveFileID: res.DriveFileID, SHA256: res.SHA256, ArtifactURL: res.ArtifactURL,
		}, nil
	})
	runtimefacts.SetFinalJobHandoffWired(true)
	log.Info("remote final-job handoff wired", zap.String("master_url", remoteFinalJob.BaseURL()), zap.Int("non_stock_fragment_lanes", fragmentLanes), zap.Bool("fragment_cache", fragmentCacheDir != ""))
	return nil
}

func anyScriptFeatureEnabled(cfg *config.Config) bool {
	if cfg == nil {
		return false
	}
	return cfg.Features.ScriptClipsEnabled || cfg.Features.ImagesEnabled
}

func scriptGenerationEnabled(cfg *config.Config) bool {
	return cfg != nil && cfg.Scripts.Capability.Enabled
}

func registerScripts(ctx context.Context, registry *module.Registry, log *zap.Logger, cfg *config.Config, root *ComposeRoot, searchFanOut assetsearch.SearchFanOut) error {
	if err := wireScriptFlow(ctx, cfg, log, root, registry, searchFanOut); err != nil {
		return err
	}
	return registerScriptHistory(registry, log, cfg, root)
}

func vidrushCachePort(root *ComposeRoot, log *zap.Logger) scriptports.VidRushCachePort {
	if root == nil || root.CacheDB == nil || root.CacheDB.DB == nil {
		return nil
	}
	return vidrushwiring.BuildVidRushCache(root.CacheDB.DB, log)
}

func vidrushInternetImageSearcher(root *ComposeRoot, log *zap.Logger) adapters.InternetImageSearcher {
	if root == nil || root.Domains == nil || root.Domains.ImageSearchResolver == nil {
		return nil
	}
	// The cache lives on the adapter, so every consumer must receive the SAME
	// adapter instance. Before this singleton, the semantic planner, the
	// VidRush fan-out and the internet_images postprocessor each built their
	// own adapter (and cache), and the same person was searched three times.
	root.imageSearchAdapterOnce.Do(func() {
		root.imageSearchAdapter = newInternetImageSearchAdapter(root.Domains.ImageSearchResolver, log)
	})
	return root.imageSearchAdapter
}
