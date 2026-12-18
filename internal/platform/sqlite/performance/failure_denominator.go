package performance

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

// FailureDenominatorFilter narrows the failure-denominator query. Zero values
// mean "all" except Limit, which caps rows when > 0.
type FailureDenominatorFilter struct {
	JobType string
	Since   time.Time
	Until   time.Time
	Limit   int
}

// FailureDenominators reads canonical attempts and returns the ticket-#145
// report with separate per-attempt and per-unique-job denominators, EN-only
// cost, and measured GPU bandwidth kept distinct from logical loads.
func (s *Source) FailureDenominators(ctx context.Context, filter FailureDenominatorFilter) (kernobs.FailureDenominatorReport, error) {
	if s == nil || s.jobs == nil || s.obs == nil {
		return kernobs.FailureDenominatorReport{}, fmt.Errorf("performance source: databases are not configured")
	}
	// job_attempts and run_observability live in the same observability DB;
	// the job type comes from run_observability (no cross-DB join).
	query := `SELECT ja.attempt_id, ja.job_id, COALESCE(ro.job_type, ''), ja.status, COALESCE(ja.error_code, ''),
	                 COALESCE(ja.started_at, ''), COALESCE(ja.finished_at, ''), COALESCE(ja.created_at, ''),
	                 COALESCE(ro.report_json, '{}'), COALESCE(ro.workflow_payload_json, '{}')
	          FROM job_attempts ja
	          LEFT JOIN run_observability ro ON ro.attempt_id = ja.attempt_id
	          WHERE 1=1`
	args := make([]any, 0, 8)
	if jobType := strings.TrimSpace(filter.JobType); jobType != "" {
		query += ` AND ro.job_type = ?`
		args = append(args, jobType)
	}
	if !filter.Since.IsZero() {
		query += ` AND ja.created_at >= ?`
		args = append(args, filter.Since.UTC().Format(time.RFC3339Nano))
	}
	if !filter.Until.IsZero() {
		query += ` AND ja.created_at <= ?`
		args = append(args, filter.Until.UTC().Format(time.RFC3339Nano))
	}
	query += ` ORDER BY ja.job_id ASC, ja.attempt_number ASC, ja.created_at ASC`
	if filter.Limit > 0 {
		query += ` LIMIT ?`
		args = append(args, filter.Limit)
	}

	rows, err := s.obs.QueryContext(ctx, query, args...)
	if err != nil {
		return kernobs.FailureDenominatorReport{}, fmt.Errorf("performance source: query failure denominators: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var attempts []kernobs.FailureAttempt
	jobPayloads := make(map[string]string)
	for rows.Next() {
		var (
			attemptID, jobID, jobType, status, errorCode string
			startedRaw, finishedRaw, createdRaw          string
			reportJSON, payloadJSON                      string
		)
		if err := rows.Scan(&attemptID, &jobID, &jobType, &status, &errorCode, &startedRaw, &finishedRaw, &createdRaw, &reportJSON, &payloadJSON); err != nil {
			return kernobs.FailureDenominatorReport{}, fmt.Errorf("performance source: scan failure denominator row: %w", err)
		}
		attempt := kernobs.FailureAttempt{
			JobID:      jobID,
			AttemptID:  attemptID,
			JobType:    jobType,
			Status:     status,
			ErrorCode:  errorCode,
			StartedAt:  parseSQLiteTime(startedRaw),
			FinishedAt: parseSQLiteTime(finishedRaw),
		}
		var report kernobs.RunReport
		if strings.TrimSpace(reportJSON) != "" && reportJSON != "{}" {
			_ = json.Unmarshal([]byte(reportJSON), &report)
		}
		if attempt.FinishedAt.IsZero() {
			attempt.FinishedAt = parseSQLiteTime(createdRaw)
		}
		attempt.WallMs = report.WallTimeMs
		if attempt.WallMs == 0 && !attempt.StartedAt.IsZero() && !attempt.FinishedAt.IsZero() && attempt.FinishedAt.After(attempt.StartedAt) {
			attempt.WallMs = attempt.FinishedAt.Sub(attempt.StartedAt).Milliseconds()
		}
		applyWorkflowCost(&attempt, payloadJSON)
		if attempt.SourceLanguage == "" || len(attempt.RequestedLanguages) == 0 {
			jobPayload, loaded := jobPayloads[jobID]
			if !loaded {
				// The observability workflow snapshot is not populated by every
				// handler (notably asset.text.materialize). Its immutable job
				// payload is the canonical request fallback for language labels.
				_ = s.jobs.QueryRowContext(ctx, `SELECT COALESCE(payload_json, '{}') FROM jobs WHERE id=?`, jobID).Scan(&jobPayload)
				jobPayloads[jobID] = jobPayload
			}
			applyWorkflowCost(&attempt, jobPayload)
		}
		attempts = append(attempts, attempt)
	}
	if err := rows.Err(); err != nil {
		return kernobs.FailureDenominatorReport{}, fmt.Errorf("performance source: iterate failure denominator rows: %w", err)
	}
	// Close the cursor before the per-attempt resource lookup: SQLite holds a
	// read lock on the connection while rows is open.
	_ = rows.Close()
	for i := range attempts {
		if gpu, ok := s.gpuMeasurement(ctx, attempts[i].AttemptID); ok {
			attempts[i].GPUBytesMeasured = true
			attempts[i].GPUBytes = gpu.bytes
			attempts[i].GPUWindowMS = gpu.windowMs
			attempts[i].GPUSampleCount = gpu.samples
		}
	}
	return kernobs.BuildFailureDenominatorReport(attempts), nil
}

type workflowCostPayload struct {
	SourceLanguage  string   `json:"source_language"`
	Languages       []string `json:"languages"`
	TargetLanguages []string `json:"target_languages"`
	Items           []struct {
		SourceLanguage  string   `json:"source_language"`
		TargetLanguages []string `json:"target_languages"`
	} `json:"items"`
	Request struct {
		SourceLanguage string   `json:"source_language"`
		Languages      []string `json:"languages"`
	} `json:"request"`
	Result struct {
		AudioMetrics *struct {
			TotalMS  int64 `json:"total_ms"`
			TTSMS    int64 `json:"tts_ms"`
			TTSCalls int64 `json:"tts_calls"`
			RenderMS int64 `json:"render_ms"`
		} `json:"audio_metrics"`
		RenderMetrics *struct {
			Expected   int   `json:"expected"`
			Successful int   `json:"successful"`
			WorkMS     int64 `json:"work_ms"`
		} `json:"render_metrics"`
	} `json:"result"`
}

func applyWorkflowCost(attempt *kernobs.FailureAttempt, payloadJSON string) {
	if attempt == nil || strings.TrimSpace(payloadJSON) == "" || payloadJSON == "{}" {
		return
	}
	var payload workflowCostPayload
	if err := json.Unmarshal([]byte(payloadJSON), &payload); err != nil {
		return
	}
	attempt.SourceLanguage = strings.TrimSpace(payload.Request.SourceLanguage)
	if attempt.SourceLanguage == "" {
		attempt.SourceLanguage = strings.TrimSpace(payload.SourceLanguage)
	}
	if attempt.SourceLanguage == "" && len(payload.Items) > 0 {
		// Batched asset.text.materialize requests carry source_language on each
		// item instead of at the request root. Preserve a source label only when
		// every item agrees; a mixed/partial batch has no single source language.
		var common string
		homogeneous := true
		for i, item := range payload.Items {
			lang := strings.TrimSpace(item.SourceLanguage)
			if lang == "" || (i > 0 && !strings.EqualFold(lang, common)) {
				homogeneous = false
				break
			}
			if i == 0 {
				common = lang
			}
		}
		if homogeneous {
			attempt.SourceLanguage = common
		}
	}
	attempt.RequestedLanguages = append([]string(nil), payload.Request.Languages...)
	if len(attempt.RequestedLanguages) == 0 {
		attempt.RequestedLanguages = append([]string(nil), payload.TargetLanguages...)
	}
	// Batched materialization records share one job but have per-item source
	// language metadata. Keep EN-only classification conservative: all items
	// must request exactly English and no item may name another language.
	if len(attempt.RequestedLanguages) == 0 && len(payload.Items) > 0 {
		for _, item := range payload.Items {
			if len(item.TargetLanguages) != 1 || !strings.EqualFold(strings.TrimSpace(item.TargetLanguages[0]), "en") {
				attempt.RequestedLanguages = append(attempt.RequestedLanguages, "__mixed_or_unknown__")
				break
			}
			attempt.RequestedLanguages = append(attempt.RequestedLanguages, "en")
		}
	}
	if payload.Result.AudioMetrics != nil {
		attempt.AudioRenderMs = payload.Result.AudioMetrics.TotalMS
		attempt.TTSMs = payload.Result.AudioMetrics.TTSMS
		attempt.TTSCalls = payload.Result.AudioMetrics.TTSCalls
	}
	if payload.Result.RenderMetrics != nil {
		attempt.RenderWorkMs = payload.Result.RenderMetrics.WorkMS
		if payload.Result.RenderMetrics.Expected > 0 {
			attempt.RenderLogicalUnits = int64(payload.Result.RenderMetrics.Expected)
		} else {
			attempt.RenderLogicalUnits = int64(payload.Result.RenderMetrics.Successful)
		}
	}
}

type gpuMeasurement struct {
	bytes    int64
	windowMs int64
	samples  int
}

// gpuMeasurement derives physical GPU transfer bandwidth inputs from a
// run_resource_reports sample series. No samples -> ok=false (never zero).
func (s *Source) gpuMeasurement(ctx context.Context, attemptID string) (gpuMeasurement, bool) {
	var reportJSON string
	err := s.obs.QueryRowContext(ctx, `SELECT report_json FROM run_resource_reports WHERE attempt_id=? ORDER BY updated_at DESC LIMIT 1`, attemptID).Scan(&reportJSON)
	if err != nil {
		return gpuMeasurement{}, false
	}
	var report kernobs.RunResourceReport
	if err := json.Unmarshal([]byte(reportJSON), &report); err != nil || len(report.Samples) < 2 {
		return gpuMeasurement{}, false
	}
	var first, last *kernobs.ResourceSample
	validSamples := 0
	for i := range report.Samples {
		sample := &report.Samples[i]
		if sample.PCIeRXBytes == nil && sample.PCIeTXBytes == nil {
			continue
		}
		validSamples++
		if first == nil {
			first = sample
		}
		last = sample
	}
	if first == nil || last == nil || first == last || last.ObservedAt.Before(first.ObservedAt) {
		return gpuMeasurement{}, false
	}
	windowMs := last.ObservedAt.Sub(first.ObservedAt).Milliseconds()
	if windowMs <= 0 {
		return gpuMeasurement{}, false
	}
	bytesAt := func(sample *kernobs.ResourceSample) int64 {
		var total int64
		if sample.PCIeRXBytes != nil {
			total += *sample.PCIeRXBytes
		}
		if sample.PCIeTXBytes != nil {
			total += *sample.PCIeTXBytes
		}
		return total
	}
	delta := bytesAt(last) - bytesAt(first)
	if delta < 0 {
		return gpuMeasurement{}, false
	}
	return gpuMeasurement{bytes: delta, windowMs: windowMs, samples: validSamples}, true
}

func parseSQLiteTime(raw string) time.Time {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC()
		}
	}
	if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.UTC); err == nil {
		return parsed.UTC()
	}
	return time.Time{}
}
