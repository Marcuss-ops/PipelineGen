package script

// remote_final_job_split.go owns the adapter half of the split handoff:
// an early base PREPARE that can run during the local overlay render, and the
// late FINALIZE that adds the certified overlay projection. The serial
// PREPARE→FINALIZE path in remote_final_job.go is untouched.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/app/knobs"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

// finalJobSplitPrepareEnabled is the deployment gate. The split is opt-in
// until a Master advertising FinalJobOverlayProjectionCapability is deployed:
// sending a base-only PREPARE to a serial-only Master would leave it waiting
// for overlay windows that can never arrive in FINALIZE.
func finalJobSplitPrepareEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_SPLIT_PREPARE"))) {
	case "enabled", "on", "true", "1":
		return true
	default:
		return false
	}
}

// FinalJobSplitEnabled reports whether this adapter can defer overlays. The
// runner type-asserts the interface before starting the early PREPARE.
func (a *RemoteFinalJobAdapter) FinalJobSplitEnabled() bool {
	return a != nil && a.client != nil && a.segments != nil && finalJobSplitPrepareEnabled()
}

// PrepareFinalJobSource builds the base plan and sends PREPARE. It deliberately
// never waits for the overlay render: the caller starts it while the render is
// in flight and joins it at the render boundary.
func (a *RemoteFinalJobAdapter) PrepareFinalJobSource(ctx context.Context, runID string, req scriptgen.GenerateRequest, result *scriptgen.GenerateResult) (scriptgen.RemoteFinalJobResult, error) {
	if a == nil || a.client == nil {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(fmt.Errorf("remote final-job adapter is not configured"))
	}
	if a.segments == nil {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(fmt.Errorf("remote final-job split requires the non-stock segment certifier"))
	}
	if !a.FinalJobSplitEnabled() {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(fmt.Errorf("remote final-job split is disabled"))
	}
	if err := a.client.CheckCapabilities(ctx, scriptgen.FinalJobOverlayProjectionCapability); err != nil {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(fmt.Errorf("remote final-job split requires capability %q: %w", scriptgen.FinalJobOverlayProjectionCapability, err))
	}
	started := time.Now()
	a.beginHandoffCache(runID)
	a.resolverNS.Store(0)
	a.resetStockSizeCounters()
	tracer, _ := a.segments.(finalJobSegmentHandoffTracer)
	var scope uint64
	if tracer != nil {
		// The scope must exist before the builder asks the preparer for base
		// fragments, exactly like the serial StartFinalJob path.
		ctx, scope = tracer.BeginHandoff(ctx)
	}
	handoff, err := scriptgen.BuildFinalJobSourceHandoff(ctx, runID, req, result, a, a.segments)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(err)
	}
	plan, err := finalJobSplitPlan(handoff)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(err)
	}
	if a.preflight != nil {
		if err := a.preflightFinalJob(ctx, plan); err != nil {
			return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(err)
		}
	}
	payloadBuiltAt := time.Now()
	workerID, err := finalJobWorkerPin()
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(err)
	}
	if workerID != "" {
		handoff.Prepare.PlacementPinWorkerID = workerID
	}
	envelope, err := scriptgen.BuildFinalJobSplitEnvelopeV1(runID, handoff, handoff.Finalize, plan)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(err)
	}
	// The optimized path must carry the SAME delivery intent as the serial one:
	// a target resolved here is exactly what a blocking handoff would send.
	publishingTargets, err := a.resolvePublishingTargets(ctx, req)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, err
	}
	if err := attachFinalJobDeliveryPlan(&envelope.Prepare, req, result, finalJobDriveDeliveryRequested(req), publishingTargets); err != nil {
		return scriptgen.RemoteFinalJobResult{}, err
	}
	pre, err := envelope.MasterPreparePayload()
	if err != nil {
		return scriptgen.RemoteFinalJobResult{}, splitPrepareNotSent(fmt.Errorf("serialize split final-job envelope: %w", err))
	}
	keepFinalJobEnvelope(runID, "prepare", pre)

	prepareStarted := time.Now()
	prepared, err := a.client.PrepareJob(ctx, pre)
	prepareMS := time.Since(prepareStarted).Milliseconds()
	timing := &scriptgen.RemoteFinalJobTiming{
		HandoffMS:           time.Since(started).Milliseconds(),
		HandoffResolveMS:    a.resolverNS.Load() / int64(time.Millisecond),
		PayloadMS:           payloadBuiltAt.Sub(started).Milliseconds(),
		PrepareMS:           prepareMS,
		SplitPrepareMS:      time.Since(started).Milliseconds(),
		StockSizeCatalog:    a.stockSizeCatalog.Load(),
		StockSizeFallback:   a.stockSizeFallback.Load(),
		StockSizeDriveCalls: a.stockSizeDriveCalls.Load(),
	}
	a.attachPrewarmMetrics(runID, handoff.Finalize.RuntimeAssets, timing)
	if tracer != nil && scope != 0 {
		if prep := tracer.Timing(scope); prep.Segments > 0 || prep.Bytes > 0 {
			timing.SegmentPrep = &prep
		}
	}
	if err != nil {
		err = finalJobCapabilityError(err)
		receipt := scriptgen.RemoteFinalJobResult{JobID: prepared.JobID, ReportOwner: scriptgen.FinalJobReportOwner, Split: true, Timing: timing}
		if prepared.JobID != "" {
			receipt.Status = staleReceiptStatus(prepared.Status)
		}
		if errors.Is(err, remotejob.ErrRemoteStaleJob) {
			return receipt, fmt.Errorf("remote split preparation %s is stale and must be replaced: %w: %w", prepared.JobID, scriptgen.ErrFinalJobStaleReceipt, err)
		}
		return receipt, err
	}
	status := "PREPARED"
	switch remotePrepareDispositionFor(prepared.Status) {
	case remotePrepareAttach:
		// An idempotent replay of a job that a previous attempt already
		// finalized returns RUNNING: the next step is ATTACH, not FINALIZE.
		status = prepared.Status
	case remotePrepareSucceeded:
		// Replay of a finished job: report SUCCEEDED and store no handoff,
		// so the caller archives the completed render instead of sending a
		// FINALIZE the Master must refuse (or a second render it must pay for).
		status = "SUCCEEDED"
	case remotePrepareTerminal:
		return scriptgen.RemoteFinalJobResult{JobID: prepared.JobID, Status: prepared.Status, ReportOwner: scriptgen.FinalJobReportOwner, Split: true, Timing: timing},
			fmt.Errorf("remote split preparation %s is %s and must be replaced: %w", prepared.JobID, prepared.Status, scriptgen.ErrFinalJobStaleReceipt)
	default:
		a.storeFinalJobSplitHandoff(prepared.JobID, handoff)
	}
	attempt := 1
	if result != nil && result.RemoteFinalJob != nil && result.RemoteFinalJob.Attempt > 0 {
		attempt = result.RemoteFinalJob.Attempt
	}
	return scriptgen.RemoteFinalJobResult{
		JobID: prepared.JobID, Status: status, Attempt: attempt,
		ReportOwner: scriptgen.FinalJobReportOwner, Split: true, Timing: timing,
	}, nil
}

// FinalizeFinalJobSource attaches the certified overlay projection to the base
// job. It never PREPAREs: the job identity already exists and a second PREPARE
// would ask the Master for a second render.
func (a *RemoteFinalJobAdapter) FinalizeFinalJobSource(ctx context.Context, jobID, runID string, req scriptgen.GenerateRequest, result *scriptgen.GenerateResult) (scriptgen.RemoteFinalJobResult, error) {
	if a == nil || a.client == nil {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("remote final-job adapter is not configured")
	}
	id := strings.TrimSpace(jobID)
	if id == "" {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("remote split FINALIZE requires a job id")
	}
	started := time.Now()
	handoff, ok := a.finalJobSplitHandoff(id)
	if !ok {
		// The cache is process-local. A resumed process rebuilds the same
		// deterministic base handoff from the durable result; the base plan
		// digest is part of the FINALIZE identity, so it must match exactly.
		var err error
		handoff, err = scriptgen.BuildFinalJobSourceHandoff(ctx, runID, req, result, a, a.segments)
		if err != nil {
			return scriptgen.RemoteFinalJobResult{JobID: id, Status: "PREPARED", ReportOwner: scriptgen.FinalJobReportOwner, Split: true},
				fmt.Errorf("rebuild split final-job base handoff: %w", err)
		}
	}
	finalize, err := scriptgen.BuildFinalJobOverlayFinalize(ctx, runID, req, result, handoff)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{JobID: id, Status: "PREPARED", ReportOwner: scriptgen.FinalJobReportOwner, Split: true}, err
	}
	plan, err := finalJobSplitPlan(handoff)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{JobID: id, Status: "PREPARED", ReportOwner: scriptgen.FinalJobReportOwner, Split: true}, err
	}
	payloadBuiltAt := time.Now()
	envelope, err := scriptgen.BuildFinalJobSplitEnvelopeV1(runID, handoff, finalize, plan)
	if err != nil {
		return scriptgen.RemoteFinalJobResult{JobID: id, Status: "PREPARED", ReportOwner: scriptgen.FinalJobReportOwner, Split: true}, err
	}
	finalizeMap, err := envelope.MasterFinalizePayload()
	if err != nil {
		return scriptgen.RemoteFinalJobResult{JobID: id, Status: "PREPARED", ReportOwner: scriptgen.FinalJobReportOwner, Split: true}, fmt.Errorf("serialize split FINALIZE: %w", err)
	}
	keepFinalJobEnvelope(runID, "finalize", finalizeMap)
	finalizeStarted := time.Now()
	err = a.client.Finalize(ctx, id, finalizeMap)
	timing := &scriptgen.RemoteFinalJobTiming{
		FinalizeMS:        time.Since(finalizeStarted).Milliseconds(),
		FinalizePayloadMS: payloadBuiltAt.Sub(started).Milliseconds(),
	}
	if err != nil {
		err = finalJobCapabilityError(err)
		receipt := scriptgen.RemoteFinalJobResult{JobID: id, Status: "PREPARED", ReportOwner: scriptgen.FinalJobReportOwner, Split: true, Timing: timing}
		if errors.Is(err, remotejob.ErrRemoteStaleJob) {
			return receipt, fmt.Errorf("remote split finalize of %s is stale and must be replaced: %w: %w", id, scriptgen.ErrFinalJobStaleReceipt, err)
		}
		return receipt, err
	}
	a.releaseFinalJobSplitHandoff(id)
	return scriptgen.RemoteFinalJobResult{JobID: id, Status: "RUNNING", ReportOwner: scriptgen.FinalJobReportOwner, Split: true, Timing: timing}, nil
}

// splitPrepareNotSent tags a failure that happened before PrepareJob could
// cross the transport boundary. Only these may discard the split intent; an
// untagged PrepareJob failure is ambiguous and must be replayed with the same
// base plan/key on the next attempt.
func splitPrepareNotSent(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", scriptgen.ErrFinalJobSplitPrepareNotSent, err)
}

func finalJobSplitPlan(handoff scriptgen.FinalJobSourceHandoff) (scriptgen.FinalJobCompiledPlanV2, error) {
	if strings.TrimSpace(handoff.Prepare.CompiledRenderPlanJSON) == "" {
		return scriptgen.FinalJobCompiledPlanV2{}, fmt.Errorf("split final-job PREPARE has no compiled plan")
	}
	var plan scriptgen.FinalJobCompiledPlanV2
	decoder := json.NewDecoder(strings.NewReader(handoff.Prepare.CompiledRenderPlanJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		return scriptgen.FinalJobCompiledPlanV2{}, fmt.Errorf("decode split final-job compiled plan: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return scriptgen.FinalJobCompiledPlanV2{}, fmt.Errorf("decode split final-job compiled plan: trailing JSON data")
	}
	return plan, nil
}

func (a *RemoteFinalJobAdapter) storeFinalJobSplitHandoff(jobID string, handoff scriptgen.FinalJobSourceHandoff) {
	id := strings.TrimSpace(jobID)
	if a == nil || id == "" {
		return
	}
	encoded, err := json.Marshal(handoff)
	if err != nil || len(encoded) > 32<<20 {
		return
	}
	a.splitMu.Lock()
	if a.splitHandoffs == nil {
		a.splitHandoffs = make(map[string]finalJobSplitCache)
	}
	if previous, ok := a.splitHandoffs[id]; ok {
		a.splitCacheBytes -= previous.bytes
	}
	a.splitHandoffs[id] = finalJobSplitCache{handoff: handoff, bytes: int64(len(encoded)), created: time.Now()}
	a.splitCacheBytes += int64(len(encoded))
	for len(a.splitHandoffs) > 32 || a.splitCacheBytes > 128<<20 {
		oldestID := ""
		var oldest time.Time
		for candidateID, candidate := range a.splitHandoffs {
			if oldestID == "" || candidate.created.Before(oldest) {
				oldestID, oldest = candidateID, candidate.created
			}
		}
		if oldestID == "" {
			break
		}
		a.splitCacheBytes -= a.splitHandoffs[oldestID].bytes
		delete(a.splitHandoffs, oldestID)
		a.splitCacheEvictions++
	}
	a.logSplitHandoffCacheStatsLocked("store")
	a.splitMu.Unlock()
}

func (a *RemoteFinalJobAdapter) finalJobSplitHandoff(jobID string) (scriptgen.FinalJobSourceHandoff, bool) {
	if a == nil {
		return scriptgen.FinalJobSourceHandoff{}, false
	}
	a.splitMu.Lock()
	id := strings.TrimSpace(jobID)
	entry, ok := a.splitHandoffs[id]
	if ok && time.Since(entry.created) > 2*time.Hour {
		a.splitCacheBytes -= entry.bytes
		delete(a.splitHandoffs, id)
		ok = false
	}
	if ok {
		a.splitCacheHits++
	} else {
		a.splitCacheMisses++
	}
	a.logSplitHandoffCacheStatsLocked("lookup")
	a.splitMu.Unlock()
	return entry.handoff, ok
}

func (a *RemoteFinalJobAdapter) releaseFinalJobSplitHandoff(jobID string) {
	if a == nil {
		return
	}
	a.splitMu.Lock()
	defer a.splitMu.Unlock()
	id := strings.TrimSpace(jobID)
	if entry, ok := a.splitHandoffs[id]; ok {
		a.splitCacheBytes -= entry.bytes
		delete(a.splitHandoffs, id)
		a.splitCacheReleases++
	}
	a.logSplitHandoffCacheStatsLocked("release")
}

// logSplitHandoffCacheStatsLocked reports bounded, low-cardinality cache
// health without attaching job identifiers to a metric-like log line.
func (a *RemoteFinalJobAdapter) logSplitHandoffCacheStatsLocked(action string) {
	log.Printf("final_job split handoff cache action=%s entries=%d bytes=%d hits=%d misses=%d evictions=%d releases=%d",
		action, len(a.splitHandoffs), a.splitCacheBytes, a.splitCacheHits,
		a.splitCacheMisses, a.splitCacheEvictions, a.splitCacheReleases)
}
