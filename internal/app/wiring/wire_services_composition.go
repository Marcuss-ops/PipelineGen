// Package app — wire_services_composition.go (COMPOSITION FLOW, July 2026
// split).
//
// Split rationale, see wire_services.go header.
//
// This file owns the COMPOSITION stage: the chain that:
//  1. Opens Databases
//  2. Runs migrations
//  3. Calls NewComposition (builds *ComposeRoot with 12 bundles)
//  4. Constructs the local broker (PR-WORKER-RUNNER-INPROCESS-MIGRATION,
//     July 2026)
//  5. Wires JobFinalizer for Path B artifact-producing jobs
//     (PR-COMPLETE-WORKER-BROAD-FIX, July 2026)
//  6. Starts background jobs (jobs.startupPlan captured for server
//     lifecycle)
//  7. Builds the cleanup func (LIFO)
//
// Cross-file deps (same package `app`, accessed without explicit imports):
//   - WireRegistry (in orchestration file + registry.go)
//   - NewComposition (composition.go)
//   - startBackgroundJobs (go)
//   - buildCleanup (shutdown.go)
//   - security.SetAllowedHosts (infra/security)
//   - workernodes.NewWorkerNodesRepository + localbroker.New +
//     localbroker.NewProgressCoalescer + assetfinalizer.NewAssetTxFinalizer
//   - jobsfinalizer.New
//
// The composition-buildable assets (broker, finalizer, textTracks.FanOut
// wiring) are stored on *ComposeRoot bundles so the orchestration stage
// (wire_services_orchestration.go) can re-cast them as typed ports.
//
// Why NOT extend the split inside WireServices for assetSvc +
// workerHandler construction: those two are built FROM root.* fields +
// broker AFTER initCompositionMinimal has returned, and they live
// exclusively in AppDeps.Handlers.WorkerHandler (not on ComposeRoot).
// Promoting them to composition would require adding fields to
// ComposeRoot, which violates the godlike/06 SSOT contract for this
// refactor (ComposeRoot contract must stay unchanged).
package wiring

import (
	"context"
	"fmt"
	sqlport "github.com/Marcuss-ops/PipelineGen/pkg/sqlport"
	"time"

	jobscheduling "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/scheduling"

	wiringfinalization "github.com/Marcuss-ops/PipelineGen/internal/app/wiring/finalization"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring/finalizedrive"
	assetfinalizer "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/finalizer"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	jobsfinalizer "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/finalize"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	localbroker "github.com/Marcuss-ops/PipelineGen/internal/platform/jobs/local"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/workernodes"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outboxevents"
	"github.com/Marcuss-ops/PipelineGen/pkg/security"
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

// initCompositionMinimal is the public-name entry for servers and tests
// that do NOT need a parent ctx (defaults to context.Background()).
func initCompositionMinimal(cfg *config.Config, log *zap.Logger, mode string) (*ComposeRoot, *backgroundJobs, CleanupFunc, error) {
	return initCompositionMinimalWithContext(context.Background(), cfg, log, mode, context.Background())
}

func initCompositionMinimalWithContext(_ context.Context, cfg *config.Config, log *zap.Logger, mode string, parent context.Context) (*ComposeRoot, *backgroundJobs, CleanupFunc, error) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)

	hosts := append(cfg.Security.AllowedDownloadHosts, "youtube.com", "youtu.be", "www.youtube.com")
	security.SetAllowedHosts(hosts)
	log.Info("Configured download host whitelist", zap.Int("hosts_count", len(hosts)))

	dbs, err := InitDatabases(ctx, cfg, log)
	if err != nil {
		cancel()
		return nil, nil, nil, err
	}

	partialCleanup := func() {
		cancel()
		if dbs.Main != nil {
			if err := dbs.Main.Close(); err != nil {
				log.Error("Failed to close main database during cleanup", zap.Error(err))
			}
		}
	}

	if err := RunAllMigrations(dbs, log); err != nil {
		partialCleanup()
		return nil, nil, nil, fmt.Errorf("failed to run database migrations: %w", err)
	}

	root, err := NewComposition(parent, cfg, dbs, log)
	if err != nil {
		partialCleanup()
		return nil, nil, nil, fmt.Errorf("failed to build composition root: %w", err)
	}
	root.Mode = mode

	// PR-WORKER-RUNNER-INPROCESS-MIGRATION (July 2026): construct the
	// local broker BEFORE startBackgroundJobs so the job-runner sees a
	// non-nil CompletionPort and routes artifact-producing jobs
	// through CompleteWithArtifacts instead of failing with
	// "CompletionPort not wired". The WireServices caller reuses this
	// same broker instance via type-assertion for the full
	// appjobs.Broker surface needed by the internal worker handler.
	workerNodesRepo := workernodes.NewWorkerNodesRepository(dbs.DualPool.Writer)

	progressCoalesceWindow := 100 * time.Millisecond
	if cfg.Jobs.ProgressCoalesceWindow != "" {
		if parsed, perr := time.ParseDuration(cfg.Jobs.ProgressCoalesceWindow); perr == nil && parsed >= 0 {
			progressCoalesceWindow = parsed
		} else if perr != nil {
			log.Warn("invalid VELOX_PROGRESS_COALESCE_WINDOW; using default 100ms",
				zap.String("raw", cfg.Jobs.ProgressCoalesceWindow), zap.Error(perr))
		}
	}
	// Coalescer is ALWAYS constructed — when Window=0 the coalescer
	// runs in passthrough mode (every Take → immediate SetProgress),
	// which keeps the broker-side Progress + FlushJob paths uniform.
	progressSink := root.Jobs.Repo
	progressCoalescer := localbroker.NewProgressCoalescer(progressSink, localbroker.ProgressCoalesceConfig{
		Window: progressCoalesceWindow,
	}, log)

	broker, err := localbroker.New(localbroker.Deps{
		Jobs:      root.Jobs.Repo,
		Workers:   workerNodesRepo,
		Progress:  progressSink,
		Coalescer: progressCoalescer,
		Log:       log,
	})
	if err != nil {
		partialCleanup()
		return nil, nil, nil, fmt.Errorf("wire broker: %w", err)
	}
	// TIGHTENING (July 2026, godlike/07): explicit nil-broker fail-closed guard. Today
	// localbroker.New never returns (nil, nil), so this branch is dead code; it is a
	// permanent composition-time assertion that any future factory-method mutation
	// cannot smuggle a nil pointer into root.Jobs.Broker. If tripped, the partialCleanup
	// path is identical to the err branch so the operator's runbook surface is uniform.
	if broker == nil {
		partialCleanup()
		return nil, nil, nil, fmt.Errorf("wire broker: constructed broker is nil (Deps produced nil pointer despite err=nil)")
	}
	root.Jobs.Broker = broker

	// PR-COMPLETE-WORKER-BROAD-FIX (July 2026): wire the canonical
	// JobFinalizer into the broker at construction time so Path B
	// artifact-producing jobs (script.generate, image.generate.google,
	// books.process, lessons.process) can complete via the single-TX
	// finalization spine. root.Outbox.EventsRepo is available because
	// NewComposition already ran BuildProcessBundle which populated it.
	if root.Outbox != nil && root.Outbox.EventsRepo != nil {
		assetCommitter, err := newCanonicalAssetCommitter(root.MediaPostgres, log)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("wire services composition: canonical media writer: %w", err)
		}
		if assetCommitter != nil {
			assetTx := assetfinalizer.NewAssetTxFinalizer(log, assetCommitter)
			if root.TextTracks != nil {
				assetTx.WithFanOut(root.TextTracks.FanOut)
			}
			jobDB := root.DB.DB
			if root.Jobs != nil && root.Jobs.DB != nil && root.Jobs.DB.DB != nil {
				jobDB = root.Jobs.DB.DB
			}
			jobOutbox := outboxevents.NewRepository(jobDB)
			finalizer := jobsfinalizer.New(sqlport.WrapDB(jobDB), jobOutbox, nil, log)
			// MEDIA-SSOT P0-2 (September 2026): assetCommitter is non-nil only for
			// a media PostgreSQL handle, and the job terminal state is always on
			// the SQLite job plane — the engines cannot share a tx. Use the
			// two-phase split-plane boundary unconditionally; the legacy
			// single-transaction shape would have handed a PostgreSQL committer
			// a SQLite job transaction.
			broker.WithFinalizer(wiringfinalization.NewSplitPlaneFinalizer(
				root.MediaPostgres, pgmedia.NewOutboxRepository(root.MediaPostgres), assetTx, finalizer,
			))
			if root.Drive != nil && root.Drive.Publisher != nil {
				preparation := assetfinalizer.NewArtifactPreparation(drive.NewArtifactPublisherAdapter(root.Drive.Publisher, log), log)
				broker.WithArtifactPreparation(preparation)
				log.Info("wired canonical ArtifactPreparation into local broker; staged artifacts publish through Drive before finalization")
				// L10 — deferred Drive publication for the post_writer deliverables:
				// the artifact bytes stage into the local content-addressed object
				// store (H1) and the delivery intent rides the completion outbox, so
				// the ~18-31 s upload leaves the user's critical path. Enabled ONLY
				// when consumer and producer wire together: without a registered
				// consumer the broker keeps the synchronous path and emits no intent.
				// The delivery intent is enqueued into the SAME outbox plane the
				// finalizer writes (jobs.db when the jobs plane is split), and the
				// consumer must register on the registry that drains THAT plane.
				splitJobsPlane := root.Jobs != nil && root.Jobs.DB != nil && root.Jobs.DB.DB != nil
				var outboxRegistry *outboxevents.HandlerRegistry
				if root.Outbox != nil {
					outboxRegistry = finalizedrive.FinalizeDriveOutboxRegistry(root.Outbox.EventsRegistry, root.Outbox.JobsEventsRegistry, splitJobsPlane)
				}
				if mutator, mutatorOK := assetCommitter.(persistence.AssetMutator); mutatorOK && outboxRegistry != nil {
					objectStore, storeErr := finalizedrive.BuildFinalizeDriveObjectStore(cfg)
					if storeErr != nil {
						log.Warn("deferred finalize Drive publication NOT wired: object store unavailable; keeping the synchronous publication path", zap.Error(storeErr))
					} else {
						var observer *kernobs.RunObserver
						if root.ObservabilityDB != nil {
							observer = finalizedrive.FinalizeDriveDeliveryObserver(root.ObservabilityDB.DB)
						}
						// The legacy <data>/cas root is opened read-only so an intent
						// enqueued before the staging split still resolves; it is never
						// deleted from (the entity-image cache lives there).
						legacyObjectStore, legacyErr := finalizedrive.BuildLegacyFinalizeDriveObjectStore(cfg)
						if legacyErr != nil {
							log.Warn("legacy finalize CAS not readable; pre-split delivery intents must be re-emitted", zap.Error(legacyErr))
							legacyObjectStore = nil
						}
						var pendingEvents *outboxevents.Repository
						if splitJobsPlane {
							pendingEvents = outboxevents.NewRepository(root.Jobs.DB.DB)
						} else if root.Outbox != nil {
							pendingEvents = root.Outbox.EventsRepo
						}
						if regErr := finalizedrive.RegisterFinalizeDriveDeliveryHandler(outboxRegistry, preparation, mutator, objectStore, legacyObjectStore, finalizedrive.FinalizeDriveStagingDir(cfg), root.Jobs.Repo, pendingEvents, observer, log); regErr != nil {
							partialCleanup()
							return nil, nil, nil, fmt.Errorf("wire services composition: %w", regErr)
						}
						broker.WithDeferredDrivePublication(objectStore)
						log.Info("wired deferred finalize Drive publication: finalize.drive_delivery.requested.v1 → outbox consumer (staged through the H1 object store)")
					}
				}
			} else {
				log.Warn("canonical ArtifactPreparation NOT wired: Drive publisher unavailable; staged artifact jobs will fail closed")
			}
			// RenderingGen overlays resolve their parent video's Drive folder
			// below the already-resolved video folder (/video/.../overlay/).
			// MEDIA-SSOT P2-9 Phase 2: the parent video's folder_id lives on the
			// PostgreSQL media SSOT, so the resolver reads root.MediaPostgres —
			// never root.DB (the operational SQLite store, which holds no media
			// rows). This branch already guarantees a media PostgreSQL handle
			// (assetCommitter != nil), so the resolver is always engine-correct
			// here; the legacy drive_folder_id fallback was deleted with the
			// SQLite resolver (measured: the SSOT has no such column and 0 rows
			// depended on it).
			broker.WithArtifactFolderResolver(pgmedia.NewMediaFolderResolver(root.MediaPostgres))
			log.Info("wired JobFinalizer into local broker at construction time (Path B artifact-producing jobs can now complete via CompleteWithArtifacts)")
		}
	} else {
		// PR-COMPLETE-WORKER-FAIL-BOOT (Aug 2026): if the canonical
		// registry declares ANY artifact-producing job type with
		// ArtifactOwnershipWorkerSpine (CompleteWithArtifacts required),
		// a missing finalizer wiring is a BOOT FAILURE, not a WARN.
		//
		// A server that cannot complete artifact-producing jobs MUST
		// NOT start — the deferred failure (ErrFinalizerNotConfigured at
		// CompleteWithArtifacts time) would orphan every such job in
		// RUNNING until lease expiry (~5 min), creating a silent outage
		// that is much harder to diagnose than a boot-time crash loop.
		spineTypes := jobscheduling.SpineJobTypes()
		if len(spineTypes) > 0 {
			partialCleanup()
			return nil, nil, nil, fmt.Errorf(
				"fail boot: cannot wire JobFinalizer for artifact-producing jobs (root.Outbox=%v, root.Outbox.EventsRepo=%v, root.DB=%v). %d registered job type(s) require CompleteWithArtifacts: %v. Fix: ensure the outbox, events repo, and DB are available at composition time",
				root.Outbox == nil, root.Outbox != nil && root.Outbox.EventsRepo == nil, root.DB == nil,
				len(spineTypes), spineTypes,
			)
		}
		log.Warn("JobFinalizer NOT wired into local broker (one or more deps nil — root.Outbox, root.Outbox.EventsRepo, or root.DB). No worker-spine job types registered, so this is safe.",
			zap.Bool("Outbox_nil", root.Outbox == nil))
	}

	jobs := startBackgroundJobs(parent, cfg, dbs, root, log, mode)
	cleanup := buildCleanup(dbs, root, jobs, cancel, log)

	return root, jobs, cleanup, nil
}
