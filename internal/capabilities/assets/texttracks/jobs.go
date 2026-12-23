// Package texttracks — jobs.go: canonical broker-facing handler for
// `asset.text.materialize` jobs.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 3 (July 2026).
package texttracks

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"go.uber.org/zap"
)

// MaterializeReason is the durable enqueue reason (ticket #143): "eager"
// jobs come from the post-commit fan-out, while on-demand materialization is
// executed inline by EnsureTranslatedSubtitleTrack and logged as
// "on_demand". The distinction is what makes the measured it→en runtime
// attributable instead of presented as an unproven saving.
const (
	MaterializeReasonEager    = "eager"
	MaterializeReasonOnDemand = "on_demand"
)

type MaterializeJobPayload struct {
	AssetID         string   `json:"asset_id"`
	SourceLanguage  string   `json:"source_language"`
	SourceTextHash  string   `json:"source_text_hash"`
	TargetLanguages []string `json:"target_languages,omitempty"`
	TextKinds       []string `json:"text_kinds"`
	// Reason is persisted on the job row so telemetry can separate eager
	// ingest fan-out from demand-driven materialization. Absent means a legacy
	// job enqueued before the field existed.
	Reason string `json:"reason,omitempty"`

	// SourceID names the source video an extraction batch belongs to. It is
	// optional for single-asset jobs and set by the batched fan-out so the job
	// log and result can be traced back to one source instead of N clips.
	SourceID string `json:"source_id,omitempty"`
	// Items turns this payload into a batch: every item is materialized by the
	// same worker attempt, sharing TextKinds and TargetLanguages. A payload
	// with Items must not also carry the single-asset fields (AssetID /
	// SourceLanguage / SourceTextHash); the handler rejects that ambiguity.
	Items []detail.MaterializeItem `json:"items,omitempty"`
}

type MaterializeJobHandler struct {
	materializer *Materializer
	backfill     *BackfillService
	log          *zap.Logger
}

func NewMaterializeJobHandler(
	materializer *Materializer,
	log *zap.Logger,
) *MaterializeJobHandler {
	if materializer == nil {
		panic("texttracks.NewMaterializeJobHandler: materializer is nil")
	}
	if log == nil {
		panic("texttracks.NewMaterializeJobHandler: log is nil")
	}
	return &MaterializeJobHandler{materializer: materializer, log: log}
}

// WithBackfill attaches the canonical source-acquisition pipeline. When a
// materialize job has no source hash yet, the handler uses this pipeline to
// acquire subtitles or Whisper text before fan-out.
func (h *MaterializeJobHandler) WithBackfill(backfill *BackfillService) *MaterializeJobHandler {
	if h != nil {
		h.backfill = backfill
	}
	return h
}

// Backfill returns the canonical acquire → translate → save pipeline attached
// to the handler, or nil when the media plane is not deployed and the
// automatic backfill was never registered (graceful degrade).
//
// It exists so a runtime consumer OUTSIDE a job — the script clip-source
// resolver, when a clip is not yet associated with the script's language — can
// reuse the SAME materialization pipeline the `asset.text.materialize` job and
// the operator CLI use, instead of a second, inline translation path.
func (h *MaterializeJobHandler) Backfill() *BackfillService {
	if h == nil {
		return nil
	}
	return h.backfill
}

type JobRegistrar interface {
	RegisterHandler(jobType string, h any) error
}

func (h *MaterializeJobHandler) Register(jobsSvc JobRegistrar) error {
	if jobsSvc == nil {
		return errors.New("texttracks.MaterializeJobHandler.Register: jobsSvc is nil")
	}
	return jobsSvc.RegisterHandler(asset.TypeTextMaterialize, job.Handler(h.HandleJob))
}

func (h *MaterializeJobHandler) HandleJob(
	ctx context.Context,
	j *job.Job,
	tools *job.JobExecutionTools,
) (map[string]any, error) {
	pf := func(pct int, msg string) {
		if tools != nil && tools.Progress != nil {
			tools.Progress(pct, msg)
		}
	}
	pf(0, "starting asset.text.materialize")
	defer pf(100, "asset.text.materialize done")

	cmd, err := decodeMaterializeJobPayload(j.Payload)
	if err != nil {
		return nil, fmt.Errorf("texttracks.materialize: payload decode: %w", err)
	}
	if err := h.validatePayload(&cmd); err != nil {
		return nil, h.classifyError(fmt.Errorf("texttracks.materialize: payload invalid: %w", err))
	}
	if len(cmd.Items) > 0 {
		return h.handleBatch(ctx, j, cmd, pf)
	}
	return h.handleOne(ctx, j, cmd, pf)
}

// handleOne materializes exactly one committed asset. It is the historical
// single-asset path and the batch's per-item unit, so the two paths cannot
// drift: a batch item is validated and executed by the same code as a
// standalone payload.
func (h *MaterializeJobHandler) handleOne(
	ctx context.Context,
	j *job.Job,
	cmd MaterializeJobPayload,
	pf func(int, string),
) (map[string]any, error) {
	h.log.Info("texttracks.materialize.job.start",
		zap.String("job_id", j.ID),
		zap.String("asset_id", cmd.AssetID),
		zap.String("source_language", cmd.SourceLanguage),
		zap.Int("kind_count", len(cmd.TextKinds)),
		zap.Int("target_lang_count", len(cmd.TargetLanguages)),
	)

	// Empty SourceTextHash is the automatic-ingest path. The artifact has
	// already been committed, so acquire the original transcript from the
	// canonical asset row and continue through the same materializer.
	if cmd.SourceTextHash == "" {
		if h.backfill == nil {
			return nil, h.classifyError(fmt.Errorf("texttracks.materialize: source acquisition is not configured"))
		}
		assets, err := h.backfill.clips.List(ctx, asset.Filter{IDs: []string{cmd.AssetID}, Limit: 1})
		if err != nil {
			return nil, fmt.Errorf("texttracks.materialize: load asset for acquisition: %w", err)
		}
		if len(assets) != 1 || assets[0] == nil {
			return nil, h.classifyError(fmt.Errorf("texttracks.materialize: asset %q not found for acquisition", cmd.AssetID))
		}
		result, err := h.backfill.ProcessAsset(ctx, assets[0], BackfillOptions{
			Source:          string(assets[0].Source),
			SourceLanguage:  cmd.SourceLanguage,
			TargetLanguages: cmd.TargetLanguages,
			TextKind:        detail.TextTrackTranscript,
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"asset_id":              result.AssetID,
			"source_language":       result.SourceLanguage,
			"source_acquired":       result.SourceAcquired,
			"acquired_from":         result.AcquiredFrom,
			"created_languages":     result.CreatedLangs,
			"failed_languages":      result.FailedLangs,
			"automatic_acquisition": true,
		}, nil
	}

	reports := make(map[string]*MaterializationReport, len(cmd.TextKinds))
	totalDuration := time.Duration(0)

	progressPer := 100 / (len(cmd.TextKinds) + 1)
	pf(progressPer, fmt.Sprintf("fan-out to %d kind(s)", len(cmd.TextKinds)))

	for i, kindStr := range cmd.TextKinds {
		kind := detail.TextTrackKind(kindStr)
		if !IsKnownTextTrackKind(kind) {
			return nil, h.classifyError(&ErrInvalidMaterializeRequest{
				Field:  "text_kinds",
				Reason: fmt.Sprintf("unknown text_kind %q at index %d", kindStr, i),
			})
		}

		rep, err := h.materializer.Materialize(
			ctx, cmd.AssetID, cmd.SourceLanguage, cmd.SourceTextHash, kind, cmd.TargetLanguages,
		)
		if err != nil {
			classified := h.classifyError(err)
			if rep != nil {
				reports[kindStr] = rep
			}
			return map[string]any{
				"asset_id":    cmd.AssetID,
				"reports":     reports,
				"failed_kind": kindStr,
			}, classified
		}
		reports[kindStr] = rep
		totalDuration += rep.Duration

		pf(progressPer*(i+2), fmt.Sprintf("materialized %d/%d kinds", i+1, len(cmd.TextKinds)))
	}

	result := map[string]any{
		"asset_id":               cmd.AssetID,
		"source_language":        cmd.SourceLanguage,
		"kind_count":             len(cmd.TextKinds),
		"reports":                reports,
		"total_duration_ms":      totalDuration.Milliseconds(),
		"languages_materialized": aggregateLanguages(reports, true),
		"languages_skipped":      aggregateLanguages(reports, false),
		"languages_failed":       aggregateFailedLanguages(reports),
		// Always present (empty when the subtitle delivery did not run) so the
		// job-done log below can read it unconditionally.
		"languages_untimed": map[string]string{},
	}

	// The tracks are durable; deliver the per-language subtitle artifacts too.
	// This path carries a committed source hash, so it never re-enters
	// ProcessAsset — without this call a freshly extracted clip would get its
	// language rows and none of the subtitle files. nil when not applicable.
	subtitles, subtitleErr := h.deliverSubtitleArtifacts(ctx, cmd)
	if subtitles != nil {
		result["subtitles"] = subtitles
		result["subtitles_delivered"] = subtitles.Delivered
		// STATE SURFACE (Sept 2026): a language that has TEXT but no TIMED
		// CUES produces no artifact at all. Recording it at the top level of
		// the job result — not only inside the nested report — is what makes
		// "nine of ten subtitle files missing" visible to an operator or an
		// API consumer instead of buried in a log line.
		result["languages_untimed"] = cloneUntimedLanguages(subtitles.UnTimed)
	}

	h.log.Info("texttracks.materialize.job.done",
		zap.String("job_id", j.ID),
		zap.String("asset_id", cmd.AssetID),
		zap.Int("kind_count", len(cmd.TextKinds)),
		zap.Int("languages_materialized", len(result["languages_materialized"].([]string))),
		zap.Int("languages_skipped", len(result["languages_skipped"].([]string))),
		zap.Int("languages_failed", len(result["languages_failed"].(map[string]string))),
		zap.Int("languages_untimed", len(result["languages_untimed"].(map[string]string))),
		zap.Int64("total_duration_ms", result["total_duration_ms"].(int64)),
	)
	if subtitleErr != nil {
		// The language rows ARE durable; only the artifact delivery failed.
		// Returning the typed error keeps the job from being recorded as a
		// clean success whose Drive folder has no subtitles, and lets the
		// per-job retry re-run the idempotent delivery.
		return result, h.classifyError(subtitleErr)
	}
	return result, nil
}

// materializeBatchWorkers bounds the per-job asset fan-out. The broker runs
// two materialize jobs at a time, so four item workers overlap the per-source
// subtitle tail (the 890dc7de failure spent >10 min on 20 serial assets)
// without multiplying translator concurrency beyond the translation pool's
// own bound.
const materializeBatchWorkers = 4

// handleBatch materializes every committed asset in one job attempt. Items run
// through a bounded pool: assets are independent, so a 20-clip source must not
// pay the sum of every subtitle delivery. Results keep payload order and a
// failed item never stops the others; the job still fails at the end so the
// broker retries the idempotent batch, and already-materialized items are
// skipped by the per-language key check on the retry.
func (h *MaterializeJobHandler) handleBatch(
	ctx context.Context,
	j *job.Job,
	cmd MaterializeJobPayload,
	pf func(int, string),
) (map[string]any, error) {
	total := len(cmd.Items)
	pf(0, fmt.Sprintf("materializing %d batch item(s) with %d worker(s)", total, materializeBatchWorkers))

	type batchOutcome struct {
		entry map[string]any
		err   error
	}
	outcomes := concurrent.ParallelMap(cmd.Items, materializeBatchWorkers, func(_ int, item detail.MaterializeItem) (outcome batchOutcome) {
		// ParallelMap isolates a panic per item, but a recovered panic leaves
		// its zero-value result. Convert it into a failed item so the batch
		// still fails and the broker retries instead of certifying a hole.
		defer func() {
			if recovered := recover(); recovered != nil {
				outcome = batchOutcome{
					entry: map[string]any{"asset_id": item.AssetID, "error": fmt.Sprintf("panic: %v", recovered)},
					err:   fmt.Errorf("panic: %v", recovered),
				}
			}
		}()
		if err := ctx.Err(); err != nil {
			return batchOutcome{entry: map[string]any{"asset_id": item.AssetID, "error": err.Error()}, err: err}
		}
		one := MaterializeJobPayload{
			AssetID:         item.AssetID,
			SourceLanguage:  item.SourceLanguage,
			SourceTextHash:  item.SourceTextHash,
			TargetLanguages: append([]string(nil), cmd.TargetLanguages...),
			TextKinds:       append([]string(nil), cmd.TextKinds...),
		}
		res, err := h.handleOne(ctx, j, one, func(int, string) {})
		entry := map[string]any{"asset_id": item.AssetID}
		if res != nil {
			entry["result"] = res
		}
		if err != nil {
			entry["error"] = err.Error()
		}
		return batchOutcome{entry: entry, err: err}
	})

	results := make([]map[string]any, 0, total)
	failed := make(map[string]string)
	for i, outcome := range outcomes {
		results = append(results, outcome.entry)
		if outcome.err != nil {
			failed[cmd.Items[i].AssetID] = outcome.err.Error()
		}
	}

	out := map[string]any{
		"source_id":    cmd.SourceID,
		"item_count":   total,
		"items":        results,
		"failed_items": failed,
	}
	if len(failed) > 0 {
		// A batch failure without a cause is undiagnosable: 10/10 means a
		// systemic precondition (shared kinds/languages/translator), and the
		// per-item errors already hold the answer. Surface up to three causes
		// and preserve the terminal classification of the first item so the
		// broker stops retrying a deterministic batch.
		ids := make([]string, 0, len(failed))
		for id := range failed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		if len(ids) > 3 {
			ids = ids[:3]
		}
		causes := make([]string, 0, len(ids))
		for _, id := range ids {
			causes = append(causes, id+": "+failed[id])
		}
		err := fmt.Errorf("texttracks.materialize: batch %q failed for %d/%d item(s): %s",
			cmd.SourceID, len(failed), total, strings.Join(causes, "; "))
		var first error
		for _, outcome := range outcomes {
			if outcome.err != nil {
				first = outcome.err
				break
			}
		}
		if first != nil {
			err = fmt.Errorf("%w (first cause: %v)", err, first)
		}
		out["failed_item_count"] = len(failed)
		return out, h.classifyError(err)
	}
	return out, nil
}

// decodeMaterializeJobPayload accepts the canonical object form and the
// legacy double-encoded form written by the pre-fix fanout. The latter is
// decoded only as a compatibility bridge for already persisted retry jobs;
// producers must continue to pass MaterializeJobPayload to the broker.
func decodeMaterializeJobPayload(raw json.RawMessage) (MaterializeJobPayload, error) {
	var cmd MaterializeJobPayload
	if err := json.Unmarshal(raw, &cmd); err == nil {
		return cmd, nil
	} else {
		var encoded string
		if stringErr := json.Unmarshal(raw, &encoded); stringErr != nil {
			return cmd, err
		}
		decoded, decodeErr := base64.RawStdEncoding.DecodeString(encoded)
		if decodeErr != nil {
			decoded, decodeErr = base64.StdEncoding.DecodeString(encoded)
		}
		if decodeErr != nil {
			return cmd, err
		}
		if legacyErr := json.Unmarshal(decoded, &cmd); legacyErr != nil {
			return cmd, err
		}
		return cmd, nil
	}
}

func (h *MaterializeJobHandler) validatePayload(cmd *MaterializeJobPayload) error {
	if len(cmd.Items) > 0 {
		if cmd.AssetID != "" || cmd.SourceLanguage != "" || cmd.SourceTextHash != "" {
			return &ErrInvalidMaterializeRequest{
				Field:  "items",
				Reason: "a batch payload must not also set asset_id/source_language/source_text_hash",
			}
		}
		if len(cmd.TextKinds) == 0 {
			return &ErrInvalidMaterializeRequest{
				Field:  "text_kinds",
				Reason: "text_kinds must contain at least one kind",
			}
		}
		seen := make(map[string]string, len(cmd.Items))
		for i, item := range cmd.Items {
			if item.AssetID == "" {
				return &ErrInvalidMaterializeRequest{Field: fmt.Sprintf("items[%d].asset_id", i), Reason: "asset_id is required"}
			}
			if item.SourceLanguage == "" {
				return &ErrInvalidMaterializeRequest{Field: fmt.Sprintf("items[%d].source_language", i), Reason: "source_language is required"}
			}
			if item.SourceTextHash == "" {
				return &ErrInvalidMaterializeRequest{Field: fmt.Sprintf("items[%d].source_text_hash", i), Reason: "source_text_hash is required"}
			}
			if previous, duplicate := seen[item.AssetID]; duplicate && previous != item.SourceTextHash {
				return &ErrInvalidMaterializeRequest{Field: fmt.Sprintf("items[%d].asset_id", i), Reason: "the same asset appears with two different source hashes"}
			}
			seen[item.AssetID] = item.SourceTextHash
		}
		return nil
	}
	if cmd.AssetID == "" {
		return &ErrInvalidMaterializeRequest{Field: "asset_id", Reason: "asset_id is required"}
	}
	if cmd.SourceLanguage == "" {
		return &ErrInvalidMaterializeRequest{Field: "source_language", Reason: "source_language is required"}
	}
	if len(cmd.TextKinds) == 0 {
		return &ErrInvalidMaterializeRequest{
			Field:  "text_kinds",
			Reason: "text_kinds must contain at least one kind",
		}
	}
	return nil
}

func (h *MaterializeJobHandler) classifyError(err error) error {
	switch {
	case errors.Is(err, &ErrInvalidMaterializeRequest{}):
		return fmt.Errorf("terminal: %w", err)
	case errors.Is(err, &ErrNoSourceTrack{}):
		return fmt.Errorf("terminal: %w", err)
	case errors.Is(err, &ErrTrackNotReady{}):
		return fmt.Errorf("terminal: %w", err)
	case errors.Is(err, &ErrUnsupportedLanguage{}):
		return fmt.Errorf("terminal: %w", err)
	case errors.Is(err, &ErrTranslationFailed{}):
		return fmt.Errorf("terminal: %w", err)
	default:
		return err
	}
}

// IsKnownTextTrackKind reports whether k is a kind the materialize pipeline can
// produce. It is the SINGLE owner of that set.
//
// It is exported because the kind list is enforced in two places that cannot
// see each other's copy: this handler (a job payload's text_kinds) and the
// text-tracks-backfill CLI (an operator-typed kind). The CLI used to carry a
// self-confessed duplicate — its comment read "MUST match the canonical list in
// jobs.go" — which is a rule whose only enforcement is a human remembering. An
// added kind now reaches both callers or neither.
//
// The set is deliberately NARROWER than detail.TextTrackKind: visual_summary and
// search_text exist as artifacts (built by enrichment/projection, see
// detail/text_track.go) but are not materializable from a request, so accepting
// them here would route an unsupported kind into the materializer.
func IsKnownTextTrackKind(k detail.TextTrackKind) bool {
	switch k {
	case detail.TextTrackTranscript,
		detail.TextTrackDescription,
		detail.TextTrackSummary,
		detail.TextTrackTitle,
		detail.TextTrackKeywords:
		return true
	}
	return false
}

func aggregateLanguages(reports map[string]*MaterializationReport, materialized bool) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, rep := range reports {
		if rep == nil {
			continue
		}
		var list []string
		if materialized {
			list = append(list, rep.CreatedLanguages...)
			list = append(list, rep.RetranslatedLanguages...)
		} else {
			list = append(list, rep.SkippedLanguages...)
		}
		for _, lang := range list {
			if !seen[lang] {
				seen[lang] = true
				out = append(out, lang)
			}
		}
	}
	return out
}

// cloneUntimedLanguages copies the untimed map so the job result cannot be
// mutated later through the report reference. Always returns a non-nil map so
// the job-result consumers can read the key unconditionally.
func cloneUntimedLanguages(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for lang, reason := range in {
		out[lang] = reason
	}
	return out
}

func aggregateFailedLanguages(reports map[string]*MaterializationReport) map[string]string {
	out := map[string]string{}
	for _, rep := range reports {
		if rep == nil {
			continue
		}
		for lang, msg := range rep.FailedLanguages {
			out[lang] = msg
		}
	}
	return out
}
