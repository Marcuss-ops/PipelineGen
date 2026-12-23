package wiring

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	scriptwiring "github.com/Marcuss-ops/PipelineGen/internal/app/modules/script"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/renderinggen"
	"go.uber.org/zap"
)

func wireScriptGenerationOverlayQueue(runner *scriptgen.Runner, cfg *config.Config, root *ComposeRoot, log *zap.Logger) error {
	if queueURL := strings.TrimSpace(cfg.External.RenderingGenQueueURL); queueURL != "" {
		queueClient := renderinggen.New(queueURL)
		queueClient.SetAssetPrefetcher(renderinggen.NewHTTPAssetPrefetcher(renderingGenStoreURL(cfg)))
		prepareEnqueuer, err := scriptgen.NewQueuePrepareEnqueuer(queueClient)
		if err != nil {
			return fmt.Errorf("build queue prepare enqueuer: %w", err)
		}
		runner.SetOverlayPrepareEnqueuer(prepareEnqueuer)
		renderEnqueuer, err := scriptgen.NewQueueRenderEnqueuer(queueClient)
		if err != nil {
			return fmt.Errorf("build queue render enqueuer: %w", err)
		}
		renderEnqueuer.SetDynamicMapVideoCacheDir(cfg.Storage.FullPath("dynamic-map-video-cache"))
		mapGPUGate, gateErr := scriptgen.NewDynamicMapGPUAdmission()
		if gateErr != nil {
			return fmt.Errorf("build shared dynamic-map GPU admission gate: %w", gateErr)
		}
		renderEnqueuer.SetDynamicMapGPUGate(mapGPUGate)
		if cfg.External.RenderingGenPollIntervalMS > 0 {
			renderEnqueuer.SetPollInterval(time.Duration(cfg.External.RenderingGenPollIntervalMS) * time.Millisecond)
		}
		// Reuse the canonical queue identity for retries/replays. A new render is
		// requested explicitly by a new plan/force-refresh request; making every
		// submission fresh here caused identical overlays to be rendered and
		// published repeatedly.
		renderEnqueuer.SetFreshRender(false)
		// Pipelining depth for the per-item overlay renders. This is not a GPU
		// bound: the worker's worker.gpu_lanes remains the only authority on
		// concurrent GPU work, so this overlaps the per-item pre/post chain
		// without oversubscribing the device.
		renderEnqueuer.SetItemRenderPool(cfg.Scripts.SeparateItemRenderWorkers)
		scriptwiring.WireOverlayRenderCache(scriptCacheDB(root), renderEnqueuer, log)
		// Generated semantic overlays have their own canonical root. Clip
		// renders use a separate routing contract and must not influence this
		// destination: <Overlay Chronon>/<JobID>/<language>/overlay.
		overlayParentFolderID := cfg.Drive.OverlayRenderFolder()
		if root.Drive != nil && root.Drive.Publisher != nil && strings.TrimSpace(overlayParentFolderID) != "" {
			drivePublisher := drive.NewArtifactPublisherAdapter(root.Drive.Publisher, log)
			overlayPublisher := renderinggen.NewDriveOverlayArtifactPublisher(drivePublisher)
			overlayPublisher.SetRootFolderID(overlayParentFolderID)
			// Every generated semantic overlay is routed by JobID/PlanID and
			// language. The configured folder is only the root; an empty
			// ScriptsGenerateFolder must not silently flatten the overlay tree.
			overlayPublisher.SetScriptLanguageRouting(true)
			publicationPublisher, pubErr := wireDurableOverlayPublisher(root, overlayPublisher)
			if pubErr != nil {
				return pubErr
			}
			// Stream each certified overlay into the Master prewarm path as soon
			// as the publisher has made it durable. The final FINALIZE then names
			// bytes the Master and its workers already hold.
			if submitter := runner.FinalJobSubmitter(); submitter != nil {
				if warmer, ok := submitter.(interface {
					PrewarmOverlayArtifact(context.Context, string, scriptgen.RenderArtifact)
				}); ok {
					publicationPublisher = scriptwiring.NewPrewarmOverlayPublisher(publicationPublisher, warmer.PrewarmOverlayArtifact)
				}
			}
			renderEnqueuer.SetArtifactPublisher(publicationPublisher)
			// RenderingGen has already certified immutable bytes when the
			// enqueuer returns. Drive publication and analytics therefore run on
			// the bounded post-render pool, and the durable outbox owns the
			// delivery after the run is COMPLETED. The runner never joins the
			// pool: rendered is not delivered.
			renderEnqueuer.SetPublicationWorkers(cfg.Scripts.OverlayPublicationWorkers)
			renderEnqueuer.SetAsyncPublication(true)
			log.Info("overlay artifact Drive publisher wired",
				zap.String("parent_folder_id", overlayParentFolderID),
				zap.String("child_folder", "overlay"),
				zap.Bool("durable_outbox", publicationPublisher != overlayPublisher))
		} else {
			// Ordinary certified video renders do not need a Drive copy. The
			// queue fails closed if a final-job delivery explicitly requires one.
			// Single publication path (TICKET-MAX-THROUGHPUT-OVERLAY-
			// ARCHITECTURE §9.3.3 punto 5): the bounded post-render pool owns
			// any publication work in EVERY configuration — Drive-backed or
			// analytics-only — so no submit-side wait can ever serialize a
			// render lane behind Drive/analytics latency, and completion does
			// not wait for the delivery pool either.
			renderEnqueuer.SetPublicationWorkers(cfg.Scripts.OverlayPublicationWorkers)
			renderEnqueuer.SetAsyncPublication(true)
			log.Info("overlay Drive publisher unavailable; local certified renders remain enabled",
				zap.Int("publication_workers", cfg.Scripts.OverlayPublicationWorkers))
		}
		var analyticsDB *sql.DB
		// render_attempt_analytics lives in the cache plane (audit 2026-12-23,
		// ticket 03): the media primary DB no longer carries the table.
		if root.CacheDB != nil && root.CacheDB.DB != nil {
			analyticsDB = root.CacheDB.DB
		}
		renderEnqueuer.SetRecorder(wireRenderAttemptRecorder(analyticsDB, log))
		runner.SetOverlayRenderEnqueuer(renderEnqueuer)
		// Bounded multilingual render fan-out. It replaces the serial
		// per-language render loop, so N languages no longer wait on Chronon
		// one after another. The RenderingGen worker still owns gpu_lanes, so
		// this bounds pipelining, not device load.
		runner.SetOverlayRenderConcurrency(cfg.Scripts.OverlayRenderConcurrency)
		log.Info("overlay.prepare enqueuer wired to RenderingGen queue",
			zap.String("url", queueURL),
			zap.Int("overlay_render_concurrency", runner.OverlayRenderConcurrency()))
	} else {
		log.Warn("overlay.prepare enqueue disabled: RENDERINGGEN_QUEUE_URL is not configured")
	}
	return nil
}
