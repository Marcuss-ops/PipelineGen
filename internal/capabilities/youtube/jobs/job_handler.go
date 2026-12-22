package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	jobtools "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"

	"go.uber.org/zap"
)

// YouTubeExtractor is the bounded interface this handler needs from the
// usecase layer. The concrete usecase.Service satisfies it. Using this
// interface instead of importing youtube/usecase (which would create a
// cycle because usecase/orchestrator.go imports this jobs package).
type YouTubeExtractor interface {
	Extract(ctx context.Context, req *youtubetypes.ExtractRequest) (*youtubetypes.ExtractResponse, error)
}

// DeliveryAwaiter is the optional job-level barrier. The production YouTube
// service implements it against the PostgreSQL media SSOT; test extractors
// may omit it and keep the historical success contract (ticket 21).
type DeliveryAwaiter interface {
	AwaitDelivery(ctx context.Context, assetIDs []string, driveRequired bool, timeout time.Duration) (*youtubetypes.DeliverySummary, error)
}

// DeferredDeliveryReporter is the optional capability probe for the deferred
// Drive delivery mode (jobs.youtube_clip_delivery_mode=deferred). When the
// extractor reports deferred delivery, the job handler must NOT hold the
// extraction worker slot on the delivery barrier: it takes one non-blocking
// snapshot and hands the attempt back as a job deferral while the durable
// outbox finishes the upload (ticket #135).
type DeferredDeliveryReporter interface {
	DeferredDriveDelivery() bool
}

// deferredDeliveryWaitTimeout makes AwaitDelivery return after ONE snapshot
// instead of polling. The loop treats timeout <= 0 as "no wait".
const deferredDeliveryWaitTimeout = time.Duration(0)

// JobHandler wraps the usecase.Service to satisfy the job-system
// handler signature (func(ctx, *job.Job, *JobTools) (map[string]any, error)).
// Uses the local YouTubeExtractor interface instead of importing
// youtube/usecase, breaking the usecase↔jobs import cycle.
type JobHandler struct {
	svc            YouTubeExtractor
	log            *zap.Logger
	checkpoints    ExtractionCheckpointStore
	certifications CertificationReader
}

// NewJobHandler constructs a job-system handler for youtube_clip.extract jobs.
// The checkpoint store is optional to keep legacy unit fixtures unchanged;
// production composition wires the SQLite jobs-plane store so a wake-up after
// job_deferred resumes from EXTRACTION_COMPLETED instead of re-extracting.
func NewJobHandler(svc YouTubeExtractor, log *zap.Logger, stores ...ExtractionCheckpointStore) *JobHandler {
	var store ExtractionCheckpointStore
	if len(stores) > 0 {
		store = stores[0]
	}
	return &JobHandler{svc: svc, log: log, checkpoints: store}
}

// SetCertificationReader wires the catalog reader used by the terminal
// verification barrier. Nil keeps legacy unit fixtures unchanged.
func (h *JobHandler) SetCertificationReader(reader CertificationReader) {
	if h != nil {
		h.certifications = reader
	}
}

// HandleJob processes a youtube_clip.extract job.
//
// Commit C (PR-C-YouTube-Cutover, June 2026): the previous implementation
// returned `result, nil` whenever the extractor returned without a Go error,
// even when `resp.OK==false && resp.Error!=""`. This produced the silent
// broker-success-on-all-failed bug (P2 #19, P0 #4 in the cutover
// roadmap). The new path runs every response through
// ClassifyExtractionResult and returns:
//   - nil          → full success (resp.Stats.Failed == 0 && Processed > 0);
//   - err          → partial_success (typed *PartialSuccessError caught via
//     errors.As, then re-surfaced as a RETRYABLE error together with the
//     aggregate result map) AND terminal / retryable classification surfaced
//     to the broker so its retry/timeout policy can react.
//
// Sept 2026: partial_success no longer returns (result, nil). Returning nil
// made the broker mark the job SUCCEEDED and the failed segments were never
// re-driven; the typed retryable error keeps the job retryable while the
// result map still carries partial_success/processed/failed for diagnostics.
func (h *JobHandler) HandleJob(ctx context.Context, job *kerneljob.Job, tools *jobtools.JobTools) (map[string]any, error) {
	h.log.Info("handling youtube_clip.extract job",
		zap.String("job_id", job.ID),
	)

	var req youtubetypes.ExtractRequest
	if len(job.Payload) > 0 {
		// Queued payloads predate the strict decode and may still carry the
		// fields removed on 2026-12-10. Strip the tolerated ones (the DTO's
		// owner names them) so a historical job keeps running, then let the
		// strict decode reject anything the server truly does not know.
		payload, stripErr := youtubetypes.StripToleratedExtractFields(job.Payload)
		if stripErr != nil {
			return nil, fmt.Errorf("failed to unmarshal payload: %w", stripErr)
		}
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
		}
	}
	// The HTTP handler validates the treatment, but a job submitted straight
	// to the jobs API never passes through it. Validate again here so a bad
	// value fails before any download instead of failing the render after it
	// (ticket rossella-izzo-clips-20261212/04). The executor rejects the same
	// bounds, so this is the cheap half of a fail-closed pair.
	if err := req.Copyright.Validate(); err != nil {
		return nil, fmt.Errorf("invalid job payload: %w", err)
	}
	identity := extractionIdentity(job.Payload)

	h.log.Info("YouTube extract job payload parsed",
		zap.String("job_id", job.ID),
		zap.String("url", req.URL),
		zap.Int("segments_provided", len(req.Segments)),
		zap.String("group", func() string {
			if req.Destination != nil {
				return req.Destination.Group
			}
			return ""
		}()),
	)

	if tools.Progress != nil {
		tools.Progress(5, "Job started, preparing extraction")
		// The extraction reports its own counters; map them onto this job's
		// single percentage. Staging is the download phase (5→25), the cut
		// fan-out the rest (25→95), 100 is the terminal write below. Without
		// this the job stayed at 5% for an entire 17-minute extraction.
		ctx = youtubetypes.WithProgressReporter(ctx, func(stage string, completed, total int) {
			if total <= 0 {
				return
			}
			if completed > total {
				completed = total
			}
			switch stage {
			case youtubetypes.ProgressStageStaging:
				tools.Progress(5+20*completed/total, fmt.Sprintf("Downloading source sections: %d/%d blocks", completed, total))
			case youtubetypes.ProgressStageCut:
				tools.Progress(25+70*completed/total, fmt.Sprintf("Extracting clips: %d/%d segments done", completed, total))
			}
		})
	}

	resp, resumedCheckpoint, err := h.extractOrResume(ctx, job, &req, identity)
	if err != nil {
		return nil, err
	}

	// Commit C — classify every response. Removes the silent-success hole.
	classifyErr := ClassifyExtractionResult(resp)
	if classifyErr != nil {
		var partial *PartialSuccessError
		if errors.As(classifyErr, &partial) {
			// Partial success is surfaced as a RETRYABLE dispatch error (not as a
			// silent success): the failed segments are re-driven by the broker on
			// the next attempt, and the already-committed ones replay as cache
			// hits (deterministic clip identity → Step 2 cache lookup). The
			// *PartialSuccessError implements IsRetryable(), so the worker's
			// typed retry probe (retry.IsTransient) sees the verdict instead of
			// dead-lettering a run that published real artifacts.
			h.log.Info("YouTube extract job finished with partial_success — scheduling retry for the failed segments",
				zap.String("job_id", job.ID),
				zap.Int("processed", partial.Processed),
				zap.Int("failed", partial.Failed),
				zap.String("url", req.URL))
			if tools.Event != nil {
				tools.Event("extraction_failed", "YouTube clip extraction classified as retryable (partial_success)",
					map[string]any{
						"failure_class":   "retryable",
						"classification":  classifyErr.Error(),
						"partial_success": true,
						"processed":       partial.Processed,
						"failed":          partial.Failed,
						"stats":           resp.Stats,
						"items":           resp.Items,
					})
			}
			result, dedupeErr := h.buildResultMap(resp, "YouTube clip extraction finished with partial_success — job will be retried")
			if dedupeErr != nil {
				return nil, dedupeErr
			}
			result["partial_success"] = true
			result["failure_class"] = "retryable"
			result["processed"] = partial.Processed
			result["failed"] = partial.Failed
			return result, classifiedFailureError(classifyErr, "retryable", resp, summarizeExtractionItems(resp.Items))
		}
		// Retryable / terminal — propagate to broker so its retry policy can react.
		// The classification sentinels carry no per-item detail, and the broker's
		// Fail path persists ONLY the error text (result_json stays empty on Fail —
		// lifecycle_p1b invariant). So the original cause rides in the dispatch
		// error AND in a job event; the returned result map keeps the typed shape
		// (failure_class, stats, items) for any future consumer.
		retryable := errors.Is(classifyErr, ErrExtractionRetryable)
		failureClass := "terminal"
		if retryable {
			failureClass = "retryable"
		}
		detail := summarizeExtractionItems(resp.Items)
		h.log.Warn("YouTube extract job classified as failed",
			zap.String("job_id", job.ID),
			zap.String("classification", classifyErr.Error()),
			zap.Bool("retryable", retryable))
		if tools.Event != nil {
			tools.Event("extraction_failed", "YouTube clip extraction classified as "+failureClass,
				map[string]any{
					"failure_class":  failureClass,
					"classification": classifyErr.Error(),
					"stats":          resp.Stats,
					"items":          resp.Items,
				})
		}
		result, dedupeErr := h.buildResultMap(resp, "YouTube clip extraction finished with "+failureClass+" failure")
		if dedupeErr != nil {
			return nil, dedupeErr
		}
		result["failure_class"] = failureClass
		return result, classifiedFailureError(classifyErr, failureClass, resp, detail)
	}

	// Delivery barrier (ticket 21): SUCCEEDED is only legal once every
	// registered clip has its Drive file and a terminal index state. The
	// barrier is skipped only when explicitly disabled (timeout <= 0), which
	// keeps unit fixtures and local-only probes fast.
	//
	// Deferred delivery (ticket #135): when the extractor commits a durable
	// outbox intent instead of uploading, the worker slot must be released
	// right after the commit. The barrier then takes ONE snapshot; a still-
	// pending delivery returns a typed job deferral (non-terminal, no retry
	// budget spent, no worker lease held) instead of polling for minutes.
	//
	// Probe / register=false is a local-only contract (ticket 24): the
	// extractor creates no asset row and no delivery/index outbox intent, so
	// there is nothing to await. Polling the index here made those jobs defer
	// forever (118 job_deferred events on the 2026-12-21 mirror canary).
	skipDeliveryBarrier := req.Probe || (req.Register != nil && !*req.Register)
	if !skipDeliveryBarrier {
		if awaiter, ok := h.svc.(DeliveryAwaiter); ok {
			if timeout := clipsDeliveryTimeout(); timeout > 0 {
				ids := extractionAssetIDs(resp, resumedCheckpoint)
				driveRequired := !req.LocalOnly && !req.Probe && (req.Register == nil || *req.Register)
				deferred := deferredDriveDelivery(h.svc)
				waitTimeout := timeout
				if deferred {
					waitTimeout = deferredDeliveryWaitTimeout
				}
				summary, barrierErr := awaiter.AwaitDelivery(ctx, ids, driveRequired, waitTimeout)
				if barrierErr != nil {
					result, dedupeErr := h.buildResultMap(resp, "YouTube clip extraction finished but delivery verification failed")
					if dedupeErr != nil {
						return nil, dedupeErr
					}
					result["failure_class"] = "delivery_verification_failed"
					return result, fmt.Errorf("delivery_verification_failed: %w", barrierErr)
				}
				resp.Delivery = summary
				result, dedupeErr := h.buildResultMap(resp, "YouTube clip extraction completed")
				if dedupeErr != nil {
					return nil, dedupeErr
				}
				if summary != nil && (summary.Drive.Failed > 0 || summary.Index.Failed > 0) {
					result["failure_class"] = "delivery_failed"
					return result, fmt.Errorf("delivery_failed: drive_failed=%d index_failed=%d", summary.Drive.Failed, summary.Index.Failed)
				}
				if summary != nil && !summary.Terminal {
					if deferred {
						if h.checkpoints != nil {
							cp := deliveryPendingCheckpoint(resumedCheckpoint, job.ID, identity, resp)
							if err := h.checkpoints.Save(ctx, cp); err != nil {
								return result, fmt.Errorf("persist delivery checkpoint: %w", err)
							}
						}
						result["failure_class"] = "delivery_pending"
						result["delivery_deferred"] = true
						return result, fmt.Errorf("delivery_pending: drive_pending=%d index_pending=%d: %w",
							summary.Drive.Pending, summary.Index.Pending,
							kerneljob.DeferredAfter(clipsDeliveryDeferralDelay(), "waiting for clip delivery outbox"))
					}
					result["failure_class"] = "delivery_timeout"
					return result, fmt.Errorf("delivery_timeout: drive_pending=%d index_pending=%d", summary.Drive.Pending, summary.Index.Pending)
				}
				if err := h.verifyBeforeSuccess(ctx, &req, resp, resumedCheckpoint, result); err != nil {
					return result, err
				}
				if tools.Progress != nil {
					tools.Progress(100, "YouTube clip extraction completed")
				}
				return result, nil
			}
		}
	}

	if tools.Progress != nil {
		tools.Progress(100, "YouTube clip extraction completed")
	}

	result, dedupeErr := h.buildResultMap(resp, "YouTube clip extraction completed")
	if dedupeErr != nil {
		return nil, dedupeErr
	}
	if err := h.verifyBeforeSuccess(ctx, &req, resp, resumedCheckpoint, result); err != nil {
		return result, err
	}
	h.log.Info("YouTube extract job result",
		zap.String("job_id", job.ID),
		zap.Bool("ok", resp.OK),
		zap.Int("processed", resp.Stats.Processed),
		zap.Int("failed", resp.Stats.Failed),
		zap.Int("skipped", resp.Stats.Skipped),
		zap.String("drive_folder", resp.DriveFolderPath),
		zap.String("error", resp.Error),
	)
	return result, nil
}

// verifyBeforeSuccess is the CP-04 gate. SUCCEEDED is only legal after the
// catalog confirms every expected identity, SHA, receipt, folder and delivery.
func (h *JobHandler) verifyBeforeSuccess(
	ctx context.Context,
	req *youtubetypes.ExtractRequest,
	resp *youtubetypes.ExtractResponse,
	cp *ExtractionCheckpoint,
	result map[string]any,
) error {
	if h.certifications == nil || req.Probe || (req.Register != nil && !*req.Register) {
		return nil
	}
	ids := extractionAssetIDs(resp, cp)
	certs, err := h.certifications.Load(ctx, ids)
	if err != nil {
		return fmt.Errorf("certification verification unavailable: %w", err)
	}
	expected := []string{}
	if cp != nil {
		expected = append(expected, cp.SegmentKeys...)
	}
	if len(expected) == 0 {
		items, dedupeErr := dedupeExtractItems(resp)
		if dedupeErr != nil {
			return dedupeErr
		}
		for _, item := range items {
			expected = append(expected, canonicalResultKey(resp.VideoID, item))
		}
	}
	registered := req.Register == nil || *req.Register
	report := VerifyCertification(VerificationInput{
		Response:          resp,
		Checkpoint:        cp,
		ExpectedKeys:      expected,
		Certifications:    certs,
		CopyrightRequired: req.Copyright.Active(),
		DriveRequired:     registered && !req.LocalOnly,
		IndexRequired:     registered,
		Scope:             "batch_subset",
	})
	if result != nil {
		result["verification"] = map[string]any{
			"ok":      report.Verified,
			"checked": report.Checked,
			"issues":  report.Issues,
			"scope":   report.Scope,
		}
	}
	if report.HasTerminalIssues() {
		return fmt.Errorf("%w: %s", ErrCertificationFailed, report.Error())
	}
	if report.HasPendingDelivery() {
		return fmt.Errorf("delivery_pending: %w",
			kerneljob.DeferredAfter(clipsDeliveryDeferralDelay(), "waiting for certified delivery"))
	}
	return nil
}

// extractOrResume is the single extraction boundary. On a resumed job it
// returns the checkpointed response without calling the extractor; on the
// first attempt it extracts once and persists EXTRACTION_COMPLETED before any
// delivery deferral can be returned.
func (h *JobHandler) extractOrResume(
	ctx context.Context,
	job *kerneljob.Job,
	req *youtubetypes.ExtractRequest,
	identity string,
) (*youtubetypes.ExtractResponse, *ExtractionCheckpoint, error) {
	if h.checkpoints != nil {
		cp, err := h.checkpoints.Load(ctx, job.ID, identity)
		if err != nil {
			return nil, nil, fmt.Errorf("load extraction checkpoint: %w", err)
		}
		if cp.usable(identity) {
			h.log.Info("resuming youtube extraction from durable checkpoint",
				zap.String("job_id", job.ID),
				zap.String("phase", cp.Phase),
				zap.Int("assets", len(cp.AssetIDs)))
			return cp.Response, cp, nil
		}
	}

	resp, err := h.svc.Extract(ctx, req)
	if err != nil {
		h.log.Warn("YouTube extract job failed at higher layer",
			zap.String("job_id", job.ID),
			zap.String("url", req.URL),
			zap.Error(err))
		return nil, nil, fmt.Errorf("extraction failed: %w", err)
	}
	if resp == nil {
		resp = &youtubetypes.ExtractResponse{
			Error: "extractor returned nil response",
			Items: []youtubetypes.ExtractItem{},
		}
	}
	items, dedupeErr := dedupeExtractItems(resp)
	if dedupeErr != nil {
		return nil, nil, dedupeErr
	}
	resp.Items = items
	if h.checkpoints != nil {
		cp := ExtractionCheckpoint{
			Schema:       extractionCheckpointSchema,
			JobID:        job.ID,
			Identity:     identity,
			Phase:        phaseExtractionCompleted,
			Response:     resp,
			UpdatedAt:    time.Now().UTC(),
			OutputSHA256: map[string]string{},
		}
		for _, item := range resp.Items {
			if item.ID == "" || item.Status == "failed" {
				continue
			}
			cp.AssetIDs = append(cp.AssetIDs, item.ID)
			cp.SegmentKeys = append(cp.SegmentKeys, item.ID)
			if item.ContentSHA256 != "" {
				cp.OutputSHA256[item.ID] = item.ContentSHA256
			}
		}
		cp.FolderID = resp.DriveFolderID
		cp.FolderPath = resp.DriveFolderPath
		if err := h.checkpoints.Save(ctx, cp); err != nil {
			return nil, nil, fmt.Errorf("persist extraction checkpoint: %w", err)
		}
	}
	return resp, nil, nil
}

func extractionAssetIDs(resp *youtubetypes.ExtractResponse, cp *ExtractionCheckpoint) []string {
	if cp != nil && len(cp.AssetIDs) > 0 {
		return append([]string(nil), cp.AssetIDs...)
	}
	ids := make([]string, 0, len(resp.Items))
	for _, item := range resp.Items {
		if item.ID != "" && item.Status != "failed" {
			ids = append(ids, item.ID)
		}
	}
	return ids
}

func deliveryPendingCheckpoint(cp *ExtractionCheckpoint, jobID, identity string, resp *youtubetypes.ExtractResponse) ExtractionCheckpoint {
	out := ExtractionCheckpoint{
		Schema:       extractionCheckpointSchema,
		JobID:        jobID,
		Identity:     identity,
		Phase:        phaseDeliveryPending,
		AssetIDs:     extractionAssetIDs(resp, cp),
		OutputSHA256: map[string]string{},
		Response:     resp,
		UpdatedAt:    time.Now().UTC(),
		FolderID:     resp.DriveFolderID,
		FolderPath:   resp.DriveFolderPath,
	}
	if cp != nil {
		out.SegmentKeys = append([]string(nil), cp.SegmentKeys...)
		out.Receipts = cp.Receipts
		out.OutboxKeys = append([]string(nil), cp.OutboxKeys...)
		out.PolicyVersion = cp.PolicyVersion
		for key, value := range cp.OutputSHA256 {
			out.OutputSHA256[key] = value
		}
	}
	return out
}

// buildResultMap centralises the response → map[string]any mapping that
// the broker serialises as the job result. Extracted from HandleJob so
// the full-success, partial-success, and classifier-return paths can
// share the same shape without duplicating keys.
func (h *JobHandler) buildResultMap(resp *youtubetypes.ExtractResponse, message string) (map[string]any, error) {
	items, err := dedupeExtractItems(resp)
	if err != nil {
		return nil, err
	}
	result := map[string]any{
		"ok":                resp.OK,
		"source_url":        resp.SourceURL,
		"video_id":          resp.VideoID,
		"folder":            resp.Folder,
		"stats":             resp.Stats,
		"items":             items,
		"result_item_count": len(items),
		"drive_folder_id":   resp.DriveFolderID,
		"drive_folder_path": resp.DriveFolderPath,
		"message":           message,
	}
	if resp.Delivery != nil {
		result["delivery"] = resp.Delivery
	}
	if resp.Error != "" {
		result["error"] = resp.Error
	}
	return result, nil
}

// classifiedFailureError returns the classifier sentinel together with a
// machine-readable failure_details JSON payload. The broker's failed-job
// path persists the dispatch error text but not the result map, so the
// structured payload is deliberately embedded in the error that reaches
// the broker. This preserves the failure class, aggregate stats, and every
// original per-item error in jobs.error and retry/dead-letter diagnostics.
func classifiedFailureError(classifyErr error, failureClass string, resp *youtubetypes.ExtractResponse, detail string) error {
	failureDetails := map[string]any{
		"failure_class":  failureClass,
		"classification": classifyErr.Error(),
		"stats":          resp.Stats,
		"items":          resp.Items,
		"error":          resp.Error,
	}
	if payload, err := json.Marshal(failureDetails); err == nil {
		return fmt.Errorf("extraction classified: %w — failure_details=%s", classifyErr, payload)
	}
	if detail != "" {
		return fmt.Errorf("extraction classified: %w — %s", classifyErr, detail)
	}
	return fmt.Errorf("extraction classified: %w", classifyErr)
}

// summarizeExtractionItems renders the per-item failure detail (name,
// start/end, status, and the ORIGINAL error — which carries the typed
// FailureCode prefix from ProcessYouTubeSegmentUseCase, e.g.
// `writer_failed: writer rejected locale-not-ready: ...`). It is the
// human-readable fallback if structured failure serialization ever fails.
// deferredDriveDelivery reports whether the extractor commits durable
// delivery intents instead of uploading synchronously.
func deferredDriveDelivery(svc YouTubeExtractor) bool {
	reporter, ok := svc.(DeferredDeliveryReporter)
	return ok && reporter.DeferredDriveDelivery()
}

// clipsDeliveryDeferralDelay is how long a deferred-delivery job stays away
// before taking the next non-blocking delivery snapshot. 30s keeps the
// extraction slot free without waking the handler every few seconds while the
// outbox uploads; env override in seconds, invalid/non-positive -> default.
func clipsDeliveryDeferralDelay() time.Duration {
	raw := strings.TrimSpace(os.Getenv("VELOX_CLIPS_DELIVERY_DEFER_SECONDS"))
	if raw == "" {
		return 30 * time.Second
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds <= 0 {
		return 30 * time.Second
	}
	return time.Duration(seconds) * time.Second
}

// clipsDeliveryTimeout reads the barrier deadline. 0 disables the barrier
// explicitly; the default is the 15 minutes declared by ticket 21.
func clipsDeliveryTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv("VELOX_CLIPS_DELIVERY_TIMEOUT"))
	if raw == "" {
		return 15 * time.Minute
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 0 {
		return 15 * time.Minute
	}
	return time.Duration(seconds) * time.Second
}

func summarizeExtractionItems(items []youtubetypes.ExtractItem) string {
	var b strings.Builder
	for i, item := range items {
		if item.Status != "failed" && item.Error == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("; ")
		}
		fmt.Fprintf(&b, "[%d] name=%q start=%q end=%q status=%q error=%q",
			i, item.Name, item.Start, item.End, item.Status, item.Error)
	}
	return b.String()
}
