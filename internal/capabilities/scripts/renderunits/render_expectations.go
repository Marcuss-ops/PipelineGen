package renderunits

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ErrRendererNotWired is returned when a render-enabled request reaches the
// localized render fan-out without a configured enqueuer. The absent
// dependency is a composition error, not a transient render failure: retrying
// cannot fix it, and returning nil would hide the missing work until the run's
// final render-set gate.
var ErrRendererNotWired = errors.New("localized renderer is not wired")

// LocalizedRenderRequested reports whether the render spec asks for localized
// render work. A clip run may still be audio-only or timeline-only, in which
// case the fan-out is a no-op rather than a missing dependency.
func LocalizedRenderRequested(spec kernelscript.VideoRenderSpec) bool {
	return spec.Enabled || spec.OverlaysOnly
}

// RecordExpectations records the canonical render-unit promise when the local
// Chronon render lane is active. A render-enabled clip run with at least one
// expected unit fails closed here when the renderer is absent: the alternative
// is paying script/TTS/audio work for a run that can only end in
// INCOMPLETE_RENDER_SET. dispatchSealed disables the promise while the render
// dispatch is intentionally closed.
func RecordExpectations(req contract.GenerateRequest, scenes []contract.Scene, result *contract.GenerateResult, dispatchSealed, rendererWired bool) error {
	if req.Source.Type != kernelscript.SourceClips || !req.Render.Enabled {
		return nil
	}
	result.RenderMetrics = &contract.RenderMetrics{Concurrency: req.Render.RenderConcurrency}
	if dispatchSealed {
		return nil
	}
	expected := ExpectedRenderUnits(req, scenes)
	result.ExpectedRenderCount = expected
	result.RenderMetrics.Expected = expected
	if expected > 0 && !rendererWired {
		return ErrRendererNotWired
	}
	return nil
}

// RenderSetSatisfiesExpectation enforces the exact render-unit contract.
// Additional renders indicate a dispatch/planning mismatch and must not be
// silently certified as a complete run.
func RenderSetSatisfiesExpectation(expected, successful, failed int) bool {
	return successful == expected && failed == 0
}

// RenderIdentityKey is the artifact identity of one localized render unit:
// language, scene and clip. It is distinct from RenderUnitKey, which names a
// stage observation (scene/clip) because the observation carries the language
// in its own field. A fixed intro/outro can fan out several source clips under
// the same scene and language, so the clip id is part of this identity.
func RenderIdentityKey(sceneID string, language contract.Language, clipID string) string {
	return string(language) + "\x00" + sceneID + "\x00" + clipID
}

// DedupeLocalizedRenders keeps the newest receipt per render-unit identity
// (language, scene, clip) while preserving first-seen ordering, which is also
// the order used to assemble the final timeline.
func DedupeLocalizedRenders(renders []contract.LocalizedRenderResult) []contract.LocalizedRenderResult {
	if len(renders) < 2 {
		return renders
	}
	unique := make([]contract.LocalizedRenderResult, 0, len(renders))
	indices := make(map[string]int, len(renders))
	for _, rendered := range renders {
		key := RenderIdentityKey(rendered.SceneID, rendered.Language, rendered.ClipID)
		if index, ok := indices[key]; ok {
			unique[index] = rendered
			continue
		}
		indices[key] = len(unique)
		unique = append(unique, rendered)
	}
	return unique
}

// PruneCertifiedRenderFailures removes the failure receipts whose render unit
// is already certified by a successful receipt, then collapses the remaining
// failures to one entry per identity (last receipt wins).
//
// A resumed attempt appends failures from the attempt that failed; when a
// later attempt certifies the same unit, the old failure is stale evidence,
// not a missing render. Counting it made runs report
// "expected=67 successful=67 failed=4" and fail the exact render-set gate.
func PruneCertifiedRenderFailures(renders []contract.LocalizedRenderResult, failures []contract.LocalizedRenderFailure) []contract.LocalizedRenderFailure {
	if len(failures) == 0 {
		return failures
	}
	certified := make(map[string]struct{}, len(renders))
	for _, rendered := range renders {
		certified[RenderIdentityKey(rendered.SceneID, rendered.Language, rendered.ClipID)] = struct{}{}
	}
	pruned := make([]contract.LocalizedRenderFailure, 0, len(failures))
	indices := make(map[string]int, len(failures))
	for _, failure := range failures {
		key := RenderIdentityKey(failure.SceneID, failure.Language, failure.ClipID)
		if _, ok := certified[key]; ok {
			continue
		}
		if index, ok := indices[key]; ok {
			pruned[index] = failure
			continue
		}
		indices[key] = len(pruned)
		pruned = append(pruned, failure)
	}
	return pruned
}

// CertifyLocalizedRenderSet normalizes the receipt set and returns the counts
// the exact render-set gate must use. It is the SINGLE owner of that
// normalization: a success and a stale failure for the same unit cannot both
// survive, or every resumed attempt would report failed>0 after certifying the
// full matrix.
func CertifyLocalizedRenderSet(result *contract.GenerateResult) (int, int) {
	if result == nil {
		return 0, 0
	}
	result.LocalizedRenders = DedupeLocalizedRenders(result.LocalizedRenders)
	result.LocalizedRenderFailures = PruneCertifiedRenderFailures(result.LocalizedRenders, result.LocalizedRenderFailures)
	RecomputeLocalizedRenderMetrics(result)
	return len(result.LocalizedRenders), len(result.LocalizedRenderFailures)
}

// RenderFailureIDs formats the surviving failure identities for the
// INCOMPLETE_RENDER_SET diagnostic. Counting alone cannot distinguish a real
// missing unit from a stale receipt; the ids make the next investigation
// concrete. The list is capped so a pathological run cannot flood the error.
func RenderFailureIDs(failures []contract.LocalizedRenderFailure) string {
	if len(failures) == 0 {
		return "none"
	}
	const limit = 10
	parts := make([]string, 0, limit)
	for i, failure := range failures {
		if i >= limit {
			parts = append(parts, fmt.Sprintf("... (%d more)", len(failures)-limit))
			break
		}
		parts = append(parts, fmt.Sprintf("%s/%s/%s", failure.SceneID, failure.Language, failure.ClipID))
	}
	return strings.Join(parts, ",")
}

// RecomputeLocalizedRenderMetrics rebuilds the fan-out summary from the
// CERTIFIED set. Deduplication (resumed attempts, retried scenes) collapses
// LocalizedRenders to one receipt per (scene, clip, language) but the running
// accumulators kept every receipt the attempt produced, so the reported
// work_ms/wall_ms described renders that are not in the artifact set at all
// (2026-11-16 Obama runs: 35 cache-hit clips reported work_ms=1.351.641 and
// wall_ms=175.821 against 0,62 s of real spans). Recomputing at the single
// completion point makes the numbers describe the delivered clips.
func RecomputeLocalizedRenderMetrics(result *contract.GenerateResult) {
	if result == nil || result.RenderMetrics == nil {
		return
	}
	var work, queueWait int64
	var first, last time.Time
	for _, rendered := range result.LocalizedRenders {
		if rendered.WallMS > 0 {
			work += rendered.WallMS
		}
		if rendered.QueueWaitMS > 0 {
			queueWait += rendered.QueueWaitMS
		}
		if !rendered.StartedAt.IsZero() && (first.IsZero() || rendered.StartedAt.Before(first)) {
			first = rendered.StartedAt
		}
		if !rendered.FinishedAt.IsZero() && rendered.FinishedAt.After(last) {
			last = rendered.FinishedAt
		}
	}
	result.RenderMetrics.WorkMS = work
	result.RenderMetrics.QueueWaitMS = queueWait
	result.RenderFirstStartedAt = first
	result.RenderLastFinishedAt = last
	if !first.IsZero() && !last.IsZero() {
		result.RenderMetrics.WallMS = last.Sub(first).Milliseconds()
		return
	}
	result.RenderMetrics.WallMS = 0
}
