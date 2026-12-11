// registry_internal_modules_render.go — the clip.render module binding.
//
// Split from registry_internal_modules.go (max_lines_per_file_strict, 600):
// registerClipRender is one cohesive boundary (RenderingGen queue → Chronon
// certified artifact) and moves here verbatim. Pure code move, no behavior
// change.
package wiring

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	clipswiring "github.com/Marcuss-ops/PipelineGen/internal/app/modules/clips"
	capcache "github.com/Marcuss-ops/PipelineGen/internal/capabilities/artifactcache"
	assetspersistence "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	clipadapters "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender/adapters"
	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	drivepkg "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	module "github.com/Marcuss-ops/PipelineGen/internal/platform/httpserver"
	infraoverlays "github.com/Marcuss-ops/PipelineGen/internal/platform/overlays"
	pgcliprender "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/renderinggen"
	"github.com/gin-gonic/gin"

	"go.uber.org/zap"
)

// clipRenderArtifactCache builds the shared derived-artifact cache for the
// streaming Whisper path. It is optional: without both SQLite handles the
// transcriber still runs, it just cannot reuse a previous transcript.
func clipRenderArtifactCache(cfg *config.Config, root *ComposeRoot, log *zap.Logger) capcache.Cache {
	if cfg == nil || root == nil || root.CacheDB == nil || root.CacheDB.DB == nil || root.DB == nil || root.DB.DB == nil {
		return nil
	}
	cache, err := newArtifactCache(cfg, root.CacheDB.DB, root.DB.DB, log)
	if err != nil {
		if log != nil {
			log.Warn("clip.render: streaming Whisper cache unavailable; ASR results will not be reused", zap.Error(err))
		}
		return nil
	}
	return cache
}

func registerClipRender(registry *module.Registry, log *zap.Logger, cfg *config.Config, root *ComposeRoot, idempotencyHandler gin.HandlerFunc) error {
	if !cfg.Features.ClipRenderEnabled {
		log.Info("registerClipRender: ClipRender feature is disabled; skipping HTTP route registration + job binding")
		return nil
	}
	if root.Jobs == nil || root.Jobs.Facade == nil {
		return fmt.Errorf("registerClipRender: root.Jobs.Facade is required when ClipRenderEnabled=true (the POST /clips/render enqueue path needs the Master job service)")
	}

	preparer, err := buildClipRenderPreparer(cfg, root, log)
	if err != nil {
		return err
	}
	worker, mediaConfig, err := buildClipRenderWorker(cfg, root, log, preparer)
	if err != nil {
		return err
	}
	publisher, err := buildClipRenderPublisher(cfg, root, log, worker)
	if err != nil {
		return err
	}
	renderCache, err := wireClipRenderOutput(cfg, root, log, worker, preparer, publisher, mediaConfig)
	if err != nil {
		return err
	}

	deliveryMode, modeErr := config.NormalizeClipRenderDeliveryMode(cfg.Jobs.ClipRenderDeliveryMode)
	if modeErr != nil {
		return fmt.Errorf("registerClipRender: %w", modeErr)
	}
	// The deployment records the installed Chronon digest before Build; the
	// capability folds it into the render fingerprint, so a renderer upgrade is
	// a new identity instead of a stale cache hit (ticket 11).
	if sha := strings.TrimSpace(os.Getenv("CHRONON3D_BUILD_SHA256")); sha != "" {
		previous, err := cliprender.SetRendererBuildSHA256(sha)
		if err != nil {
			return fmt.Errorf("registerClipRender: invalid CHRONON3D_BUILD_SHA256: %w", err)
		}
		log.Info("cliprender.renderer_epoch",
			zap.String("from", previous),
			zap.String("to", sha),
			zap.String("epoch", cliprender.RendererEpoch()),
			zap.String("abi_version", cliprender.RendererABIVersion))
	}
	descriptor, err := cliprender.Build(cliprender.Dependencies{
		Jobs:           root.Jobs.Facade,
		EnabledFunc:    func() bool { return cfg.Features.ClipRenderEnabled },
		Idempotency:    idempotencyHandler,
		RenderCache:    renderCache,
		InputRevisions: preparer,
		// The worker only builds a Drive folder resolver outside object_store;
		// the HTTP edge must know the same fact before returning 202.
		DestinationFolderResolverWired: deliveryMode != config.ClipRenderDeliveryObjectStore,
		Logger:                         log,
		ModuleOpts:                     nil,
	})
	if err != nil {
		return fmt.Errorf("registerClipRender: cliprender.Build: %w", err)
	}

	// Canonical worker binding: parallel preparation, asynchronous
	// RenderingGen submission/settle, and parent aggregation are wired here;
	// missing execution wiring still fails closed.
	if err := root.Jobs.Facade.RegisterHandler(cliprender.TypeClipRender, appjobs.HandlerFunc(worker.Handle)); err != nil {
		return fmt.Errorf("registerClipRender: bind clip.render handler: %w", err)
	}

	log.Info("created ClipRender module via cliprender.Build (canonical clip post-processing, parallel preparation wired)")
	return tryRegisterModuleStrict(registry, log, descriptor, WithRegistrationPoint("register.ClipRender"))
}

func buildClipRenderPreparer(cfg *config.Config, root *ComposeRoot, log *zap.Logger) (*cliprender.Preparer, error) {
	// Parallel-preparation adapters (composition root owns mechanics,
	// the capability owns the ports). Every adapter is fail-closed at
	// call time when a dependency is missing.
	resolver, err := clipswiring.NewClipRenderMediaResolver(root.MediaPostgres, log)
	if err != nil {
		return nil, fmt.Errorf("registerClipRender: build asset resolver: %w", err)
	}
	var driveReader drivepkg.Reader
	if root.Drive != nil {
		driveReader = root.Drive.Reader
	}
	materializer, err := clipadapters.NewClipRenderMaterializer(driveReader, clipswiring.AssetMaterializationRoot(cfg), log)
	if err != nil {
		return nil, fmt.Errorf("registerClipRender: build asset materializer: %w", err)
	}
	// Rendered clip/sequence assets exist ONLY in the content-addressed object
	// store when delivery_mode=object_store: no local copy, no Drive original.
	// Attaching the store is what lets a sequence join its sibling renders
	// without an operator copying the bytes and registering a local_path.
	if storeURL := strings.TrimSpace(cfg.External.RenderingGenStoreURL); storeURL != "" {
		store, storeErr := drivepkg.NewHTTPObjectStoreSource(storeURL, os.Getenv("OBJECTSTORE_TOKEN"))
		if storeErr != nil {
			log.Warn("registerClipRender: object-store fallback NOT wired (invalid store URL)", zap.Error(storeErr))
		} else {
			materializer.WithObjectStore(store)
			log.Info("registerClipRender: object-store fallback wired for rendered assets",
				zap.String("object_store", storeURL))
		}
	}
	preparedResolver, err := cliprender.NewPreparedAssetResolver(clipswiring.AssetMaterializationResolverRoot(cfg), materializer)
	if err != nil {
		return nil, fmt.Errorf("registerClipRender: build prepared asset resolver: %w", err)
	}
	materializerPort := cliprender.AssetMaterializer(preparedResolver)
	transcriptResolver := clipadapters.NewClipRenderTranscriptResolver(log)
	if root.Repos != nil {
		transcriptResolver.SetRepo(root.Repos.TextTrackRepo)
	}
	if root.TextTracks != nil {
		transcriptResolver.SetAcquire(root.TextTracks.AcquireService)
	}
	if root.Domains != nil {
		transcriptResolver.SetCueWriter(root.Domains.CueWriter)
	}
	// Streaming PCM transcriber (spec §4: zero temp WAV). Construction is
	// fail-closed with a typed error when python3/ffmpeg/bridge are missing;
	// the resolver falls back to the canonical WAV-chain with a warning.
	if streaming, err := clipadapters.NewClipRenderStreamingTranscriber(cfg, log); err != nil {
		log.Warn("registerClipRender: streaming transcriber unavailable; transcript generation will use the WAV chain",
			zap.String("reason", err.Error()))
	} else {
		streaming.SetArtifactCache(clipRenderArtifactCache(cfg, root, log), whisperBridgeVersion("scripts/bridges/whisper_transcriber.py"))
		transcriptResolver.SetStreaming(streaming)
	}

	preparer, err := cliprender.NewPreparer(
		resolver,
		materializerPort,
		transcriptResolver,
		cliprender.NewContractResolver(),
		log,
	)
	if err != nil {
		return nil, fmt.Errorf("registerClipRender: build preparer: %w", err)
	}
	return preparer, nil
}

func buildClipRenderWorker(cfg *config.Config, root *ComposeRoot, log *zap.Logger, preparer *cliprender.Preparer) (*cliprender.Worker, mediaexec.ExecutionConfig, error) {
	worker, err := cliprender.NewWorker(preparer, filepath.Join(cfg.Storage.TempPath(), "cliprender"), log)
	if err != nil {
		return nil, mediaexec.ExecutionConfig{}, fmt.Errorf("registerClipRender: build worker: %w", err)
	}
	// Deferrable settle: one attempt waits at most the configured budget, then
	// hands the attempt back as a deferral (a WAIT that spends no retry) and the
	// settle child is re-dispatched. This is what keeps the dedicated settle
	// lane pool tracking renders that are READY instead of pinning a lane per
	// render in flight. 0 on either knob restores the blocking settle.
	worker.WithSettleWait(time.Duration(cfg.Jobs.ClipRenderSettleWaitSeconds) * time.Second).
		WithSettleWindow(time.Duration(cfg.Jobs.ClipRenderSettleWindowSeconds) * time.Second)
	// Deterministic ASS compiler (canonical texttracks content generator —
	// single owner). Subtitles.enabled=true without a wired compiler fails
	// closed in the worker; this wiring makes burn+sidecar always available.
	subtitleCompiler := clipadapters.NewClipRenderSubtitleCompiler()
	if root.Repos != nil {
		subtitleCompiler.SetArtifactRepository(root.Repos.SubtitleArtifactRepo)
	}
	worker.WithSubtitleCompiler(subtitleCompiler)

	// Chronon timing-sidecar projection (2026-09-19). The render outcome carries
	// a content-addressed reference to the raw `<output>.timing.json` deep
	// profile RenderingGen preserved; this is the ONE place those bytes are
	// fetched, parsed (cliprender.ParseChrononSidecar) and recorded as measured
	// phases in performance_operations through the canonical
	// OperationReportProjectionRecorder seam. Without it the reference travels
	// on the job result and the phase history is never written — exactly the
	// gap the observability matrix used to claim as DONE. Best-effort by
	// construction: the projection can never fail a render.
	if root.DB != nil && root.DB.DB != nil {
		switch fetcher, fErr := renderinggen.NewChrononTimingFetcher(renderingGenStoreURL(cfg)); {
		case fErr != nil:
			log.Warn("registerClipRender: chronon timing metrics NOT wired (object store URL invalid)", zap.Error(fErr))
		default:
			if adapter := clipswiring.NewChrononMetricsAdapter(root.DB.DB, log); adapter == nil {
				log.Warn("registerClipRender: chronon timing metrics NOT wired (performance store unavailable)")
			} else {
				worker.SetChrononMetrics(adapter, fetcher)
				log.Info("registerClipRender: chronon timing metrics wired (performance_operations)")
			}
		}
	} else {
		log.Warn("registerClipRender: chronon timing metrics NOT wired (primary SQLite unavailable)")
	}

	// RenderingGen/Chronon render boundary: the shared executor owns queue
	// submission; the remote worker owns Chronon execution.
	// config (encoder policy + profile owned by the composition root, never
	// by Rust). Fail-closed when the media config is missing, mirroring
	// WireStockPipeline. The Chronon clip executor is attached to the worker via the
	// RenderExecutor port. Submit/Settle is the only render path: the blocking
	// Render form was deleted, so no compatibility lane exists.
	mediaConfig := root.MediaExec
	if mediaConfig == (mediaexec.ExecutionConfig{}) {
		return nil, mediaexec.ExecutionConfig{}, fmt.Errorf("registerClipRender: resolved media execution config is required when ClipRenderEnabled=true (root.MediaExec)")
	}
	renderRuntime, runtimeErr := clipswiring.BuildClipRenderRuntime(clipswiring.ClipRenderRuntimeDeps{
		Config:    cfg,
		MediaExec: root.MediaExec,
		Existing:  root.ClipRenderRuntime,
	})
	if runtimeErr != nil {
		return nil, mediaexec.ExecutionConfig{}, fmt.Errorf("registerClipRender: build shared render runtime: %w", runtimeErr)
	}
	root.ClipRenderRuntime = renderRuntime
	worker.WithRenderExecutor(renderRuntime.RenderingGenExecutor)
	worker.WithContinuationStore(renderRuntime.ContinuationStore)
	worker.WithContinuationEnqueuer(clipswiring.NewClipRenderContinuationEnqueuer(root.Jobs.Facade))
	// Overlay hop (entity overlays): the segment resolver reads the SAME
	// content cache the overlay.render handler writes (the
	// RENDERINGGEN_CACHE_ROOT / default root BuildRenderingRuntime uses — a
	// plain directory, so a second cache handle is harmless). The resolved
	// segment is sealed into the plan and composited by Chronon INSIDE the
	// single render pass; there is no post-render compositor (the FFmpeg
	// second-transcode path was demolished and the CI gate rejects new
	// callers). Fail-closed at call time: an overlay declared without the
	// resolver is a typed worker error.
	cacheRoot := os.Getenv("RENDERINGGEN_CACHE_ROOT")
	if cacheRoot == "" {
		cacheRoot = filepath.Join(cfg.Storage.TempPath(), "pipelinegen", "renderinggen", "cache")
	}
	overlayCache, cacheErr := infraoverlays.NewCache(cacheRoot)
	if cacheErr != nil {
		return nil, mediaexec.ExecutionConfig{}, fmt.Errorf("registerClipRender: build overlay cache: %w", cacheErr)
	}
	worker.WithOverlaySegmentResolver(clipadapters.NewOverlaySegmentResolver(overlayCache))

	return worker, mediaConfig, nil
}

func buildClipRenderPublisher(cfg *config.Config, root *ComposeRoot, log *zap.Logger, worker *cliprender.Worker) (*clipadapters.ClipRenderPublisher, error) {
	deliveryMode, modeErr := config.NormalizeClipRenderDeliveryMode(cfg.Jobs.ClipRenderDeliveryMode)
	if modeErr != nil {
		return nil, fmt.Errorf("registerClipRender: %w", modeErr)
	}
	needsDrive := deliveryMode != config.ClipRenderDeliveryObjectStore
	if root.DB == nil || root.Outbox == nil || root.Outbox.EventsRepo == nil {
		return nil, fmt.Errorf("registerClipRender: SQLite DB and outbox are required for rendered asset publication")
	}
	if needsDrive && (root.Drive == nil || root.Drive.Publisher == nil) {
		return nil, fmt.Errorf("registerClipRender: Drive publisher is required for %s delivery", deliveryMode)
	}
	var committer assetspersistence.AssetCommitter
	{
		w, werr := newCanonicalAssetCommitter(root.MediaPostgres, log)
		if werr != nil {
			return nil, fmt.Errorf("registerClipRender: canonical media writer: %w", werr)
		}
		if w == nil {
			return nil, fmt.Errorf("registerClipRender: canonical media writer unavailable (media PostgreSQL not deployed)")
		}
		committer = w
	}
	var drivePublisher delivery.Publisher
	if root.Drive != nil {
		drivePublisher = root.Drive.Publisher
	}
	publisher, publisherErr := clipadapters.NewClipRenderPublisherWithMode(drivePublisher, committer, deliveryMode, log)
	if publisherErr != nil {
		return nil, fmt.Errorf("registerClipRender: build clip render publisher: %w", publisherErr)
	}
	publisher.SetSubtitleArtifactRepository(root.Repos.SubtitleArtifactRepo)
	if needsDrive {
		// clip.render Drive delivery is UNCONDITIONALLY asynchronous, so the
		// staging root is always required. The outbox consumer must exist or the
		// committed delivery intent would never drain — fail the wiring closed
		// instead of silently publishing into a void.
		publisher.SetAsyncDriveStagingRoot(filepath.Join(cfg.Storage.TempPath(), "cliprender", "staging"))
		if root.Outbox == nil || root.Outbox.MediaIndexWorker == nil {
			return nil, fmt.Errorf("registerClipRender: PostgreSQL media outbox worker is required for asynchronous clip.render Drive delivery")
		}
		log.Info("registerClipRender: PostgreSQL media outbox Drive delivery handler is available",
			zap.String("event_type", cliprender.EventClipRenderDriveDeliveryRequested))
	} else {
		log.Info("registerClipRender: delivery_mode=object_store; Drive upload and outbox intent disabled (CR-19)")
	}
	if needsDrive {
		destinationResolver, destinationResolverErr := clipadapters.NewClipRenderDestinationFolderResolver(root.Drive.Publisher, log)
		if destinationResolverErr != nil {
			return nil, fmt.Errorf("registerClipRender: build clip render destination resolver: %w", destinationResolverErr)
		}
		worker.WithDestinationFolderResolver(destinationResolver)
	}

	return publisher, nil
}

func wireClipRenderOutput(cfg *config.Config, root *ComposeRoot, log *zap.Logger, worker *cliprender.Worker, preparer *cliprender.Preparer, publisher *clipadapters.ClipRenderPublisher, mediaConfig mediaexec.ExecutionConfig) (cliprender.RenderCache, error) {
	worker.WithRenderPublisher(publisher)
	// Sequence assembly (batch joins): a sequence-phase clip.render job renders
	// nothing, it waits for its sibling renders and runs the SAME kernel plan +
	// local assembler the velox-clipseq CLI runs. Reading the siblings' assets
	// through the preparer keeps one owner for "get me this asset's bytes".
	worker.WithSequence(cliprender.SequenceAssembly{
		Jobs:   root.Jobs.Facade,
		Assets: preparer,
		// The batch sequence job is the durable manifest: it lists the batch
		// by correlation and recreates any item whose enqueue was lost.
		Batch: cliprender.BatchRecoveryPorts{
			List:    root.Jobs.Facade.List,
			Enqueue: root.Jobs.Facade.Enqueue,
		},
		// The assembled sequence is a delivery/assembly artifact, not a
		// diagnostic join: pin the certified lane instead of inheriting a
		// user-facing NVENC choice.
		Encoder:        mediaConfig.Policy,
		CanonicalVideo: true,
		Root:           filepath.Join(cfg.Storage.TempPath(), "cliprender", "sequences"),
	})
	// Script/batch leaf-folder resolution (create-or-reuse under the caller's
	// root): routed through the SAME delivery.Publisher, so folder creation
	// has one canonical owner and the ClipRenderPublisher stays dumb (it
	// receives the fully-resolved leaf folder ID and never creates folders).
	// Deterministic render cache (fingerprint → certified locator): reuses
	// the same media PostgreSQL that backs the catalog. A repeated POST
	// with identical semantics returns in milliseconds without touching the
	// GPU; a batch collapses identical items to one slot.
	var renderCache cliprender.RenderCache
	if root.MediaPostgres != nil {
		if err := pgcliprender.EnsureRenderCacheTable(context.Background(), root.MediaPostgres); err != nil {
			log.Warn("registerClipRender: ensure render cache table failed; cache disabled",
				zap.Error(err))
		} else {
			renderCache = pgcliprender.NewPostgresRenderCache(root.MediaPostgres)
			log.Info("registerClipRender: deterministic render cache wired",
				zap.String("table", "clip_render_cache"))
		}
	} else {
		log.Info("registerClipRender: media PostgreSQL unavailable; deterministic render cache disabled")
	}
	worker.WithRenderCache(renderCache)

	log.Info("registerClipRender: clip render boundary wired (RenderingGen queue → Chronon certified artifact)",
		zap.String("renderinggen_queue", cfg.External.RenderingGenQueueURL),
		zap.String("overlay_compositing", "single-pass (sealed into the Chronon plan)"),
		zap.String("encoder", mediaConfig.Policy.Codec),
		zap.String("preset", mediaConfig.Policy.Preset),
		zap.Int("crf", mediaConfig.Policy.CRF),
		zap.Int("profile_width", mediaConfig.Profile.Width),
		zap.Int("profile_height", mediaConfig.Profile.Height),
		zap.Int("profile_fps_num", mediaConfig.Profile.FPSNum),
		zap.Int("profile_fps_den", mediaConfig.Profile.FPSDen),
	)

	return renderCache, nil
}
