// Package texttracks — jobs_subtitles.go: subtitle-artifact delivery for the
// `asset.text.materialize` fast path.
//
// POSTGRES-MEDIA-CUTOVER follow-up (September 2026).
//
// The job handler has two paths:
//
//   - the automatic-ingest path (empty source hash) re-enters
//     BackfillService.ProcessAsset, which already ends with the
//     subtitle-artifact delivery step;
//   - the fast path (a committed source hash — what the direct YouTube
//     fan-out sends) runs the materializer only.
//
// The fast path is the one every freshly extracted YouTube clip takes when
// the acquisition chain found subtitles, so before this file a new clip got
// its configured language rows but none of the per-language subtitle files
// on Drive. The delivery is driven through the same canonical owner
// (BackfillService.MaterializeSubtitleArtifacts) so both paths cannot drift.
//
// Fail-soft for PARTIAL deliveries: the text tracks are already durable when
// this runs, so one language's failed upload is logged and reported rather
// than failing a materialization that produced the other nine files. Two cases
// are deliberately NOT fail-soft (both observed in production):
//
//   - a handler context that is already done (worker shutdown / job deadline)
//     must not abort the delivery — it runs detached and bounded, because a
//     silent 0/N left the clips with no subtitles and no retry;
//   - a delivery that produced NO artifact while languages reported failures
//     returns an error, so the job cannot be recorded SUCCEEDED with an empty
//     Drive subtitle set. The job retry re-runs the idempotent delivery.
package texttracks

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// subtitleDeliveryTimeout bounds the DETACHED subtitle-artifact delivery.
//
// The delivery is post-materialization finalization: the language tracks are
// already durable, and the artifacts are the operator-visible product of this
// job. A worker shutdown or a job-ctx deadline must not turn a real delivery
// into a silent 0/N, so the work runs on a context detached from the handler
// cancellation (the canonical post-write pattern in kernel/job) with its own
// bound. Ten minutes covers ten languages of Drive publishes with headroom;
// the work is idempotent, so a retry after a hard kill is safe.
const subtitleDeliveryTimeout = 10 * time.Minute

// deliverSubtitleArtifacts runs the canonical per-language subtitle delivery
// for a materialize job whose tracks are already durable. It returns nil when
// the delivery is not applicable (no backfill pipeline wired, or no transcript
// among the materialized kinds), so the caller can distinguish "not attempted"
// from "attempted and delivered nothing".
func (h *MaterializeJobHandler) deliverSubtitleArtifacts(
	ctx context.Context,
	cmd MaterializeJobPayload,
) (*SubtitleDeliveryReport, error) {
	if h == nil || h.backfill == nil {
		return nil, nil
	}
	if !containsTextKind(cmd.TextKinds, detail.TextTrackTranscript) {
		return nil, nil
	}

	// Observed live (2026-12-03): a worker shutdown canceled the handler ctx
	// while this delivery was running, every per-language FindReady returned
	// "context canceled", the fail-soft report said delivered=0/failed=10 and
	// the job was recorded SUCCEEDED — the clips had their ten language rows
	// but no subtitle artifact on Drive, and nothing would retry. Delivery is
	// finalization of already-durable tracks, so it must survive the handler
	// cancellation and be bounded on its own.
	deliveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), subtitleDeliveryTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		h.log.Warn("texttracks.materialize: handler context is done; delivering subtitles on a detached context",
			zap.String("asset_id", cmd.AssetID), zap.Error(err))
	}

	assets, err := h.backfill.clips.List(deliveryCtx, asset.Filter{IDs: []string{cmd.AssetID}, Limit: 1})
	if err != nil {
		h.log.Warn("texttracks.materialize: load asset for subtitle delivery failed",
			zap.String("asset_id", cmd.AssetID), zap.Error(err))
		return nil, nil
	}
	if len(assets) != 1 || assets[0] == nil {
		h.log.Warn("texttracks.materialize: asset not found for subtitle delivery",
			zap.String("asset_id", cmd.AssetID))
		return nil, nil
	}

	rep, err := h.backfill.MaterializeSubtitleArtifacts(
		deliveryCtx, assets[0], cmd.SourceLanguage, cmd.TargetLanguages, detail.TextTrackTranscript,
	)
	if err != nil {
		h.log.Warn("texttracks.materialize: subtitle artifact delivery failed",
			zap.String("asset_id", cmd.AssetID), zap.Error(err))
	}
	h.log.Info("texttracks.materialize.subtitles_delivered",
		zap.String("asset_id", cmd.AssetID),
		zap.Int("delivered", rep.Delivered),
		zap.Int("failed", len(rep.Failed)),
		// A language with text but no timing produces no artifact; it is
		// reported (not silently skipped) so "nine of ten files missing" is
		// visible in the job log.
		zap.Int("untimed", len(rep.UnTimed)),
		zap.Bool("skipped", rep.Skipped),
		zap.String("skip_reason", rep.SkipReason),
	)
	// Fail-soft stays the rule for partial deliveries (one language's upload
	// can fail while the other nine land). A delivery that produced NOTHING
	// while languages reported failures is not a success: reporting it as one
	// is the fake-availability this pipeline forbids, and the per-job retry is
	// what repairs it.
	if rep.Delivered == 0 && len(rep.Failed) > 0 {
		return &rep, fmt.Errorf(
			"texttracks.materialize: subtitle delivery produced no artifact for %q (%d language(s) failed)",
			cmd.AssetID, len(rep.Failed))
	}
	return &rep, nil
}

// containsTextKind reports whether kinds includes kind. Kept local and
// dependency-free: it is a predicate over the job payload, not a policy
// decision.
func containsTextKind(kinds []string, kind detail.TextTrackKind) bool {
	for _, k := range kinds {
		if detail.TextTrackKind(k) == kind {
			return true
		}
	}
	return false
}
