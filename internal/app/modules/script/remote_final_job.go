package script

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/app/knobs"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/prewarmmanifest"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	kernelrenderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/renderinggen"
)

func (a *RemoteFinalJobAdapter) SubmitFinalJob(ctx context.Context, runID string, req scriptgen.GenerateRequest, result *scriptgen.GenerateResult) (scriptgen.RemoteFinalJobResult, error) {
	started, err := a.StartFinalJob(ctx, runID, req, result)
	if err != nil {
		return started, err
	}
	attachStarted := time.Now()
	remote, waitErr := a.attachFinalJob(ctx, started.JobID, a.attachBudget, req)
	recordRemoteFinalJobWait(ctx, attachStarted)
	receipt := finalJobResult(started.JobID, remote)
	// The attach result only knows Master-clock phases; the locally measured
	// handoff belongs to the receipt the submission produced.
	receipt.Timing = mergeFinalJobTiming(started.Timing, receipt.Timing)
	receipt, downloadErr := a.materializeFinalReceipt(ctx, req, receipt)
	if downloadErr != nil {
		return receipt, errors.Join(finalJobWaitError(waitErr), downloadErr)
	}
	// The Master has muxed the audio it downloaded: the final master object is
	// now one-shot garbage on the transfer buffer. Release it immediately so the
	// store does not have to wait for the TTL sweep (best-effort).
	if strings.EqualFold(strings.TrimSpace(receipt.Status), "SUCCEEDED") {
		releaseFinalJobOneShotObjects(ctx, result)
	}
	if receipt.RecoveredFrom != "" {
		// Artifact-first recovery: the Master's finalize gate failed after the
		// bytes were published, and the verified artifact IS the render. The
		// wait error describes the gate, not the output.
		return receipt, nil
	}
	return receipt, finalJobWaitError(waitErr)
}

// attachFinalJob waits on the job this attempt submitted. The delivery contract
// decides the wait: `required` waits for the Master's upload too, `optional`
// stops at the rendered composite, and `none` has nothing to wait for.
//
// A social publication is part of the run's result, so an optional run that also
// publishes to a channel still waits for the delivery plan: what it refuses to
// wait for is the Drive copy, not a post the caller asked for.
func (a *RemoteFinalJobAdapter) attachFinalJob(ctx context.Context, jobID string, budget time.Duration, req scriptgen.GenerateRequest) (remotejob.Result, error) {
	if req.Delivery.WaitsForDriveDelivery() || len(req.PublishingTargets) > 0 {
		return a.client.Attach(ctx, jobID, budget)
	}
	return a.client.AttachRender(ctx, jobID, budget)
}

// materializeFinalReceipt pulls the composite back to this host, unless the
// Master owns the copy. Under `optional` the bytes stay where they are: the
// Master uploads them to Drive from its own delivery plan, and downloading
// 200–450 MB only to hand them back would move the file twice for a copy this
// run never reads. The artifact record still names the Master's certified
// identity and reports the delivery as pending.
func (a *RemoteFinalJobAdapter) materializeFinalReceipt(ctx context.Context, req scriptgen.GenerateRequest, receipt scriptgen.RemoteFinalJobResult) (scriptgen.RemoteFinalJobResult, error) {
	if finalJobMasterOwnsCompositeDelivery(req) && strings.EqualFold(strings.TrimSpace(receipt.Status), "SUCCEEDED") {
		return receipt, nil
	}
	return a.withDownloadedArtifact(ctx, receipt)
}

// CheckFinalJobCapabilities is called from the initial media-preflight stage,
// before any scene generation or rendering. The Master must advertise the
// runtime features a stock-bearing final-job request needs.
// readRendererInventory reads the live worker inventory. When the source
// supports the versioned contract it is preferred, so revisions, freshness and
// codecs arrive next to the capability list; otherwise the legacy capability
// list is read and its failure classified into the same typed inventory
// errors, so both paths surface machine-readable codes.
func (a *RemoteFinalJobAdapter) readRendererInventory(ctx context.Context) ([]string, error) {
	if typed, ok := a.rendererCapabilities.(interface {
		Inventory(context.Context) (renderinggen.InventoryDocument, error)
	}); ok {
		doc, err := typed.Inventory(ctx)
		if err != nil {
			return nil, err
		}
		if doc.Capabilities == nil {
			doc.Capabilities = []string{}
		}
		return doc.Capabilities, nil
	}
	available, err := a.rendererCapabilities.Capabilities(ctx)
	if err != nil {
		return nil, renderinggen.ClassifyInventoryError(err)
	}
	return available, nil
}

func (a *RemoteFinalJobAdapter) CheckFinalJobCapabilities(ctx context.Context, req scriptgen.GenerateRequest) error {
	needsStock := len(req.StockBindings) > 0 || strings.EqualFold(strings.TrimSpace(string(req.MediaMode)), "stock_only") || strings.EqualFold(strings.TrimSpace(string(req.MediaMode)), "mixed")
	effectCapabilities := requiredImageEffectCapabilities(req)
	// require_gpu: true means the queue will store the job as gpu_only and
	// hand it only to a worker that proves the GPU lane. Proving that here,
	// before TTS and media work, turns a job that can never be served into an
	// immediate, readable rejection instead of a run that waits in the queue.
	requiresGPULane := req.Render.RequiresGPU()
	needsLiveInventory := len(effectCapabilities) > 0 || requiresGPULane
	// TT-01: a FinalJob request always probes the mounted routes, even when it
	// needs no stock capability. The old early return skipped the route probe
	// for clip-only final jobs, which is exactly how the 2026-12-23 incident
	// reached PUBLISHING_DOCUMENTS before the 404.
	if !needsLiveInventory && !req.FinalJob {
		return nil
	}
	if a == nil || a.client == nil {
		if requiresGPULane {
			return fmt.Errorf("EXECUTION_POLICY_INCOMPATIBLE: require_gpu is set but the remote renderer capability client is not configured")
		}
		if len(effectCapabilities) > 0 {
			return fmt.Errorf("UNSUPPORTED_GPU_EFFECT: remote renderer capability client is not configured")
		}
		return fmt.Errorf("remote final-job capability client is not configured")
	}
	if needsLiveInventory {
		missingEffect := ""
		if a.rendererCapabilities == nil {
			if requiresGPULane {
				return fmt.Errorf("EXECUTION_POLICY_INCOMPATIBLE: require_gpu is set but the live RenderingGen capability source is not configured")
			}
			return fmt.Errorf("UNSUPPORTED_GPU_EFFECT: live RenderingGen capability source is not configured")
		}
		available, invErr := a.readRendererInventory(ctx)
		if invErr != nil {
			// The wrapped error is a *renderinggen.InventoryError whose code
			// (INVENTORY_TIMEOUT/UNREACHABLE/HTTP_*) classifies the read
			// failure from machine data, so a retrying consumer can tell a
			// transient inventory fault from a deterministic capability
			// verdict without parsing prose (VeloxEditiingg #47, step 2).
			if requiresGPULane {
				return fmt.Errorf("EXECUTION_POLICY_INCOMPATIBLE: read live RenderingGen capabilities: %w", invErr)
			}
			return fmt.Errorf("UNSUPPORTED_GPU_EFFECT: read live RenderingGen capabilities: %w", invErr)
		}
		availableSet := make(map[string]struct{}, len(available))
		for _, capability := range available {
			name := strings.TrimSpace(capability)
			if name != "" {
				availableSet[name] = struct{}{}
			}
		}
		// An empty inventory means no live worker advertised anything (an
		// older worker build, or no worker at all): it is "cannot prove",
		// never "supports nothing", so a GPU-demanding request fails closed.
		if requiresGPULane {
			if _, ok := availableSet[kernelrenderqueue.CapabilityGPU]; !ok {
				return fmt.Errorf("EXECUTION_POLICY_INCOMPATIBLE: require_gpu is set (gpu_only) but no live RenderingGen worker advertises the %q capability", kernelrenderqueue.CapabilityGPU)
			}
		}
		if len(effectCapabilities) > 0 {
			missing := make([]string, 0, len(effectCapabilities))
			for _, capability := range effectCapabilities {
				if _, ok := availableSet[capability]; !ok {
					missing = append(missing, capability)
				}
			}
			if len(missing) > 0 {
				sort.Strings(missing)
				missingEffect = "UNSUPPORTED_GPU_EFFECT: renderer is missing " + strings.Join(missing, ", ")
			}
		}
		if missingEffect != "" {
			return fmt.Errorf("%s", missingEffect)
		}
	}
	if req.FinalJob {
		// The route probe is independent of the capability inventory: a healthy
		// inventory from the wrong process still fails PREPARE with HTTP 404.
		if err := a.client.CheckFinalJobRoutes(ctx); err != nil {
			return fmt.Errorf("FINAL_JOB_ROUTE_UNAVAILABLE: %w", err)
		}
		if needsStock {
			return a.client.CheckCapabilities(ctx, scriptgen.FinalJobStockSourceCertificationCapability)
		}
	}
	return nil
}

func requiredImageEffectCapabilities(req scriptgen.GenerateRequest) []string {
	if req.OverlayStyle == nil || req.OverlayStyle.Image == nil {
		return nil
	}
	image := req.OverlayStyle.Image
	required := make(map[string]struct{})
	add := func(name string) {
		if name != "" {
			required["overlay.effect."+name] = struct{}{}
		}
	}
	if image.Shadow != nil && image.Shadow.Enabled || image.Radius != nil && *image.Radius > 0 {
		add("drop_shadow")
	}
	if image.Glow != nil {
		add("glow")
	}
	for _, effect := range image.Effects {
		typ := strings.TrimSpace(effect.Type)
		switch typ {
		case "", "none":
		case "black_and_white":
			add("saturation")
		case "glitch":
			add("wave_warp")
			add("chromatic_aberration")
			add("noise")
		case "archive_print":
			add("saturation")
			add("noise")
			add("vignette")
		case "vintage_film_projection":
			add("saturation")
			add("noise")
			add("vignette")
			add("chromatic_aberration")
		default:
			add(typ)
		}
	}
	capabilities := make([]string, 0, len(required))
	for capability := range required {
		capabilities = append(capabilities, capability)
	}
	sort.Strings(capabilities)
	return capabilities
}

// StartFinalJob creates the Master job and returns its durable handle without
// polling. The scripts runner checkpoints this receipt before it attaches.
//
// It never sends FINALIZE to an identity the Master reports as already leased
// or canceled: a leased job is handed back as ErrFinalJobPending so the next
// attempt ATTACHES to it, and a canceled one is handed back as a stale receipt
// so the next attempt prepares a fresh identity instead of replaying a dead id.
func (a *RemoteFinalJobAdapter) StartFinalJob(ctx context.Context, runID string, req scriptgen.GenerateRequest, result *scriptgen.GenerateResult) (scriptgen.RemoteFinalJobResult, error) {
	if a == nil || a.client == nil {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("remote final-job adapter is not configured")
	}
	if a.segments == nil {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("remote final-job non-stock segment certifier is not configured; refusing to send uncertified copy segments")
	}
	handoffStarted := time.Now()
	var resolveMS, prepareMS int64
	var payloadBuiltAt time.Time
	var prewarmRuntimeAssets []kerneljob.RuntimeAssetV1
	var prewarmManifestAccepted int64
	var pmanifest prewarmmanifest.Manifest
	tracer, _ := a.segments.(finalJobSegmentHandoffTracer)
	var handoffScope uint64
	handoffTiming := func() *scriptgen.RemoteFinalJobTiming {
		timing := &scriptgen.RemoteFinalJobTiming{
			HandoffMS:           time.Since(handoffStarted).Milliseconds(),
			HandoffResolveMS:    resolveMS,
			PrepareMS:           prepareMS,
			StockSizeCatalog:    a.stockSizeCatalog.Load(),
			StockSizeFallback:   a.stockSizeFallback.Load(),
			StockSizeDriveCalls: a.stockSizeDriveCalls.Load(),
		}
		if !payloadBuiltAt.IsZero() {
			// The payload build is a SUBSET of handoff_ms; measuring its end makes
			// the remainder attributable to FINALIZE instead of unknown.
			timing.PayloadMS = payloadBuiltAt.Sub(handoffStarted).Milliseconds()
		}
		if tracer != nil && handoffScope != 0 {
			if prep := tracer.Timing(handoffScope); prep.Segments > 0 || prep.Bytes > 0 {
				timing.SegmentPrep = &prep
			}
		}
		a.attachPrewarmMetrics(runID, prewarmRuntimeAssets, timing)
		timing.PrewarmManifestAssets = int64(len(pmanifest))
		timing.PrewarmManifestAccepted = prewarmManifestAccepted
		return timing
	}
	a.beginHandoffCache(runID)
	a.resolverNS.Store(0)
	a.resetStockSizeCounters()
	if tracer != nil {
		// The scope must be on the context BEFORE BuildFinalJobEnvelopeV1 asks
		// the preparer for fragments; otherwise the work is recorded under scope
		// 0 and no receipt can attribute it.
		ctx, handoffScope = tracer.BeginHandoff(ctx)
	}
	// Producer prepares only its own clip/overlay timeline fragments. Explicit
	// stock-pool slots bypass this path entirely and remain Master-owned.
	envelope, err := scriptgen.BuildFinalJobEnvelopeV1(ctx, runID, req, result, a, a.segments)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, err
	}
	prewarmRuntimeAssets = envelope.Finalize.RuntimeAssets
	publishingTargets, err := a.resolvePublishingTargets(ctx, req)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, err
	}
	if err := attachFinalJobDeliveryPlan(&envelope.Prepare, req, result, finalJobDriveDeliveryRequested(req), publishingTargets); err != nil {
		return scriptgen.RemoteFinalJobResult{}, err
	}
	if a.preflight != nil {
		if err := a.preflightFinalJob(ctx, envelope.Plan); err != nil {
			return scriptgen.RemoteFinalJobResult{}, err
		}
	}
	payloadBuiltAt = time.Now()
	if err := attachFinalJobDriveSourcesV1(&envelope.Finalize); err != nil {
		return scriptgen.RemoteFinalJobResult{}, err
	}
	// A reused fragment may be certified by content address while the
	// Objectstore sweeper has already removed the bytes. Probe every direct
	// source before FINALIZE so the Producer fails with the asset identity
	// instead of handing the Master a link that 404s.
	if err := scriptgen.VerifyFinalJobRuntimeAssetAvailability(ctx, envelope.Finalize.RuntimeAssets); err != nil {
		return scriptgen.RemoteFinalJobResult{}, err
	}
	for index, asset := range envelope.Finalize.RuntimeAssets {
		if strings.EqualFold(asset.Role, "stock") {
			continue
		}
		log.Printf("final_job producer asset index=%d id=%s sha256=%s kind=%s role=%s", index, asset.AssetID, asset.SHA256, asset.Kind, asset.Role)
	}
	resolveMS = a.resolverNS.Load() / int64(time.Millisecond)
	a.resolvedMu.Lock()
	uniqueResolved, dedupHits := len(a.resolved), a.hits
	a.resolvedMu.Unlock()
	log.Printf("final_job handoff resolve_ms=%d unique_resolved=%d dedup_hits=%d %s",
		resolveMS, uniqueResolved, dedupHits, a.stockSizeMetrics())
	workerID, err := finalJobWorkerPin()
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, err
	}
	if workerID != "" {
		envelope.Prepare.PlacementPinWorkerID = workerID
		log.Printf("final_job placement pin=%s", workerID)
	} else {
		log.Printf("final_job placement pin=<master> (VELOX_FINAL_JOB_WORKER_ID unset)")
	}
	pre, finalize, err := envelope.MasterPayloads()
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("serialize typed final-job envelope: %w", err)
	}
	keepFinalJobEnvelopes(runID, pre, finalize)

	// Selective prewarm manifest (ticket #134): extract only the finalized
	// scene fragments and push them to the pinned worker BEFORE PREPARE so
	// they warm the render cache while the transport serializes the payload.
	pmanifest = prewarmmanifest.Build(envelope.Finalize.RuntimeAssets, "")
	if len(pmanifest) > 0 {
		batches := pmanifest.ToPrewarmItems("req-"+strings.ReplaceAll(runID, "-", ""), workerID, 500)
		for bi, batch := range batches {
			items := make([]remotejob.AssetPrewarmItem, 0, len(batch))
			for _, m := range batch {
				driveID := strings.TrimSpace(m.DriveFileID)
				sourceURI := strings.TrimSpace(m.SourceURI)
				// One locator only: the Drive id is the stronger one, and the
				// Master rejects some signed objectstore source_uri values with
				// HTTP 400 source_uri_rejected (LF-02).
				if driveID != "" {
					sourceURI = ""
				}
				if driveID == "" && sourceURI == "" {
					continue
				}
				items = append(items, remotejob.AssetPrewarmItem{
					SHA256:       m.SHA256,
					SizeBytes:    m.SizeBytes,
					Kind:         m.Kind,
					MIMEType:     m.MIMEType,
					DriveFileID:  driveID,
					SourceURI:    sourceURI,
					CertifyVideo: m.CertifyVideo,
				})
			}
			if len(items) == 0 {
				continue
			}
			receipt, err := a.client.PrewarmAssets(ctx, remotejob.AssetPrewarmRequest{
				RequestID: fmt.Sprintf("%d-%s", bi+1, runID)[:128],
				WorkerID:  workerID,
				Assets:    items,
			})
			if err != nil {
				log.Printf("final_job prewarm batch %d/%d failed: %v", bi+1, len(batches), err)
			} else if receipt.OK {
				log.Printf("final_job prewarm_manifest_batch accepted=%d total=%d", receipt.QueuedAssets, len(items))
			}
		}
	}

	// final_job=true on the local script request triggers this Master handoff.
	// PREPARE carries the scene plan; FINALIZE attaches runtime assets and
	// overlays so the Master refreshes prefetch before the worker starts. The id
	// is kept between the two phases and through the wait, so a bounded wait that
	// expires still reports a handle the next attempt can resume from — the job
	// exists on the Master either way.
	prepareStarted := time.Now()
	prepared, err := a.client.PrepareJob(ctx, pre)
	prepareMS = time.Since(prepareStarted).Milliseconds()
	if err != nil {
		err = finalJobCapabilityError(err)
		if errors.Is(err, remotejob.ErrRemoteStaleJob) {
			return scriptgen.RemoteFinalJobResult{JobID: prepared.JobID, Status: staleReceiptStatus(prepared.Status), ReportOwner: scriptgen.FinalJobReportOwner, Timing: handoffTiming()},
				fmt.Errorf("remote preparation %s is stale and must be replaced: %w: %w", prepared.JobID, scriptgen.ErrFinalJobStaleReceipt, err)
		}
		return scriptgen.RemoteFinalJobResult{}, err
	}
	switch remotePrepareDispositionFor(prepared.Status) {
	case remotePrepareAttach:
		// The idempotent PREPARE replayed a job that is already leased and
		// running. Finalizing it is forbidden (and would fail with
		// job_already_leased); handing the handle back lets the next attempt
		// attach to the render that already exists.
		return scriptgen.RemoteFinalJobResult{JobID: prepared.JobID, Status: prepared.Status, ReportOwner: scriptgen.FinalJobReportOwner, Timing: handoffTiming()},
			fmt.Errorf("remote job %s is already leased and %s: %w", prepared.JobID, prepared.Status, scriptgen.ErrFinalJobPending)
	case remotePrepareSucceeded:
		// Replay of a finished job: never FINALIZE it again. Hand back the
		// canonical SUCCEEDED receipt so the next attempt archives/attaches
		// the completed render instead of asking for a second one.
		return scriptgen.RemoteFinalJobResult{JobID: prepared.JobID, Status: "SUCCEEDED", ReportOwner: scriptgen.FinalJobReportOwner, Timing: handoffTiming()},
			fmt.Errorf("remote job %s already succeeded (%s): %w", prepared.JobID, prepared.Status, scriptgen.ErrFinalJobPending)
	case remotePrepareTerminal:
		return scriptgen.RemoteFinalJobResult{JobID: prepared.JobID, Status: prepared.Status, ReportOwner: scriptgen.FinalJobReportOwner, Timing: handoffTiming()},
			fmt.Errorf("remote preparation %s is %s and must be replaced: %w", prepared.JobID, prepared.Status, scriptgen.ErrFinalJobStaleReceipt)
	}
	if err := a.client.Finalize(ctx, prepared.JobID, finalize); err != nil {
		err = finalJobCapabilityError(err)
		receipt := scriptgen.RemoteFinalJobResult{JobID: prepared.JobID, ReportOwner: scriptgen.FinalJobReportOwner, Timing: handoffTiming()}
		if errors.Is(err, remotejob.ErrRemoteStaleJob) {
			receipt.Status = staleReceiptStatus("")
			return receipt, fmt.Errorf("remote finalize of %s is stale and must be replaced: %w: %w", prepared.JobID, scriptgen.ErrFinalJobStaleReceipt, err)
		}
		return receipt, err
	}
	return scriptgen.RemoteFinalJobResult{JobID: prepared.JobID, Status: "RUNNING", ReportOwner: scriptgen.FinalJobReportOwner, Timing: handoffTiming()}, nil
}

// attachFinalJobDriveSourcesV1 applies the transport locator policy to typed
// immutable asset references before the single Master serialization adapter.
func attachFinalJobDriveSourcesV1(finalize *scriptgen.FinalJobFinalizeV1) error {
	if finalize == nil {
		return fmt.Errorf("remote final-job FINALIZE DTO is nil")
	}
	for i := range finalize.RuntimeAssets {
		asset := &finalize.RuntimeAssets[i]
		if !strings.EqualFold(strings.TrimSpace(asset.Kind), "video") || !strings.EqualFold(strings.TrimSpace(asset.Role), "stock") {
			continue
		}
		driveID := strings.TrimSpace(asset.DriveFileID)
		if driveID == "" {
			return fmt.Errorf("remote final-job stock source %q has no Drive identity", asset.AssetID)
		}
		asset.SourceURI = driveStockDownloadURL(driveID)
		asset.URL = "velox-drive://" + driveID
	}
	for i := range finalize.RuntimeAssets {
		asset := &finalize.RuntimeAssets[i]
		source := strings.TrimSpace(asset.SourceURI)
		if source == "" {
			source = strings.TrimSpace(asset.URL)
		}
		if !strings.HasPrefix(strings.ToLower(source), "https://") {
			return fmt.Errorf("final_job runtime asset %q has no HTTPS source_uri", asset.AssetID)
		}
		if strings.TrimSpace(asset.AssetID) == "" {
			return fmt.Errorf("final_job runtime asset %d has no immutable asset_id", i)
		}
		asset.SourceURI = source
		if strings.EqualFold(strings.TrimSpace(asset.Role), "stock") {
			if strings.TrimSpace(asset.DriveFileID) == "" {
				return fmt.Errorf("final_job stock runtime asset %q has no Drive identity", asset.AssetID)
			}
			asset.URL = "velox-drive://" + strings.TrimSpace(asset.DriveFileID)
		} else {
			// Master 51 resolves the worker-facing url field and falls back to
			// master_asset_bridge for velox-asset:// placeholders. Keep the
			// producer-authorized object-store locator in url and uri as well as
			// source_uri so deployed resolver variants can download prepared,
			// content-addressed fragments without the local asset bridge.
			asset.URL = source
			uri, err := json.Marshal(source)
			if err != nil {
				return fmt.Errorf("encode final-job asset URI %q: %w", asset.AssetID, err)
			}
			if asset.Additional == nil {
				asset.Additional = make(map[string]json.RawMessage)
			}
			asset.Additional["uri"] = uri
			asset.DriveFileID = ""
		}
	}
	return nil
}

// staleReceiptStatus projects a stale transport outcome onto the capability's
// terminal receipt vocabulary. A Master-reported terminal status is kept as-is
// (it archives the real outcome); any other stale cause — a lease conflict — is
// archived as REJECTED so the receipt is terminal and the next attempt rotates
// the idempotency key instead of replaying the dead identity.
func staleReceiptStatus(remoteStatus string) string {
	switch strings.ToUpper(strings.TrimSpace(remoteStatus)) {
	case "FAILED", "CANCELLED", "CANCELED", "REJECTED":
		return strings.ToUpper(strings.TrimSpace(remoteStatus))
	default:
		return "REJECTED"
	}
}

// remotePrepareDisposition is the single post-PREPARE decision shared by
// the direct and split adapters (SG-44). An idempotent PREPARE replay can
// report any lifecycle state of the job the previous attempt created;
// only a not-yet-finalized preparation may proceed to FINALIZE. In-flight
// jobs attach, succeeded jobs are verified/archived, and terminal jobs
// must be replaced — finalizing any of those would either fail on the
// Master or, worse, pay for a second render of the same plan.
type remotePrepareDisposition int

const (
	remotePrepareFinalize remotePrepareDisposition = iota
	remotePrepareAttach
	remotePrepareSucceeded
	remotePrepareTerminal
)

func remotePrepareDispositionFor(status string) remotePrepareDisposition {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "RUNNING", "QUEUED", "RENDERING":
		return remotePrepareAttach
	case "SUCCEEDED", "SUCCESS", "COMPLETED":
		return remotePrepareSucceeded
	case "FAILED", "CANCELLED", "CANCELED", "REJECTED", "STALE":
		return remotePrepareTerminal
	default:
		// PREPARED, PENDING, PREPARING, empty and unrecognized non-terminal
		// states of a fresh preparation: FINALIZE is the next step.
		return remotePrepareFinalize
	}
}

// remoteJobInFlight reports a Master status that means the job is already
// leased and progressing — a status that must be resumed, never re-finalized.
func remoteJobInFlight(status string) bool {
	return remotePrepareDispositionFor(status) == remotePrepareAttach
}

// AttachFinalJob waits on a job a previous attempt already submitted: the poll
// phase of the split, with no PREPARE and no FINALIZE, so resuming cannot ask
// the Master for a second render.
func (a *RemoteFinalJobAdapter) AttachFinalJob(ctx context.Context, jobID string, waitToCompletion bool) (scriptgen.RemoteFinalJobResult, error) {
	// No request means the historical contract (`required`): the wait covers
	// the Master's upload and the composite is materialized locally.
	return a.AttachFinalJobForDelivery(ctx, jobID, waitToCompletion, scriptgen.GenerateRequest{})
}

// RestartDeliveryBySHA re-attaches an EXISTING terminal final job to finish a
// blocked delivery. It deliberately never calls StartFinalJob/PREPARE/FINALIZE:
// the artifact identity is the authorization to resume, and a BLOCKED_AUTH
// must not pay for a second render. The SHA guard stops an operator from
// attaching a fresh render to the wrong delivery receipt.
func (a *RemoteFinalJobAdapter) RestartDeliveryBySHA(ctx context.Context, jobID, expectedSHA string, req scriptgen.GenerateRequest) (scriptgen.RemoteFinalJobResult, error) {
	if a == nil || a.client == nil {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("remote final-job adapter is not configured")
	}
	id := strings.TrimSpace(jobID)
	want := strings.ToLower(strings.TrimSpace(expectedSHA))
	if id == "" || want == "" {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("delivery restart requires a job id and an expected SHA-256")
	}
	current, pollErr := a.client.Poll(ctx, id)
	if strings.EqualFold(strings.TrimSpace(current.SHA256), want) {
		// A terminal remote failure still returns a useful receipt. Only a
		// transport-level miss with no artifact identity blocks the restart.
		pollErr = nil
	}
	if pollErr != nil {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("verify final-job artifact before delivery restart: %w", pollErr)
	}
	if !strings.EqualFold(strings.TrimSpace(current.SHA256), want) {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf(
			"delivery restart refused: job %s artifact SHA %q does not match expected %q", id, current.SHA256, want)
	}
	return a.AttachFinalJobForDelivery(ctx, id, true, req)
}

// AttachFinalJobForDelivery is the resuming half of the delivery contract: a
// run restarted mid-render must reach the same decision as the attempt that
// submitted the job. Under `optional` the resume neither waits for the Master's
// upload nor downloads the composite, exactly like the submitting attempt.
func (a *RemoteFinalJobAdapter) AttachFinalJobForDelivery(ctx context.Context, jobID string, waitToCompletion bool, req scriptgen.GenerateRequest) (scriptgen.RemoteFinalJobResult, error) {
	if a == nil || a.client == nil {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("remote final-job adapter is not configured")
	}
	id := strings.TrimSpace(jobID)
	if id == "" {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("remote final-job attach requires a job id")
	}
	// waitToCompletion is the capability's decision ("the wait was already
	// handed back once; run it to completion now"); the DURATION stays here,
	// where deployment config lives. Budget 0 means the client's full poll
	// timeout, i.e. exactly the pre-split blocking contract.
	budget := a.attachBudget
	if waitToCompletion {
		budget = 0
	}
	// The attach is the poll phase: while it runs, this run can make no
	// progress on anything else. Record it as a child-dependency wait on the
	// render-queue component (the same component the artifact download uses),
	// so the interval stops landing in the run's unattributed bucket. The
	// download that follows is a separate operation and is not double-counted.
	attachStarted := time.Now()
	remote, err := a.attachFinalJob(ctx, id, budget, req)
	recordRemoteFinalJobWait(ctx, attachStarted)
	switch strings.ToUpper(strings.TrimSpace(remote.Status)) {
	case "SUCCEEDED", "FAILED", "CANCELLED", "CANCELED", "STALE":
		a.releaseFinalJobSplitHandoff(id)
	}
	receipt, downloadErr := a.materializeFinalReceipt(ctx, req, finalJobResult(id, remote))
	if downloadErr != nil {
		return receipt, errors.Join(finalJobWaitError(err), downloadErr)
	}
	if receipt.RecoveredFrom != "" {
		// The attach found a FAILED job whose artifact verified: adopt it
		// instead of failing a run whose render already exists.
		return receipt, nil
	}
	return receipt, finalJobWaitError(err)
}

// recordRemoteFinalJobWait closes the poll interval opened before Attach. A
// pending attach that consumed its whole budget is exactly the blocked period
// the run report must show; a no-op when the run has no observability binding.
func recordRemoteFinalJobWait(ctx context.Context, started time.Time) {
	finished := time.Now()
	// A non-blocking attach (waitToCompletion=false) returns immediately and
	// is not a wait: recording it would flood the report with zero intervals.
	if finished.Sub(started) < time.Millisecond {
		return
	}
	kernobs.RecordWait(ctx, kernobs.WaitInfo{
		Kind:       kernobs.WaitChildDependency,
		Component:  kernobs.ComponentRenderQueue,
		StartedAt:  started,
		FinishedAt: finished,
	})
}

// FinalJobStatus reads the Master state without waiting: the local-cancel
// reconciler needs one answer, not another attach budget. A pending job is
// projected onto ErrFinalJobPending so the caller can tell "still working"
// from "terminal failure" without importing the transport package.
func (a *RemoteFinalJobAdapter) FinalJobStatus(ctx context.Context, jobID string) (scriptgen.RemoteFinalJobResult, error) {
	if a == nil || a.client == nil {
		return scriptgen.RemoteFinalJobResult{JobID: strings.TrimSpace(jobID)}, fmt.Errorf("remote final-job adapter is not configured")
	}
	id := strings.TrimSpace(jobID)
	remote, err := a.client.Poll(ctx, id)
	if errors.Is(err, remotejob.ErrRemotePending) {
		err = fmt.Errorf("%w: %s", scriptgen.ErrFinalJobPending, remote.Status)
	}
	return finalJobResult(id, remote), err
}

// CancelFinalJob stops a job the local run will no longer adopt. A 409 is not
// a failure: it means the Master finished first, which is exactly the race the
// reconciler resolves by re-reading the status.
func (a *RemoteFinalJobAdapter) CancelFinalJob(ctx context.Context, jobID string) error {
	if a == nil || a.client == nil {
		return fmt.Errorf("remote final-job adapter is not configured")
	}
	err := a.client.Cancel(ctx, jobID)
	if errors.Is(err, remotejob.ErrJobNotCancellable) {
		return fmt.Errorf("%w: %v", scriptgen.ErrFinalJobCancelRejected, err)
	}
	return err
}

// finalJobTiming projects the transport's Master-clock timing onto the durable
// receipt. A wait with no reported boundaries yields nil so an unmeasured
// receipt never claims zero queue/execution time; the poll count alone is still
// useful while a job is pending, so it is kept when there was at least one poll.
func finalJobTiming(timing remotejob.Timing) *scriptgen.RemoteFinalJobTiming {
	worker := finalJobWorkerTiming(timing.Worker)
	if worker == nil && timing.CreatedAt.IsZero() && timing.StartedAt.IsZero() && timing.CompletedAt.IsZero() &&
		timing.QueueWait == 0 && timing.Execution == 0 && timing.Wait == 0 && timing.Polls == 0 {
		return nil
	}
	projected := &scriptgen.RemoteFinalJobTiming{
		QueueMS:     timing.QueueWait.Milliseconds(),
		ExecutionMS: timing.Execution.Milliseconds(),
		WaitMS:      timing.Wait.Milliseconds(),
		PollLagMS:   timing.PollLag.Milliseconds(),
		Polls:       timing.Polls,
		Worker:      worker,
	}
	if !timing.CreatedAt.IsZero() {
		projected.MasterCreatedAt = timing.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	if !timing.StartedAt.IsZero() {
		projected.MasterStartedAt = timing.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	if !timing.CompletedAt.IsZero() {
		projected.MasterCompletedAt = timing.CompletedAt.UTC().Format(time.RFC3339Nano)
	}
	return projected
}

// finalJobWorkerTiming projects the worker's own phase report. nil means the
// Master relayed no worker block, which must stay distinguishable from a worker
// that reported zeroes (a render with no download, e.g. a cached source).
func finalJobWorkerTiming(worker remotejob.WorkerTiming) *scriptgen.RemoteFinalJobWorkerTiming {
	if worker.LeasedAt.IsZero() && worker.StartedAt.IsZero() && worker.FinishedAt.IsZero() &&
		!worker.DownloadReported && !worker.DecodeReported && !worker.ComposeReported && !worker.EncodeReported &&
		!worker.MuxReported && !worker.UploadReported && !worker.FramesReported && !worker.EncodeFPSReported {
		return nil
	}
	projected := &scriptgen.RemoteFinalJobWorkerTiming{
		DownloadMS: optionalInt64(worker.Download.Milliseconds(), worker.DownloadReported),
		DecodeMS:   optionalInt64(worker.Decode.Milliseconds(), worker.DecodeReported),
		ComposeMS:  optionalInt64(worker.Compose.Milliseconds(), worker.ComposeReported),
		EncodeMS:   optionalInt64(worker.Encode.Milliseconds(), worker.EncodeReported),
		MuxMS:      optionalInt64(worker.Mux.Milliseconds(), worker.MuxReported),
		UploadMS:   optionalInt64(worker.Upload.Milliseconds(), worker.UploadReported),
		Frames:     optionalInt64(worker.Frames, worker.FramesReported),
		EncodeFPS:  optionalFloat64(worker.EncodeFPS, worker.EncodeFPSReported),
	}
	if !worker.LeasedAt.IsZero() {
		projected.LeasedAt = worker.LeasedAt.UTC().Format(time.RFC3339Nano)
	}
	if !worker.StartedAt.IsZero() {
		projected.StartedAt = worker.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	if !worker.FinishedAt.IsZero() {
		projected.FinishedAt = worker.FinishedAt.UTC().Format(time.RFC3339Nano)
	}
	return projected
}

func optionalInt64(value int64, reported bool) *int64 {
	if !reported {
		return nil
	}
	return &value
}

func optionalFloat64(value float64, reported bool) *float64 {
	if !reported {
		return nil
	}
	return &value
}

// mergeFinalJobTiming adds the phases only one side observed: the handoff is
// measured locally, the queue/execution/poll phases come from the attach. The
// capability owns the merge (see RemoteFinalJobTiming.Merge) so the runner's
// resume path cannot drop the handoff.
func mergeFinalJobTiming(base, extra *scriptgen.RemoteFinalJobTiming) *scriptgen.RemoteFinalJobTiming {
	return base.Merge(extra)
}

// finalJobCapabilityError maps the transport's deterministic 422 capability
// verdict onto the capability-owned sentinel. It is used on the PREPARE and
// FINALIZE paths, where the wait mapper is not on the call stack.
func finalJobCapabilityError(err error) error {
	if errors.Is(err, remotejob.ErrRemoteCapabilityUnavailable) {
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobCapabilityMissing, err)
	}
	return err
}

// finalJobWaitError maps the transport's "not terminal yet" sentinel onto the
// capability-owned one, so the runner branches on a typed error it owns without
// importing the transport package. Both sentinels stay in the chain (`%w`
// twice): the capability matches the one it owns, the wiring keeps the
// transport's for logs. A terminal Master failure or a transport fault passes
// through unchanged.
func finalJobWaitError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, remotejob.ErrRemoteCapabilityUnavailable) {
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobCapabilityMissing, err)
	}
	if errors.Is(err, remotejob.ErrRemoteInvalidPlan) {
		// A rejected plan is not a stale identity: report it as its own terminal
		// class so the run fails on the plan instead of rotating the attempt.
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobInvalidPlan, err)
	}
	if errors.Is(err, remotejob.ErrRemoteJobCancelled) {
		// A cancelled FINALIZE is the owner's terminal verdict. Unlike a
		// cancelled PREPARE (stale receipt, fresh identity allowed), replaying
		// the same durable run must never start a new preparation. Both
		// sentinels stay in the chain so the structured Master fields survive.
		return fmt.Errorf("%w: %w", scriptgen.ErrRemoteJobCancelled, err)
	}
	if errors.Is(err, remotejob.ErrRemoteStaleJob) {
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobStaleReceipt, err)
	}
	if errors.Is(err, remotejob.ErrRemotePending) {
		return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobPending, err)
	}
	return err
}

// keepFinalJobEnvelopes writes the exact prepare/finalize envelopes to
// VELOX_FINAL_JOB_DUMP_DIR when it is set. A copy-only rejection from the
// worker names a cache path on a machine this Producer cannot read, so the only
// way to answer "which segment was that" is the plan that produced it. Off by
// default: the envelopes carry script text and asset locators.
func keepFinalJobEnvelope(runID, phase string, body map[string]any) {
	dir := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_DUMP_DIR"))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("final_job envelope dump dir %s: %v", dir, err)
		return
	}
	raw, err := json.MarshalIndent(body, "", "  ")
	if err != nil {
		log.Printf("final_job envelope dump %s: %v", phase, err)
		return
	}
	key, _ := body["idempotency_key"].(string)
	key = strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(strings.TrimSpace(key))
	if key == "" {
		key = "unknown-key"
	}
	path := filepath.Join(dir, runID+"-"+phase+"-"+key+".json")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if !errors.Is(err, os.ErrExist) {
			log.Printf("final_job envelope dump %s: %v", path, err)
		}
		return
	}
	if _, err := file.Write(raw); err != nil {
		log.Printf("final_job envelope dump %s: %v", path, err)
	}
	if err := file.Close(); err != nil {
		log.Printf("final_job envelope dump %s: %v", path, err)
	}
}

// keepFinalJobEnvelopes is retained for the serial handoff, which records its
// two payloads as one observation. Split PREPARE/FINALIZE uses the phase-local
// append-only writer above so a later phase never rewrites PREPARE evidence.
func keepFinalJobEnvelopes(runID string, prepare, finalize map[string]any) {
	dir := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_DUMP_DIR"))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("final_job envelope dump dir %s: %v", dir, err)
		return
	}
	for name, body := range map[string]map[string]any{"prepare": prepare, "finalize": finalize} {
		raw, err := json.MarshalIndent(body, "", "  ")
		if err != nil {
			log.Printf("final_job envelope dump %s: %v", name, err)
			continue
		}
		path := filepath.Join(dir, runID+"-"+name+".json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			log.Printf("final_job envelope dump %s: %v", path, err)
		}
	}
}
