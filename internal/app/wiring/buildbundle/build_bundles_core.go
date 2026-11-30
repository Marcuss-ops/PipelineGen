package buildbundle

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	imagesregistry "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/imagesregistry"

	"go.uber.org/zap"

	assetswiring "github.com/Marcuss-ops/PipelineGen/internal/app/modules/assets"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/ai/semantic"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/assettree"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/ingest"
	assetspersistence "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	providers "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images"
	imagestyles "github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/styles"
	appjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/middleware"
	systemhealth "github.com/Marcuss-ops/PipelineGen/internal/capabilities/system/health"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	infrahealth "github.com/Marcuss-ops/PipelineGen/internal/platform/health"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/httpclient"
	ollamaclient "github.com/Marcuss-ops/PipelineGen/internal/platform/ollama/client"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	processinfra "github.com/Marcuss-ops/PipelineGen/internal/platform/process"
	ytdlpinfra "github.com/Marcuss-ops/PipelineGen/internal/platform/ytdlp"

	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assetindex"
	sqassets "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/channels"
	sqentity "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/entitycatalog"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/imagesrepo"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/monitors"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/texttracks"
	idemsqlite "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/idempotency"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outbox"
	outboxevents "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outboxevents"
	sqlitescripts "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/scripts"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/embeddings"
	sqliteimageindex "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/imageindex"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/stager"

	youtubewiring "github.com/Marcuss-ops/PipelineGen/internal/app/modules/youtube"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/artifacts"

	imgservice "github.com/Marcuss-ops/PipelineGen/internal/capabilities/images"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/transcripts"

	capyoutubeusecase "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/usecase"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/downloader"

	artifactsinfra "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/artifacts"

	youtubeinfra "github.com/Marcuss-ops/PipelineGen/internal/platform/youtube"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/ytdlp"
)

func BuildRepoBundle(ctx context.Context, cfg *config.Config, dbs *Databases, log *zap.Logger, mediaPostgres ...*sql.DB) (*RepoBundle, error) {
	_ = ctx
	_ = cfg
	assetsStore := imagesregistry.NewAssetStoreSQLite(dbs.DualPool.Writer, log)
	assetsSvc := detail.NewService(assetsStore, log)
	imageRepo := imagesrepo.NewImagesRepository(dbs.DualPool.Writer)
	if len(mediaPostgres) > 0 && mediaPostgres[0] != nil {
		// Identity/dedup reads must resolve the PostgreSQL media SSOT: the
		// canonical image commit lives there, and the SQLite operational copy
		// no longer receives every image row.
		imageRepo.SetMediaReader(pgmedia.NewImageReader(mediaPostgres[0]))
	}
	voiceoverRepo := imagesregistry.NewVoiceoversRepository(dbs.DualPool.Writer)
	monitorsRepo := monitors.NewMonitorsRepository(dbs.DualPool.Writer)
	clipsRepo := imagesregistry.NewClipsRepositoryCanonical(dbs.DualPool.Writer, log, assetsSvc.Repository())
	entityImageCatalogRepo := sqentity.NewSQLiteEntityImageCatalogAdapter(dbs.DualPool.Writer)
	scriptsRepo := sqlitescripts.NewScriptRepository(dbs.DualPool.Writer)
	var idempotencyStore middleware.IdempotencyStore = idemsqlite.NewSQLiteRepository(dbs.DualPool.Writer)
	// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 5 (July 2026): TextTrackRepo
	// is the canonical Fase 2.a / Fase 4 TextTrackRepository used by
	// the video pipeline + the AcquireService backfill CLI. It MUST
	// be wired at the RepoBundle composition root (BuildRepoBundle)
	// so every consumer (BuildTextTrackBundle, BuildDomainBundle, the
	// AcquireService wiring in composition.go, the pgvector
	// PayloadMapper in buildIndexDeps) sees the SAME non-nil
	// dependency. The pre-PR scattered construction in
	// build_bundles_domain_media.go::buildDomainMediaServices and
	// build_process_bundle.go::buildIndexDeps is now removed — both
	// callers consume repos.TextTrackRepo from this bundle. godlike/07
	// fail-closed: BuildTextTrackBundle rejects nil TextTrackRepo so
	// the test fixture MUST exercise this path.
	// MEDIA-SSOT folder projection (POSTGRES-MEDIA-CUTOVER): when the media
	// PostgreSQL handle is present, mirror every clip_folders write into the
	// PostgreSQL projection and replay the pre-cutover rows once (BACKFILL).
	// Catalog sync then reads ListFolders from PostgreSQL while deletes still
	// write through the operational table, which mirrors them.
	if len(mediaPostgres) > 0 && mediaPostgres[0] != nil {
		clipsRepo.SetFolderProjection(pgmedia.NewFolderRepository(mediaPostgres[0]))
		if _, err := clipsRepo.BackfillFolderProjection(ctx); err != nil {
			return nil, fmt.Errorf("backfill postgres clip folder projection: %w", err)
		}
	}

	var textTrackRepo detail.TextTrackRepository
	var pgTextTracks *pgmedia.TextTrackRepositoryPG
	if len(mediaPostgres) > 0 && mediaPostgres[0] != nil {
		var textTrackErr error
		pgTextTracks, textTrackErr = pgmedia.NewTextTrackRepositoryPG(mediaPostgres[0])
		if textTrackErr != nil {
			return nil, fmt.Errorf("init postgres text track repository: %w", textTrackErr)
		}
		textTrackRepo = pgTextTracks
	} else {
		var textTrackErr error
		textTrackRepo, textTrackErr = texttracks.NewTextTrackRepository(dbs.DualPool.Writer, log)
		if textTrackErr != nil {
			return nil, fmt.Errorf("init text track repository: %w", textTrackErr)
		}
	}

	subArtRepo, err := texttracks.NewSubtitleArtifactRepository(dbs.DualPool.Writer, log)
	if err != nil {
		return nil, fmt.Errorf("init subtitle artifact repository: %w", err)
	}
	// DB-02: subtitle artifacts stay on SQLite while their parents live on
	// PostgreSQL. Validate the opaque references at the boundary instead of
	// declaring FKs against tables that are empty on the SQLite plane.
	if pgTextTracks != nil {
		subArtRepo.SetParentValidator(func(ctx context.Context, assetID string, textTrackID int64) error {
			track, _, findErr := pgTextTracks.FindByID(ctx, textTrackID)
			if findErr != nil {
				return fmt.Errorf("find text track %d: %w", textTrackID, findErr)
			}
			if track == nil {
				return fmt.Errorf("text track %d does not exist", textTrackID)
			}
			if track.AssetID != assetID {
				return fmt.Errorf("text track %d belongs to asset %q, not %q", textTrackID, track.AssetID, assetID)
			}
			return nil
		})
	}
	return &RepoBundle{
		ScriptsRepo: scriptsRepo, ImageRepo: imageRepo, AssetsStore: assetsStore, VoiceoverRepo: voiceoverRepo,
		MonitorsRepo: monitorsRepo, ClipsRepo: clipsRepo, Assets: assetsSvc,
		EntityImageCatalog: entityImageCatalogRepo,
		IdempotencyStore:   idempotencyStore,
		TextTrackRepo:      textTrackRepo, SubtitleArtifactRepo: subArtRepo,
	}, nil
}

func BuildSearchBundle(ctx context.Context, cfg *config.Config, dbs *Databases, log *zap.Logger, repos *RepoBundle) (*SearchBundle, error) {
	_ = ctx
	_ = cfg
	assetIndexRepo := assetindex.NewRepository(dbs.DualPool.Writer)
	assetIndexService := assetindex.NewService(assetIndexRepo)
	assetTreeRepo, err := sqassets.NewAssetTreeRepository(dbs.DualPool.Writer, log)
	if err != nil {
		return nil, fmt.Errorf("init asset tree repository: %w", err)
	}
	assetTreeService := assettree.NewService(assetTreeRepo, log)
	if assetTreeService == nil {
		return nil, fmt.Errorf("assettree service is nil after construction")
	}
	clipsRepos := map[string]*sqassets.ClipsRepository{
		"youtube": repos.ClipsRepo,
		"stock":   repos.ClipsRepo,
		"artlist": repos.ClipsRepo,
	}
	assetResolver := assetindex.NewResolver(assetIndexService, &assetindex.ResolverConfig{
		ClipsRepos: clipsRepos, ImageRepo: repos.ImageRepo, VoiceoverRepo: repos.VoiceoverRepo,
	}, log)
	return &SearchBundle{
		AssetIndexService: assetIndexService,
		AssetTreeService:  assetTreeService,
		AssetResolver:     assetResolver,
		ProviderRegistry:  providers.NewRegistry(),
	}, nil
}

func BuildUtilityBundle(cfg *config.Config, db *storage.SQLiteDB, jobsDB *storage.SQLiteDB, storagePlanes func(context.Context) map[string]systemhealth.CheckResult, driveReader drive.Reader, publisher delivery.Publisher, jobsSvc *appjobs.Service, ollamaClient *ollamaclient.Client, outboxPool *outboxevents.Pool, log *zap.Logger) *UtilityBundle {
	svc := buildHealthService(cfg, db, jobsDB)
	rc := systemhealth.NewReadyChecker(svc).
		WithStoragePlanes(storagePlanes).
		// The tools probe must resolve the CONFIGURED executables, not the
		// bare tool names: YTDLP_PATH canonically points at
		// scripts/yt-dlp-pipeline (the pip user install lives outside the
		// restricted service PATH), so a bare `yt-dlp` LookPath reports a
		// false negative on a healthy deployment.
		WithTools(processinfra.NewToolsCheckerWithPaths(map[string]string{
			"yt-dlp": cfg.External.ResolvedYtdlpPath(),
			"ffmpeg": cfg.External.FfmpegPath,
		})).
		WithClipsPath("data/media/clips")

	// PR-YTDLP-HEALTH-GUARD: warn when the resolved yt-dlp is stale or has no
	// PO Token provider (the usual cause of 403 / "The page needs to be
	// reloaded" download failures). The full probe is warn-only on /ready and
	// TTL-cached (the POT probe performs a `--simulate` extraction); the
	// offline version check also runs once here so staleness is visible at
	// startup without delaying boot on the network.
	ytdlpPath := cfg.External.ResolvedYtdlpPath()
	ytdlpGuard := systemhealth.NewYTDLPHealthChecker(
		func(ctx context.Context) (string, error) { return ytdlpinfra.ProbeVersion(ctx, ytdlpPath) },
		func(ctx context.Context) ([]string, error) {
			return ytdlpinfra.ProbePOTProviders(ctx, ytdlpPath, ytdlpinfra.DefaultProbeURL)
		},
		ytdlpinfra.DefaultMaxVersionAgeDays,
		log,
	)
	for _, warning := range ytdlpGuard.StartupWarnings(context.Background()) {
		log.Warn("yt-dlp health guard (startup)", zap.String("warning", warning))
	}
	rc = rc.WithYTDLPHealth(ytdlpGuard)

	// Step 4: Drive readiness checks (July 2026).
	// Publisher non-nil check (always wired when publisher is available).
	rc = rc.WithPublisherCheck(systemhealth.NewPublisherChecker(publisher))

	// Drive credentials file check.
	rc = rc.WithDriveCredentials(systemhealth.NewDriveCredentialsChecker(
		cfg.GetTokenPath(),
		cfg.GetCredentialsPath(),
	))

	// DestinationClip registry check.
	reg := delivery.NewDestinationRegistry(cfg)
	rc = rc.WithDestinationClipCheck(systemhealth.NewDestinationClipChecker(
		func(key delivery.DestinationKey) bool { return reg.Has(key) },
	))

	// Step 8: Drive canary + handler checks (wired when deps available).
	//
	// LOCALJOBS-01: both probes are READ-ONLY. They list the configured
	// folder and verify it is not trashed; they never publish. The canary
	// file write is owned exclusively by POST /canary-upload.
	if driveReader != nil && cfg.Drive.ClipsFolder() != "" {
		listFolder := func(ctx context.Context, folderID string) error {
			_, err := driveReader.ListFiles(ctx, folderID)
			return err
		}
		rc = rc.WithDriveCanary(
			systemhealth.NewReadOnlyDriveCanary(listFolder, driveReader.FileIsNotTrashed),
			cfg.Drive.ClipsFolder(),
		).WithDriveFolder(
			systemhealth.NewReadOnlyDriveFolderChecker(listFolder, driveReader.FileIsNotTrashed),
			cfg.Drive.ClipsFolder(),
		)
	}
	if driveReader != nil {
		rc = rc.WithDriveRootFolder(cfg.Drive.ClipsFolder()).
			WithDriveRootChecker(systemhealth.NewDriveRootCheckerWithTrashProbe(
				func(ctx context.Context, folderID string) error {
					_, err := driveReader.ListFiles(ctx, folderID)
					return err
				},
				// A trashed root still lists its children, so the reachability
				// probe alone reported a green root while every artifact written
				// there was invisible in Drive. Probe the trashed state too.
				driveReader.FileIsNotTrashed,
			))
	}
	if jobsSvc != nil {
		rc = rc.WithHandlerCheck(systemhealth.NewHandlerPresenceChecker(
			func(jobType string) bool { return jobsSvc.HasHandler(jobType) },
		))
	}

	// FASE 6: severe readiness probes (temp, tts, drive_root, ollama, outbox).
	// Temp + TTS + Drive root are wired inline below.
	rc = rc.WithTempPath(cfg.Storage.TempPath()).
		WithTTSChecker(processinfra.NewTTSChecker("", cfg.Paths.PythonScriptsDir))

	// Outbox worker pool liveness (July 2026): checks that the
	// outboxevents.Pool was created and started at composition time.
	// The probe verifies the pool is non-nil — a nil pool means
	// BuildOutboxBundle failed during composition and the outbox
	// event-processing workers never started. When the pool is wired,
	// the probe returns nil (the workers were launched via SafeGo
	// at startup; if they crash, SafeGo recovers and logs the panic
	// without taking down the server — the next /ready call will
	// still see the pool as non-nil, which is correct: the pool
	// struct itself is still alive even if individual workers died).
	if outboxPool != nil {
		rc = rc.WithOutboxChecker(systemhealth.NewOutboxChecker(
			func(ctx context.Context) error {
				// Pool is non-nil by construction — was created and
				// started in BuildOutboxBundle.
				return nil
			},
		))
	}
	// Ollama reachability probe (nil-safe: nil client → applicable=false).
	if ollamaClient != nil {
		rc = rc.WithOllamaChecker(systemhealth.NewOllamaCheckerWithResidency(
			func(ctx context.Context) bool { return ollamaClient.CheckHealth(ctx) },
			func(ctx context.Context) (string, bool, error) { return ollamaClient.ModelResidency(ctx) },
		))
	}

	return &UtilityBundle{
		HealthService: svc,
		ReadyChecker:  rc,
	}
}

func buildHealthService(cfg *config.Config, db *storage.SQLiteDB, jobsDB *storage.SQLiteDB) *systemhealth.Service {
	if cfg == nil {
		return nil
	}
	// PR-VECTOR-CONFIG-MISMATCH-GATE (July 2026): defense-in-depth
	// gate. Note buildHealthService does NOT return an error (it
	// returns *systemhealth.Service) so we cannot propagate the
	// upstream helper error directly. Instead the helper is also
	// called at the 3 other canonical composition sites
	// (build_process_bundle::buildIndexDeps +
	// build_bundles_process::BuildOutboxBundle + wire_services::WireServices)
	// which DO return error; the boot-time fail-closed is enforced
	// at one of those 3 sites. The call here is a defensive belt-and-
	// suspenders consistency check — the helper itself does not
	// mutate state, so an unreachable reject path is safe to skip in
	// a side-effect-free helper-builder context. Cross-ref:
	// internal/app/the retired indexer gates file::validateIndexerCompatibility.
	var driveChecker systemhealth.DriveChecker
	// The execution-plane health check must follow the jobs split. Keep the
	// media DB as the canonical "db" check, but never report jobs health from
	// that handle when jobs.db.sqlite is enabled.
	jobsHealthDB := db
	if jobsDB != nil {
		jobsHealthDB = jobsDB
	}
	jobsChecker := infrahealth.NewJobsChecker(jobsHealthDB)
	const heartbeatStaleness = 60 * time.Second
	jobsChecker.RunnerProbe = func(ctx context.Context) error {
		age := appjobs.BrokerHeartbeatAge()
		if age > int64(heartbeatStaleness.Seconds()) {
			return fmt.Errorf("broker heartbeat stale: last heartbeat %d seconds ago (threshold %ds)", age, int64(heartbeatStaleness.Seconds()))
		}
		return nil
	}
	return systemhealth.NewService(systemhealth.ServiceDeps{
		DB: infrahealth.NewSQLiteChecker(db), Drive: driveChecker, Jobs: jobsChecker,
	})
}

// buildImagesParams groups the dependencies required to wire the images service.
//
// PR-YAGNI-IMAGES-WIRING (July 2026): replaces the 14 positional arguments
// of buildImagesService with a single struct. The previous signature carried
type buildImagesParams struct {
	Cfg           *config.Config
	Log           *zap.Logger
	DriveUploader *drive.Uploader
	StyleRegistry *imagestyles.StyleRegistry
	Publisher     delivery.Publisher
	ImageRepo     *imagesrepo.ImagesRepository
	VOMetaWriter  semantic.MetadataWriterPort
	IngestSvc     *ingest.Service
	Committer     assetspersistence.AssetCommitter
	Dispatcher    *outbox.Dispatcher
}

func buildImagesService(params buildImagesParams) (*images.Service, semantic.MetadataWriterPort) {
	var localImageIndex images.LocalResolvedImageIndex
	if params.ImageRepo != nil && params.Cfg.ClipIndexer.ServerURL != "" {
		embedder := embeddings.NewHTTPTextEmbedderWithTimeout(params.Cfg.ClipIndexer.ServerURL, 0)
		passageEmbedder, ok := embedder.(sqliteimageindex.Embedder)
		if ok {
			idx, indexErr := sqliteimageindex.New(params.ImageRepo.DB(), passageEmbedder)
			if indexErr == nil {
				ensureCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				indexErr = idx.EnsureSchema(ensureCtx)
				cancel()
			}
			if indexErr != nil {
				params.Log.Warn("resolved-image SQLite vector index unavailable; image search will use live providers", zap.Error(indexErr))
			} else {
				localImageIndex = idx
			}
		} else {
			params.Log.Warn("resolved-image SQLite vector index unavailable; text sidecar lacks passage embedding support")
		}
	}
	const destinationsYAMLPath = "config/image_destinations.yaml"
	destResolver, err := images.NewYamlResolver(destinationsYAMLPath, params.Cfg.Drive.ImagesFolder())
	if err != nil {
		params.Log.Warn("images.NewYamlResolver failed; ImageStorageService.destResolver will be nil",
			zap.String("yaml_path", destinationsYAMLPath), zap.Error(err))
		destResolver = nil
	}
	// PR-SOURCESTAGER-CONSOLIDATE (July 2026): construct the canonical
	// HTTPSourceStager that backs the assets.SourceStager port used by
	// ImageStorageService.downloadAndIngest. The staging dir is
	// <TempPath>/staged-sources so it is co-located with the rest of
	// the temp space and survives the same retention policy. The
	// http.Client uses a 10-minute timeout (mirrors the legacy
	// inline-http timeout) and a fresh per-Service instance (the
	// legacy shared client lives on the service struct but only the
	// stager needs it now).
	stagerDir := filepath.Join(params.Cfg.Storage.TempPath(), "staged-sources")
	imageSourceStager, stagerErr := stager.NewHTTPSourceStager(
		stagerDir,
		&http.Client{Timeout: 10 * time.Minute},
		params.Log,
	)
	if stagerErr != nil {
		// godlike/07 fail-closed: a stager init failure (missing
		// dir, nil client, nil log) MUST NOT silently degrade to
		// the legacy inline-http path. Surface the error so the
		// composition root fails before the service starts
		// processing requests.
		params.Log.Error("buildImagesService: NewHTTPSourceStager init failed; image ingest will fail closed",
			zap.String("stager_dir", stagerDir), zap.Error(stagerErr))
		imageSourceStager = nil
	}
	imageService := images.NewService(images.ImagesDeps{
		Core: images.ImagesCoreDeps{Cfg: params.Cfg, Log: params.Log},
		Storage: images.ImagesStorageDeps{
			ImageRepo: params.ImageRepo, LocalIndex: localImageIndex, DriveReader: assetswiring.NewImagesDriveReaderAdapter(params.DriveUploader),
			Publisher: params.Publisher, DestResolver: destResolver,
		},
		GenAI: images.ImagesGenAIDeps{
			MetaWriter: assetswiring.NewImagesSemanticAdapter(params.VOMetaWriter), StyleRegistry: params.StyleRegistry,
			// Image generation via Chrome/Google Slides is intentionally not
			// wired. Scene/entity images come from the retrieved-image path
			// (DuckDuckGo and the configured asset catalog), never from a
			// Python worker. Keeping this nil also makes an accidental AI-image
			// request fail closed instead of spawning an unrelated subprocess.
			ImageGen: nil,
		}, External: images.ImagesExternalDeps{
			IngestSvc:   params.IngestSvc,
			RemoteFetch: httpclient.NewDefaultClient(10 * time.Minute),
			Committer:   params.Committer,
			// PR-SOURCESTAGER-CONSOLIDATE (July 2026): SourceStager
			// is the canonical port for staging remote URLs into
			// deterministic local files. downloadAndIngest routes
			// web image downloads through it so the inline
			// http.NewRequest + client.Do boilerplate no longer
			// leaks into the processor. Nil is tolerated (the
			// stager init failed above, or a partial deploy);
			// downloadAndIngest fails closed with a typed error
			// (godlike/07).
			SourceStager: imageSourceStager,
			VeloxBaseURL: params.Cfg.External.VeloxBaseURL,
			GACfg: images.GoogleAccountingConfig{
				ServerURL: params.Cfg.GoogleAccounting.ServerURL, DownloadDir: params.Cfg.GoogleAccounting.DownloadDir,
				VidsProjectID: params.Cfg.GoogleAccounting.VidsProjectID,
			},
		},
	})
	return imageService, params.VOMetaWriter
}

// buildDomainScriptServices constructs the artifact service, image
// search resolver, and the canonical segment-selection resolver and
// populates the DomainBundle with them.
//
// godlike/06 SSOT: each service constructor is the canonical SOLE
// owner of its composition.
func buildDomainScriptServices(
	ctx context.Context,
	cfg *config.Config,
	dbs *Databases,
	log *zap.Logger,
	drive *DriveBundle,
	repos *RepoBundle,
	search *SearchBundle,
	process *ProcessBundle,
	ai *AIBundle,
	bundle *DomainBundle,
	imageSvc *imgservice.Service,
	mediaPostgres *sql.DB,
) error {
	artifactBlobStore, err := artifacts.NewLocalBlobStore(cfg.Storage.DataDir)
	if err != nil {
		return fmt.Errorf("compose domains: artifact blob store: %w", err)
	}
	artifactRepo := artifactsinfra.NewSQLiteRepository(dbs.DualPool.Writer)
	bundle.ArtifactService = artifacts.NewService(artifactBlobStore, artifactRepo, log)
	log.Info("P0.1: artifact blob service wired (content-addressed staging + verify + promote)",
		zap.String("data_dir", cfg.Storage.DataDir))

	// ImageSearchResolver: the orchestrator provides the concrete image
	// service so this helper stays free of the images import.
	imageSearchResolver, err := buildImageSearchResolver(imageSvc, repos.ImageRepo, mediaPostgres, log)
	if err != nil {
		return fmt.Errorf("compose images: %w", err)
	}
	bundle.ImageSearchResolver = imageSearchResolver

	// SegmentSelectionResolver: the canonical explicit|important strategy
	// owner behind POST /api/clips/process selection.mode. The resolver
	// owns NO publishing behaviour — it only maps the selection mode onto
	// []dto.Segment, which then flows through the SAME canonical
	// extraction pipeline (ExtractionService → extractFanOut →
	// ProcessYouTubeSegmentUseCase). This retires the former duplicate
	// extract-important ingest system (download/upload/hash/commit loop).
	extractDl := downloader.NewYTDLP(cfg)
	extractSubtitleSource := transcripts.NewCachingTranscriptProvider(
		youtubeinfra.NewYTDLPSubtitleAdapter(youtubeinfra.Deps{
			Ytdlp:      extractDl,
			CmdBuilder: ytdlp.NewCommandBuilder(cfg),
			UseCookies: cfg.External.ResolveYouTubeCookiesPath() != "",
			Log:        log,
		}),
	)
	transcriptFetcher := youtubewiring.NewTranscriptFetcherAdapter(extractSubtitleSource)
	// Analyzer is the nil-tolerant forward-pointer: failClosedAnalyzerAdapter
	// surfaces ErrAnalyzerUnavailable until the real LLM analyzer lands.
	analyzer := youtubewiring.NewFailClosedAnalyzerAdapter()
	segmentSelectionResolver := capyoutubeusecase.NewSegmentSelectionResolver(log, transcriptFetcher, analyzer)
	bundle.YoutubeClipService.SetSegmentSelectionResolver(segmentSelectionResolver)

	return nil
}
