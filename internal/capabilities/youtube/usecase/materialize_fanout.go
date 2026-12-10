// Package usecase — materialize_fanout.go: the post-commit multilingual
// fan-out seam for the direct YouTube extraction path.
//
// POSTGRES-MEDIA-CUTOVER follow-up (September 2026).
//
// The canonical pipeline today is:
//
//	YouTube URL → cut → transcript (5-priority chain) → Drive →
//	CommitClipTextAndIndexEvent (clip + tracks + cues + PG outbox)
//	  → asset.index.requested → PostgresIndexWorker → media_embeddings
//
// Everything above is correct, but it stops there: the clip ends up with
// exactly the languages the acquisition chain happened to produce (usually
// other languages from the post-publish fan-out their finalizers call.
// The YouTube per-segment pipeline commits through
// localized.LocalizedClipWriter directly and never reached
// MaterializeFanOut, so "download a new YouTube clip" did NOT automatically
// produce the configured translation set.
//
// This file is that missing edge. It runs strictly AFTER the atomic commit
// succeeds, so it can never schedule translation work for a clip that was
// not persisted.
//
// godlike/06 SSOT: the enqueue decision (materialize vs. acquire) and the
// job payload construction stay in texttracks.MaterializeFanOut; this file
// only maps the committed bundle onto that helper's contract.
package usecase

import (
	"context"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// enqueueMaterializeFanOut schedules multilingual materialization for a clip
// whose atomic commit just succeeded.
//
// godlike/06 SSOT: the enqueue decision (materialize vs. acquire), the "und"
// language fallback and the source-text hash computation live in
// texttracks.MaterializeFanOut.EnqueueCommittedClip
// (capabilities/assets/texttracks/fanout_commit.go) — the SAME mapping the
// Register commit route uses, so the two producers cannot drift. This file
// only maps the committed bundle onto that seam.
//
// Contract:
//   - nil fan-out port (test fixtures, minimal compositions, media-disabled
//     deployments) → silent no-op, exactly the pre-change behaviour.
//   - a committed source transcript → materialize job carrying the persisted
//     track's language + text (the helper recomputes the canonical
//     detail.TextHash the persistence layer wrote, which the materializer
//     re-reads and fails closed on).
//   - a clip committed WITHOUT a transcript → the canonical acquisition
//     chain (payload → DB → YouTube manual → YouTube auto → Whisper) is
//     scheduled before translation.
//
// Scheduling failures are logged by the helper, never propagated: the clip is
// already durably committed, and turning a broker hiccup into an extraction
// failure would report a successful commit as failed. The fan-out is
// recoverable via the backfill CLI.
func (u *ProcessYouTubeSegmentUseCase) enqueueMaterializeFanOut(
	ctx context.Context,
	clipID string,
	bundle *detail.ResolvedTextBundle,
) {
	if u == nil || u.media.MaterializeFanOut == nil || clipID == "" {
		return
	}
	sourceLanguage, plainText := "", ""
	if bundle != nil && !bundle.IsEmpty() {
		sourceLanguage, plainText = bundle.LanguageCode, bundle.PlainText
	}
	u.media.MaterializeFanOut.EnqueueCommittedClip(ctx, clipID, sourceLanguage, plainText)
}

// scheduleMaterialize routes one committed clip either to the per-source
// collector (batched extraction) or to the historical immediate per-clip
// enqueue (single-segment runs and producers without a batch).
func (u *ProcessYouTubeSegmentUseCase) scheduleMaterialize(
	ctx context.Context,
	batch youtubetypes.MaterializeBatchSink,
	clipID string,
	bundle *detail.ResolvedTextBundle,
) {
	if clipID == "" {
		return
	}
	if batch != nil {
		sourceLanguage, plainText := "", ""
		if bundle != nil && !bundle.IsEmpty() {
			sourceLanguage, plainText = bundle.LanguageCode, bundle.PlainText
		}
		batch.Add(clipID, sourceLanguage, plainText)
		return
	}
	u.enqueueMaterializeFanOut(ctx, clipID, bundle)
}

// WithMaterializeFanOut late-binds the canonical post-commit fan-out onto
// the per-segment pipeline.
//
// Late binding is required because the fan-out helper needs the jobs broker,
// which the composition root assembles AFTER the domain bundle (and therefore
// after this use case) exists. wireLateBindings calls this once at boot, before
// finalizers already use (AssetTxFinalizer.WithFanOut).
//
// nil-safe: a nil port, a nil service, or a service built without the
// per-segment pipeline is an observable no-op rather than a panic.
func (s *Service) WithMaterializeFanOut(port MaterializeFanOutPort) {
	if s == nil {
		return
	}
	if s.processSeg != nil {
		s.processSeg.media.MaterializeFanOut = port
	}
	// Defensive: the extraction orchestrator may hold its own reference in a
	// non-production composition. In production both point at the SAME use
	// case, so this is a no-op there.
	if s.extraction != nil && s.extraction.processSeg != nil && s.extraction.processSeg != s.processSeg {
		s.extraction.processSeg.media.MaterializeFanOut = port
	}
}
