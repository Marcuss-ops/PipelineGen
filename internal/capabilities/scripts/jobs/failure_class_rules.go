// failure_class_rules.go — the ordered decision table behind
// classifyRunFailure (AC-03, 2026-12-24).
//
// ORDER MATTERS. failureRules is evaluated top-down; the first matching rule
// wins, exactly like the historical if-chain. A rule added above an existing
// one can shadow it. Every rule carries a unique Name so table tests and log
// lines can identify the fired rule.
package jobs

import (
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/mediapreflight"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// failureRule is one entry of the classifier table. A rule fires when every
// populated filter matches: Codes (exact, OR), CodePrefix, Stage (exact) and
// Anchors (case-insensitive substring, OR). Match is the escape hatch for
// predicates that need more than one field (stable-code registry, stage sets).
type failureRule struct {
	Name       string
	Codes      []string
	CodePrefix string
	Stage      string
	Anchors    []string
	Match      func(stage, code, rawMessage string) bool
	// Or marks the rules that historically used `||` between the code check
	// and the text anchors (code match OR anchor match). When Or is false all
	// populated filters must match (the switch-case shape).
	Or    bool
	Class job.FailureClass
}

var failureRules = []failureRule{
	{
		Name:    "media_coverage",
		Or:      true,
		Codes:   []string{"ASSET_CONTENT_MISMATCH", "MEDIA_LOCATION_HASH_MISMATCH", "TTS_DURATION_EXCEEDS_CLIP_SOURCE", "RENDER_FRAME_SHORTFALL", "SUBTITLE_EMPTY_FRAME_RANGE"},
		Anchors: []string{"tts_duration_exceeds_clip_source", "localized render variant covers"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:  "worker_incident",
		Codes: []string{"RENDER_PROGRESS_STALLED", "RENDER_ENDPOINT_UNAVAILABLE", "RENDER_NATIVE_TIMING_MISSING", "RENDER_DETAIL_MISSING", "RENDER_IPC_STALLED", "RENDER_PREPARED_STALL", "GPU_DRIVER_MISMATCH"},
		Class: job.FailureInfrastructure,
	},
	// Probe failures are HOST verdicts, not artifact verdicts. A killed or
	// timed-out ffprobe measured nothing about the bytes it was reading, so the
	// same artifact can certify on a host with more memory or a shorter scan.
	{
		Name:  "probe_host_verdict",
		Or:    true,
		Codes: []string{"OUTPUT_VALIDATION_UNAVAILABLE", "OUTPUT_PROBE_TIMEOUT"},
		Anchors: []string{
			"ffprobe exec: signal: killed", "signal: killed", "probe_timeout",
			"probe canceled", "probe cancelled", "independent output ffprobe failed",
		},
		Class: job.FailureInfrastructure,
	},
	// V28-02 asset integrity conflicts: the same asset identity was described
	// by two different physical certificates. Retrying the immutable durable
	// request cannot reconcile the bytes; stop and re-verify the digest.
	{
		Name:    "asset_integrity_conflict",
		Anchors: []string{"final_job asset integrity conflict", "conflicting physical metadata"},
		Class:   job.FailureDeterministic,
	},
	// Cross-code contract assertions: the output was validated against the
	// certified plan/audio and rejected. Same plan + same audio => same verdict.
	{
		Name:    "contract_assertion_rejected",
		Anchors: []string{"does not match certified", "exceeds timeline duration"},
		Class:   job.FailureDeterministic,
	},
	// READY transcript row but no usable timed cues: same asset and language
	// produce the same verdict on every attempt.
	{
		Name:    "source_subtitles_unusable",
		Anchors: []string{"has no usable timed cues", "source_subtitles_unusable", "carry prompt/brief text"},
		Class:   job.FailureDeterministic,
	},
	// Certified master shorter than the declared minimum: the text is immutable
	// across attempts, so a retry re-renders the same short video.
	{
		Name:    "duration_shortfall_at_runtime",
		Anchors: []string{"duration_shortfall_at_runtime"},
		Class:   job.FailureDeterministic,
	},
	// Word-budget failures are emitted as a stable typed code by deriveErrorCode.
	{
		Name:       "word_budget_or_editorial_code",
		Or:         true,
		Codes:      []string{"WORD_BUDGET_FAILED"},
		CodePrefix: "EDITORIAL_",
		Class:      job.FailureDeterministic,
	},
	// 2026-12-22 job-failure wave (typed codes + historical text anchors).
	// SL-12: a deterministic short-scene verdict must not be retried as a
	// provider timeout after the runner repaired it twice.
	{
		Name:    "script_scene_text_invalid",
		Or:      true,
		Codes:   []string{"SCRIPT_SCENE_TEXT_INVALID"},
		Anchors: []string{"SCRIPT_SCENE_TEXT_INVALID"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "visual_source_duration_unverified",
		Or:      true,
		Codes:   []string{"VISUAL_SOURCE_DURATION_UNVERIFIED"},
		Anchors: []string{"visual_source_duration_unverified"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "frozen_plan_changed",
		Or:      true,
		Codes:   []string{"FROZEN_PLAN_CHANGED"},
		Anchors: []string{"frozen plan changed"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "source_frame_grid_mismatch",
		Or:      true,
		Codes:   []string{"SOURCE_FRAME_GRID_MISMATCH"},
		Anchors: []string{"align final_job source windows", " frames from asset ", "which carries"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "remote_job_cancelled",
		Or:      true,
		Codes:   []string{"REMOTE_JOB_CANCELLED"},
		Anchors: []string{"cancelled by job owner", "canceled by job owner", "ended cancelled", "ended canceled"},
		Class:   job.FailureRemoteCancelled,
	},
	{
		Name:    "asset_not_registered",
		Or:      true,
		Codes:   []string{"ASSET_NOT_REGISTERED"},
		Anchors: []string{"is not admitted", "asset_not_registered"},
		Class:   job.FailureDeterministic,
	},
	// VS-13/14/15 stable codes are owned by mediapreflight.StableCodes.
	{
		Name: "mediapreflight_stable_code",
		Match: func(stage, code, raw string) bool {
			return mediapreflight.StableCodeIn(code+" "+raw) != ""
		},
		Class: job.FailureDeterministic,
	},
	// TR-13: the final job asked for a clip-only scene whose certified
	// rendered clip was never produced. The payload is incomplete, not the
	// remote runtime; retrying repeats the same PUBLISHING_DOCUMENTS verdict.
	{
		Name: "clip_only_scene_without_certified_render",
		Anchors: []string{
			"has no certified rendered clip for language", "phrase-only fallback did not apply",
		},
		Class: job.FailureDeterministic,
	},
	// TR-12: an empty motion pool for an explicitly requested family is a
	// deterministic contract drift between the payload and the registry, not
	// a transient provider failure.
	{
		Name: "phrase_motion_family_empty",
		Anchors: []string{
			"invalid canvas.phrase_motion_family", "no motion in the supplied pool matches requested family",
		},
		Class: job.FailureConfiguration,
	},
	{
		Name:  "certification_or_preflight_code",
		Codes: []string{"EMPTY_RESULT", "SEMANTIC_CERTIFICATION_FAILED", "DOCUMENT_FAILED", "IMAGE_PREFLIGHT_FAILED"},
		Class: job.FailureDeterministic,
	},
	{
		Name:    "generating_scene_text_barrier",
		Codes:   []string{"GENERATING_SCENE_TEXT_FAILED"},
		Anchors: []string{"committed scenes", "expected ", "got "},
		Class:   job.FailureDeterministic,
	},
	// r8 (2026-12-09): Master answered HTTP 404 job_not_found while the run was
	// polling a job it had already accepted. Retryable with the SAME key.
	{
		Name:    "publishing_documents_remote_not_found",
		Codes:   []string{"PUBLISHING_DOCUMENTS_FAILED"},
		Anchors: []string{"job_not_found", "does not match any known creator forwarding"},
		Class:   job.FailureRemoteNotFound,
	},
	{
		Name:    "publishing_documents_window_layout",
		Codes:   []string{"PUBLISHING_DOCUMENTS_FAILED"},
		Anchors: []string{"cannot fit", "non-overlapping", "does not fit"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "publishing_documents_capability_drift",
		Codes:   []string{"PUBLISHING_DOCUMENTS_FAILED"},
		Anchors: []string{"invalid_runtime_assets", "stock window preparation capability is unavailable", "capability is unavailable"},
		Class:   job.FailureConfiguration,
	},
	{
		Name:    "localized_render_duplicate_scene",
		Codes:   []string{"LOCALIZED_RENDER_ENQUEUE_FAILED"},
		Anchors: []string{"duplicate scene id", "invalid plan", "unknown, retired"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "localized_render_ipc_down",
		Codes:   []string{"LOCALIZED_RENDER_ENQUEUE_FAILED"},
		Anchors: []string{"ipc dial", "dial unix", "connection refused"},
		Class:   job.FailureInfrastructure,
	},
	{
		Name:    "enqueue_context_cancelled",
		Codes:   []string{"ENQUEUE_FAILED"},
		Anchors: []string{"context canceled", "context cancelled"},
		Class:   job.FailureDeadline,
	},
	{
		Name:    "enqueue_plan_compilation",
		Codes:   []string{"ENQUEUE_FAILED"},
		Anchors: []string{"plan compilation failed", "invalid plan", "unknown, retired", "compile v2", "seal:"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "enqueue_missing_certified_artifact",
		Codes:   []string{"ENQUEUE_FAILED"},
		Anchors: []string{"has no certified rendered clip", "requires preset_id", "STOCK_BINDING_LOST"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "enqueue_renderer_socket_absent",
		Codes:   []string{"ENQUEUE_FAILED"},
		Anchors: []string{"ipc dial", "dial unix", "connection refused"},
		Class:   job.FailureInfrastructure,
	},
	// TR-14: a cancellation is a terminal remote intent. Do not classify it
	// as a retryable provider error just because the generic overlay rule also
	// matches the word "render". A missing reason is itself the diagnosis.
	{
		Name:  "render_cancelled_reason_missing",
		Codes: []string{"RENDER_CANCELLED_REASON_MISSING"},
		Anchors: []string{
			"cancelled: unknown reason", "render job cancelled: unknown reason",
		},
		Or:    true,
		Class: job.FailureRemoteCancelled,
	},
	{
		Name: "render_cancelled_explicit",
		Anchors: []string{
			"cancelled: operator", "cancelled: watchdog", "explicit stop",
			"cancel_requested", "cancelled by operator",
		},
		Class: job.FailureRemoteCancelled,
	},
	{
		Name:    "enqueue_render_job_failed",
		Codes:   []string{"ENQUEUE_FAILED"},
		Anchors: []string{"render job failed", "render overlay item"},
		Class:   job.FailureProvider,
	},
	{
		Name:    "translation_no_provider",
		Codes:   []string{"TRANSLATION_FAILED"},
		Anchors: []string{"no provider available"},
		Class:   job.FailureConfiguration,
	},
	{
		Name:    "text_generation_circuit_breaker",
		Codes:   []string{"TEXT_GENERATION_FAILED"},
		Anchors: []string{"circuit breaker"},
		Class:   job.FailureProvider,
	},
	{
		Name:    "localized_render_repeated_stall",
		Or:      true, // the typed code alone is sufficient; the message is optional
		Codes:   []string{"LOCALIZED_RENDER_REPEATED_STALL"},
		Anchors: []string{"localized_render_repeated_stall", "repeated_stall_skipped"},
		Class:   job.FailureDeterministic,
	},
	{
		Name:    "text_generation_no_model",
		Codes:   []string{"TEXT_GENERATION_FAILED"},
		Anchors: []string{"all models ski", "no model", "model not available"},
		Class:   job.FailureConfiguration,
	},
	{
		Name:  "remote_capability_probe_unavailable",
		Codes: []string{"REMOTE_CAPABILITY_PROBE_UNAVAILABLE"},
		Class: job.FailureInfrastructure,
	},
	{
		Name:  "remote_capability_missing",
		Codes: []string{"REMOTE_CAPABILITY_MISSING"},
		Class: job.FailureConfiguration,
	},
	{
		Name:  "provider_unavailable_or_timeout",
		Codes: []string{"PROVIDER_UNAVAILABLE", "PROVIDER_TIMEOUT"},
		Class: job.FailureProvider,
	},
	{
		Name:  "output_probe_timeout",
		Codes: []string{"OUTPUT_PROBE_TIMEOUT"},
		Class: job.FailureInfrastructure,
	},
	{
		Name:  "audio_compile_cancelled",
		Codes: []string{"AUDIO_COMPILE_CANCELLED", "COMPILING_AUDIO_CANCELLED"},
		Class: job.FailureDeadline,
	},
	{
		Name:  "voiceover_or_packet_copy",
		Codes: []string{"VOICEOVER_FAILED", "PACKET_COPY_FAILED"},
		Class: job.FailureProvider,
	},
	{
		Name:    "compiling_audio_context",
		Codes:   []string{"COMPILING_AUDIO_FAILED"},
		Anchors: []string{"context canceled", "context deadline"},
		Class:   job.FailureDeadline,
	},
	{
		Name:  "no_error_code_orphaned_worker",
		Codes: []string{"NO_ERROR_CODE"},
		Match: func(stage, code, raw string) bool {
			return stage == "UNKNOWN_STAGE" || stage == "FAILED"
		},
		Class: job.FailureInfrastructure,
	},
	{
		Name:    "generic_context_deadline",
		Anchors: []string{"context deadline exceeded", "context canceled"},
		Class:   job.FailureDeadline,
	},
}

// classifyRunFailure maps a durable-run failure onto its canonical class.
//
// Unknown is the default and is RETRYABLE: this classifier may only remove
// retries it can justify with a deterministic or configuration cause.
func classifyRunFailure(stage, code, message string) job.FailureClass {
	stage = strings.ToUpper(strings.TrimSpace(stage))
	code = strings.ToUpper(strings.TrimSpace(code))
	message, _, _ = strings.Cut(message, " (parallel render failures: ")
	msg := strings.ToLower(strings.TrimSpace(message))

	for _, r := range failureRules {
		if !ruleMatches(r, stage, code, msg, message) {
			continue
		}
		return r.Class
	}
	return job.FailureUnknown
}

func ruleMatches(r failureRule, stage, code, lowerMsg, rawMsg string) bool {
	if r.Or {
		codeHit := codeEqualsAny(r, code) ||
			(r.CodePrefix != "" && strings.HasPrefix(code, r.CodePrefix)) ||
			(r.Stage != "" && r.Stage == stage)
		anchorHit := len(r.Anchors) > 0 && anyAnchor(lowerMsg, r.Anchors)
		return codeHit || anchorHit
	}
	codeHit := codePartMatches(r, stage, code)
	anchorHit := len(r.Anchors) > 0 && anyAnchor(lowerMsg, r.Anchors)
	if !codeHit {
		return false
	}
	if len(r.Anchors) > 0 && !anchorHit {
		return false
	}
	if r.Match != nil && !r.Match(stage, code, rawMsg) {
		return false
	}
	return true
}

func codeEqualsAny(r failureRule, code string) bool {
	for _, c := range r.Codes {
		if c == code {
			return true
		}
	}
	return false
}

func codePartMatches(r failureRule, stage, code string) bool {
	if len(r.Codes) > 0 && !codeEqualsAny(r, code) {
		return false
	}
	if r.CodePrefix != "" && !strings.HasPrefix(code, r.CodePrefix) {
		return false
	}
	if r.Stage != "" && r.Stage != stage {
		return false
	}
	return true
}

func anyAnchor(lowerMsg string, anchors []string) bool {
	for _, a := range anchors {
		if strings.Contains(lowerMsg, a) {
			return true
		}
	}
	return false
}
