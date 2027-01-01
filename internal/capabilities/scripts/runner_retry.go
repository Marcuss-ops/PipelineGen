package scriptgeneration

import (
	"errors"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/mediapreflight"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/semanticplan"
	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
)

// ErrFinalAudioLocalArtifactMissing marks the one deterministic local-file
// failure that is recoverable by replaying the audio compile phase. The
// checkpoint resume path clears the stale reference before compiling again.
var ErrFinalAudioLocalArtifactMissing = errors.New("final audio local artifact missing")

// deriveErrorCode extracts a stable machine-readable error code from
// the error chain and the failing stage. Returns a canonical string
// suitable for persisting as GenerationRun.ErrorCode.
//
// P0 verdetto: error codes must be stable so clients (retry bots,
// dashboards, monitoring) can branch on them reliably.
func deriveErrorCode(err error, stage Stage) string {
	if err == nil {
		return string(stage) + "_FAILED"
	}
	var summary *renderFailureSummary
	if errors.As(err, &summary) {
		err = errors.Join(ErrLocalizedRenderFailure, summary.primary)
	}
	errStr, _, _ := strings.Cut(err.Error(), parallelFailureDelimiter)
	if errors.Is(err, renderqueue.ErrRenderQueueStalled) || strings.Contains(errStr, " stalled in frames ") {
		return "RENDER_PROGRESS_STALLED"
	}
	if strings.Contains(errStr, "ASS cue ") && strings.Contains(errStr, "zero/negative frame duration") {
		return "SUBTITLE_EMPTY_FRAME_RANGE"
	}
	if code := renderqueue.IncidentCode(errStr); code != "" {
		return code
	}
	if strings.Contains(errStr, "TTS_DURATION_EXCEEDS_CLIP_SOURCE") {
		return "TTS_DURATION_EXCEEDS_CLIP_SOURCE"
	}
	if strings.Contains(errStr, "localized render variant covers") {
		return "RENDER_FRAME_SHORTFALL"
	}

	// The four 2026-12-22 wave failures carry explicit stable identities.
	// errors.As follows wrapping, so a cancellation raised in the remotejob
	// adapter keeps its code through the Producer's final-job envelope.
	var stable stableFailureCoder
	if errors.As(err, &stable) {
		switch code := stable.StableFailureCode(); code {
		case "MEDIA_LOCATION_HASH_MISMATCH", "TTS_DURATION_EXCEEDS_CLIP_SOURCE", "VISUAL_SOURCE_DURATION_UNVERIFIED", "FROZEN_PLAN_CHANGED",
			"REMOTE_JOB_CANCELLED", "SOURCE_FRAME_GRID_MISMATCH",
			"LOCALIZED_RENDER_ENQUEUE_FAILED", "SCRIPT_SCENE_TEXT_INVALID":
			return code
		}
	}
	if code := mediapreflight.StableCodeIn(errStr); code != "" {
		return code
	}
	// Typed errors take precedence over message heuristics so the durable
	// error code remains stable even when provider details change.
	if errors.Is(err, ErrMediaPreflight) {
		return "MEDIA_PREFLIGHT_FAILED"
	}
	if strings.Contains(errStr, "REQUIRED_ENTITY_IMAGES_ZERO_ENTITIES") {
		return "REQUIRED_ENTITY_IMAGES_ZERO_ENTITIES"
	}
	if strings.Contains(errStr, "REQUIRED_ENTITY_IMAGES_MISSING_ASSET") {
		return "REQUIRED_ENTITY_IMAGES_MISSING_ASSET"
	}
	// A transient capability-probe outage (timeout/DNS/5xx) is retryable and
	// distinct from a deterministic missing capability.
	var probeUnavailable interface{ Code() string }
	if errors.As(err, &probeUnavailable) && probeUnavailable.Code() == "REMOTE_CAPABILITY_PROBE_UNAVAILABLE" {
		return "REMOTE_CAPABILITY_PROBE_UNAVAILABLE"
	}
	// A remote render that is still running is a DEFERRAL, not an incident: the
	// code is stable so a retry bot can tell "come back later" apart from a real
	// failure. It must precede the message heuristics below, which would
	// otherwise classify the wrapped transport timeout as PROVIDER_TIMEOUT.
	if errors.Is(err, ErrFinalJobPending) {
		return "REMOTE_RENDER_PENDING"
	}
	// A stale remote identity (canceled preparation, lease held elsewhere) is
	// recoverable ONLY by preparing a fresh one. The code is stable so a retry
	// bot can tell "this attempt will rotate the remote identity" apart from a
	// render failure, and dashboards can count identity rotations.
	if errors.Is(err, ErrFinalJobStaleReceipt) {
		return "REMOTE_JOB_STALE"
	}
	// A plan the Master refused is the producer's defect, not an identity
	// incident. The code is stable so a retry bot stops instead of rotating the
	// attempt and resubmitting the same plan.
	if errors.Is(err, ErrFinalJobInvalidPlan) {
		return "REMOTE_PLAN_REJECTED"
	}
	// A remote service missing a required capability is a configuration gap,
	// not a provider outage: replaying the same final plan cannot add the
	// capability. Keep the code stable so the retry gate and dashboards agree.
	if errors.Is(err, ErrFinalJobCapabilityMissing) {
		return "REMOTE_CAPABILITY_MISSING"
	}
	// A producer that offers bytes which do not hash to the content address it
	// named has violated its contract; retrying the same payload cannot repair
	// it. The code is stable so a retry bot stops instead of re-rendering.
	if errors.Is(err, kernelasset.ErrContentAddressMismatch) {
		return "ASSET_CONTENT_MISMATCH"
	}
	// A localized/fixed-media render failure is dispatched from the voiceover
	// phase but is not a TTS failure. Its own code keeps the ledger honest and
	// lets a retry bot distinguish a renderer/font/IPC defect from a provider
	// outage.
	if errors.Is(err, ErrLocalizedRenderFailure) {
		return "LOCALIZED_RENDER_FAILED"
	}
	// A fail-closed word-budget rejection is a deterministic editorial
	// verdict: retrying the same provider/payload cannot repair it by
	// transport luck. Keep a stable code for retry bots and dashboards.
	if errors.Is(err, scriptpkg.ErrWordBudgetExceeded) {
		return "WORD_BUDGET_FAILED"
	}
	var editorial interface{ Code() string }
	if errors.As(err, &editorial) && strings.HasPrefix(editorial.Code(), "EDITORIAL_") {
		return editorial.Code()
	}
	// A total image-provider outage is a preflight verdict, distinct from the
	// terminal certification failure. The stable code lets a retry bot wait
	// for the cooldown instead of treating the run as unrenderable content.
	if errors.Is(err, semanticplan.ErrImageProviderUnavailable) {
		return "IMAGE_PROVIDER_UNAVAILABLE"
	}

	// Check for known error patterns in the error message.
	// This is a lightweight heuristic; a future improvement could
	// use typed error interfaces (e.g. RetryableError, TransientError).
	switch {
	case containsAny(errStr, "INCOMPLETE_RENDER_SET"):
		return "INCOMPLETE_RENDER_SET"
	case containsAny(errStr, "is not admitted"):
		return "ASSET_NOT_REGISTERED"
	// The semantic certification verdict (CERTIFIED=false) is the most actionable
	// terminal class in the failure log — IMAGE FANOUT / CROSS-SCENE REUSE name
	// the exact fix — but the generic heuristics below could never see it: the
	// "render" substring inside the message routed it to ENQUEUE_FAILED, hiding
	// the editorial root cause under an infrastructure label. It must be
	// classified BEFORE those heuristics for the same reason the typed errors
	// above are.
	case containsAny(errStr, "CERTIFIED=false"):
		return "SEMANTIC_CERTIFICATION_FAILED"
	case containsAny(errStr, "context canceled", "context cancelled"):
		// A sibling cancellation is not a provider timeout; name it so the
		// class (FailureDeadline) and the code agree.
		if stage == StageCompilingAudio {
			return "COMPILING_AUDIO_CANCELLED"
		}
		return "AUDIO_COMPILE_CANCELLED"
	case containsAny(errStr, "independent output ffprobe failed", "probe_timeout", "ffprobe exec: signal: killed"):
		// A killed output probe measured nothing about the artifact; it must
		// not be reported as a provider timeout (and must not trigger a
		// re-render).
		return "OUTPUT_PROBE_TIMEOUT"
	case containsAny(errStr, "timeout", "deadline exceeded", "context deadline"):
		return "PROVIDER_TIMEOUT"
	// "not found" is deliberately ABSENT here. It is the one phrase that
	// appears in local, non-provider failures (a missing run row, a missing
	// artifact, a missing media file), and matching it reported those as a
	// provider outage: the retry bot then waited on a cooldown for a condition
	// no provider can cure, and dashboards counted local misses as incidents.
	// A provider that is genuinely unreachable says so ("connection refused",
	// "not configured", "not initialized"), and those phrases stay.
	case containsAny(errStr, "unavailable", "not configured", "not initialized", "connection refused"):
		return "PROVIDER_UNAVAILABLE"
	case containsAny(errStr, "invalid response", "malformed", "decode failed", "parse error"):
		return "PROVIDER_BAD_RESPONSE"
	case containsAny(errStr, "empty", "zero", "no scenes", "no results"):
		return "EMPTY_RESULT"
	case containsAny(errStr, "generate scene text failed"):
		return "TEXT_GENERATION_FAILED"
	case containsAny(errStr, "translate"):
		return "TRANSLATION_FAILED"
	case containsAny(errStr, "voiceover"):
		return "VOICEOVER_FAILED"
	case containsAny(errStr, "document", "upsert", "google doc"):
		return "DOCUMENT_FAILED"
	case containsAny(errStr, "enqueue", "render", "worker"):
		return "ENQUEUE_FAILED"
	default:
		return string(stage) + "_FAILED"
	}
}

// isPermanentMediaPreflightFailure reports a static VidRush registration
// failure that cannot be repaired by retrying within the same frozen runtime
// composition. Other preflight failures retain the normal retry policy.
func isPermanentMediaPreflightFailure(err error) bool {
	if errors.Is(err, ErrFinalJobReceiptCheckpoint) {
		return true
	}
	var preflightErr *MediaPreflightError
	if !errors.As(err, &preflightErr) || preflightErr == nil {
		return false
	}
	for _, failure := range preflightErr.Result.Failures {
		if failure.Category == "vidrush_provider" {
			return true
		}
	}
	return false
}

// containsAny reports whether s contains any of the substrings.
func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// runner_stable_failures.go — the four stable failure identities introduced by
// the 2026-12-22 job-failure wave.
//
// The codes are carried by typed errors with a StableFailureCode() method so
// deriveErrorCode can branch on errors.As without parsing prose. Historical
// rows still only have stage/code/message, so jobs.classifyRunFailure keeps a
// narrow text anchor for each code; that is a compatibility path, not the
// primary one.
//
// None of these errors implements retry.RetryableError: every one of them is
// terminal for the immutable durable attempt.

// stableFailureCoder is deliberately distinct from the repository's generic
// Code() interfaces. Only errors that opt into this method participate in the
// durable-run failure taxonomy.
type stableFailureCoder interface {
	StableFailureCode() string
}

type stableFailureSentinel struct{ code string }

func (e *stableFailureSentinel) Error() string { return e.code }
func (e *stableFailureSentinel) StableFailureCode() string {
	if e == nil {
		return ""
	}
	return e.code
}

var (
	// ErrVisualSourceDurationUnverified is raised when a narration-estimated
	// window has no certified physical duration for its clip. It is a source
	// certification verdict, not a TTS provider outage.
	ErrVisualSourceDurationUnverified error = &stableFailureSentinel{code: "VISUAL_SOURCE_DURATION_UNVERIFIED"}
	// ErrRemoteJobCancelled marks an explicit terminal cancellation of a remote
	// final job. The Producer must not prepare a new identity without a new
	// caller intent.
	ErrRemoteJobCancelled error = &stableFailureSentinel{code: "REMOTE_JOB_CANCELLED"}
)
