// Package jobs — handler_get_full.go: the GET /api/jobs/{id}/full
// projection and its activity/trace readers.
//
// Split out of impl.go to respect max_lines_per_file_strict=600 (same
// package, no behavior change), mirroring handler_get_full_test.go.
package jobs

import (
	"context"
	"encoding/json"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/apiutil"
)

func (h *JobsHandler) GetFull(c *gin.Context) {
	id := c.Param("id")

	j, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		apiutil.NotFound(c, "job not found")
		return
	}
	if j == nil {
		apiutil.NotFound(c, "job not found")
		return
	}

	// On error, fall back to an empty slice so the response shape stays stable;
	// clients polling /full already expect events to be an array (never null).
	// The canonical Event type lives in domain/job.
	events := []job.Event{}
	if eventsList, err := h.service.ListEvents(c.Request.Context(), id); err != nil {
		h.log.Error("failed to list job events", zap.String("job_id", id), zap.Error(err))
	} else {
		events = eventsList
	}

	// PR-ERROR-SURFACING (2026-07-04): godlike/06 SSOT between `/api/jobs` (LIST)
	// and `/api/jobs/{id}/full` (GET) — both endpoints MUST surface the canonical
	// job.Error field at TOP-level so a polled `/full` does not silently drop
	// typed-error strings (e.g. `scriptpkg.ErrScriptGenerationFailed` wraps
	// accumulated through the worker → jobs.error column → j.Error struct
	// field). The LIST endpoint already exposes each slice element's
	// `error` JSON tag (canonical `json:"error,omitempty"` in
	// internal/kernel/job/job.go::Job.Error); the /full response, which
	// historically enumerated only id/type/status/progress/current_step/events/
	// result/retryable/job in gin.H{}, DROPPED the `error` field at the
	// top-level (operators reading `/full` saw `error=None` even when the
	// DB column had a 123-char error string). The fix adds `error` to the
	// gin.H literal so parity with LIST holds end-to-end.
	//
	// Behaviour preservation: the canonical `job: j` embedded object
	// continues to expose `job.error` (unchanged), so callers using the
	// nested path keep working. The new top-level `error` is the canonical
	// surface for /full parity with /api/jobs LIST.
	resp := h.buildJobResponse(j, events)

	// PR-SCRIPT-TIMING: expose the canonical timing breakdown for the most
	// recent run. It is derived from run_observability.report_json (the
	// persisted RunReport — stages, operations, and the derived
	// attributed/unattributed/bottleneck fields), never from job timestamps
	// or a second clock. Best-effort: an absent reader/report yields a null
	// `timing` field without changing the /full status response.
	resp["timing"] = h.readTimingBreakdown(c.Request.Context(), id, j.Payload)

	// Durable intermediate phases (job_stage_status). Written while the job
	// runs, so polling /full shows the current phase before the job ends.
	resp["stages"] = h.readStageRows(c.Request.Context(), id)

	// script.generate persists its caller-visible script checkpoint in the
	// durable run ledger before the broker job finishes publishing every
	// requested artifact. Project that snapshot onto the canonical polling
	// endpoint, but leave the job's top-level status untouched: CORE_READY is
	// availability, never job success. The separate script field is intentionally
	// only the canonical output projection, not a second job result or a promise
	// that other requested artifacts have completed.
	if j.Type == scriptpkg.TypeGenerate {
		snapshot := h.readScriptRunSnapshot(c.Request.Context(), id)
		resp["core_ready"] = snapshot != nil && snapshot.CurrentStage == "CORE_READY"
		if snapshot != nil {
			scriptRun := gin.H{
				"run_id":        snapshot.RunID,
				"status":        snapshot.Status,
				"current_stage": snapshot.CurrentStage,
			}
			if snapshot.FailedStage != "" {
				scriptRun["failed_stage"] = snapshot.FailedStage
			}
			if snapshot.ErrorCode != "" {
				scriptRun["error_code"] = snapshot.ErrorCode
			}
			resp["script_run"] = scriptRun
			// The broker result is written only at completion. Merge the
			// durable checkpoint receipt so remote_final_job_id/status/timing
			// are observable while the Master render is still in flight.
			if receipt := snapshotRemoteFinalJobResult(snapshot.RemoteFinalJob); len(receipt) > 0 {
				vis := ExtractDeliveryVisibility(j.Payload, receipt)
				for k, v := range vis.deliveryFields() {
					resp[k] = v
				}
				// The durable checkpoint carries the live remote handle but not
				// the post-completion Drive receipts. The terminal result owns
				// the delivery state: never let a RUNNING checkpoint overwrite a
				// confirmed drive_publication=published.
				terminal := JobDeliveryVisibility(j)
				if terminal.RenderStatus != "" {
					resp["render_status"] = terminal.RenderStatus
				}
				if terminal.DrivePublication != "" {
					resp["drive_publication"] = terminal.DrivePublication
				}
				if terminal.DriveFileID != "" {
					resp["drive_file_id"] = terminal.DriveFileID
				}
				if terminal.RenderStatus != "" {
					resp["final_video_delivered"] = terminal.FinalVideoDelivered
				}
			}
			if snapshot.CurrentStage == "CORE_READY" && len(snapshot.Result) > 0 {
				var result struct {
					Output json.RawMessage `json:"output"`
				}
				if err := json.Unmarshal(snapshot.Result, &result); err == nil && len(result.Output) > 0 && string(result.Output) != "null" {
					resp["script"] = result.Output
				}
				resp["current_event_stage"] = resp["current_stage"]
				resp["current_stage"] = snapshot.CurrentStage
			}
		}
	}

	apiutil.OK(c, resp)
}

// readStageRows returns the per-stage projection for a job, always as an array
// (never null). Best-effort: a missing or failing store yields an empty list
// and never changes the /full status response.
func (h *JobsHandler) readStageRows(ctx context.Context, id string) []job.JobStageStatus {
	rows := []job.JobStageStatus{}
	if h.stages == nil {
		return rows
	}
	items, err := h.stages.ListJobStageStatuses(ctx, id)
	if err != nil {
		if h.log != nil {
			h.log.Warn("failed to list job stage rows", zap.String("job_id", id), zap.Error(err))
		}
		return rows
	}
	if items != nil {
		rows = items
	}
	return rows
}

// TimingDiagnostics is the /full timing projection: the canonical RunReport
// summary plus the request-derived run mode. RunMode is "cold" when the request
// forced a refresh and "warm" when it stayed cache-eligible
// (force_refresh=false). It describes the request, not proof of a cache hit;
// an absent payload leaves RunMode empty instead of inventing a mode.
type TimingDiagnostics struct {
	kernobs.TimingSummary
	RunMode      string `json:"run_mode,omitempty"`
	ForceRefresh bool   `json:"force_refresh"`
}

// readTimingBreakdown returns the canonical timing summary for a job's most
// recent run, or nil when the history reader is absent, no report exists, or
// the report cannot be parsed. It is deliberately best-effort: timing
// diagnostics must never fail or alter the /full status surface.
func (h *JobsHandler) readTimingBreakdown(ctx context.Context, id string, payload json.RawMessage) *TimingDiagnostics {
	if h.history == nil {
		return nil
	}
	raw, err := h.history.GetRunReport(ctx, id)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var report kernobs.RunReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return nil
	}
	runMode, forceRefresh := timingRunMode(payload)
	return &TimingDiagnostics{
		TimingSummary: report.TimingSummary(),
		RunMode:       runMode,
		ForceRefresh:  forceRefresh,
	}
}

// timingRunMode reads the request's force_refresh flag from the envelope root
// or from an item's source/script_params. force_refresh=true bypasses caches,
// so it is the cold-run marker; false is the warm/cache-eligible marker. A
// missing or malformed payload returns an empty mode, never a guessed warm run.
func timingRunMode(payload json.RawMessage) (string, bool) {
	if len(payload) == 0 {
		return "", false
	}
	var root map[string]any
	if err := json.Unmarshal(payload, &root); err != nil || root == nil {
		return "", false
	}
	forced := boolAt(root, "force_refresh")
	if items, ok := root["items"].([]any); ok {
		for _, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			forced = forced || boolAt(item, "force_refresh")
			if source, ok := item["source"].(map[string]any); ok {
				forced = forced || boolAt(source, "force_refresh")
			}
			if params, ok := item["script_params"].(map[string]any); ok {
				forced = forced || boolAt(params, "force_refresh")
			}
		}
	}
	if forced {
		return "cold", true
	}
	return "warm", false
}

// readScriptRunSnapshot returns the durable script checkpoint when the
// configured history backend supports that projection. It is best-effort so
// an unavailable run ledger does not make the canonical broker-status endpoint
// unavailable; the job status itself remains authoritative for completion.
func (h *JobsHandler) readScriptRunSnapshot(ctx context.Context, id string) *ScriptRunSnapshot {
	reader, ok := h.history.(ScriptRunReader)
	if !ok {
		return nil
	}
	snapshot, err := reader.GetScriptRunSnapshot(ctx, id)
	if err != nil {
		if h.log != nil {
			h.log.Warn("failed to read script run snapshot", zap.String("job_id", id), zap.Error(err))
		}
		return nil
	}
	return snapshot
}

// snapshotRemoteFinalJobResult wraps the checkpoint's remote_final_job receipt
// in the result-root shape ExtractDeliveryVisibility reads. An absent or
// malformed receipt yields nil, so the broker result remains the only source
// and no value is invented.
func snapshotRemoteFinalJobResult(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var receipt map[string]any
	if err := json.Unmarshal(raw, &receipt); err != nil || receipt == nil {
		return nil
	}
	wrapped, err := json.Marshal(map[string]any{"remote_final_job": receipt})
	if err != nil {
		return nil
	}
	return wrapped
}
