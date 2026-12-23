// Package jobs — failure_class.go: the ONE classifier for durable-run failures.
//
// The rules below are derived from the measured taxonomy of the 2026-11-17..20
// window (135 failed job docs, grouped by stage/code/message). They exist for
// one decision only: does a new attempt have any chance of a different outcome?
//
// The durable request is immutable across attempts by construction
// (buildDurableRunRequest returns the persisted run.Request, never a rebuilt
// envelope), so a contract failure CANNOT change on retry. That is why the
// deterministic classes are allowed to skip the run's scheduled retry instead
// of replaying it.
//
// Rules stay narrow and message-anchored on purpose: a code alone is too coarse
// (ENQUEUE_FAILED covers both "invalid overlay plan" and "overlay render
// failed"), and an over-broad rule would turn a transient provider outage into
// a permanent failure.
package jobs

import (
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/mediapreflight"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// classifyRunFailure maps a durable-run failure onto its canonical class.
//
// Unknown is the default and is RETRYABLE: this classifier may only remove
// retries it can justify with a deterministic or configuration cause.
func classifyRunFailure(stage, code, message string) job.FailureClass {
	stage = strings.ToUpper(strings.TrimSpace(stage))
	code = strings.ToUpper(strings.TrimSpace(code))
	msg := strings.ToLower(strings.TrimSpace(message))
	has := func(needles ...string) bool {
		for _, needle := range needles {
			if strings.Contains(msg, needle) {
				return true
			}
		}
		return false
	}

	// Probe failures are HOST verdicts, not artifact verdicts. A killed or
	// timed-out ffprobe measured nothing about the bytes it was reading, so the
	// same artifact can certify on a host with more memory or a shorter scan.
	// The 2026-12-08 v6 render was a valid 31-minute MP4 whose final probe was
	// SIGKILLed after the artifact had already been uploaded; classifying it as
	// a contract failure spent the retry budget on a render that had succeeded.
	if code == "OUTPUT_VALIDATION_UNAVAILABLE" || code == "OUTPUT_PROBE_TIMEOUT" ||
		has("ffprobe exec: signal: killed", "signal: killed", "probe_timeout", "probe canceled", "probe cancelled",
			"independent output ffprobe failed") {
		return job.FailureInfrastructure
	}

	// V28-02 asset integrity conflicts: the same asset identity was described
	// by two different physical certificates. Retrying the immutable durable
	// request cannot reconcile the bytes; stop and re-verify the digest.
	if has("final_job asset integrity conflict", "conflicting physical metadata") {
		return job.FailureDeterministic
	}

	// Cross-code contract assertions: the output was validated against the
	// certified plan/audio and rejected. Same plan + same audio => same verdict.
	if has("does not match certified", "exceeds timeline duration") {
		return job.FailureDeterministic
	}

	// The source asset has a READY transcript row but no usable timed cues
	// (prompt/brief text persisted as a transcript, or a track whose cues were
	// never materialized). The same asset and language produce the same verdict
	// on every attempt: job_1796817193511570337_bdbe47cf spent 25.3 minutes and
	// died at 83% on this, and two more attempts would have repeated it verbatim.
	if has("has no usable timed cues", "source_subtitles_unusable", "carry prompt/brief text") {
		return job.FailureDeterministic
	}

	// The certified master is shorter than the declared minimum: the text that
	// produced it is immutable across attempts, so a retry re-renders the same
	// short video. Refusing early is the whole point of the runtime guard.
	if has("duration_shortfall_at_runtime") {
		return job.FailureDeterministic
	}

	// Word-budget failures are emitted as a stable typed code by deriveErrorCode.
	// The payload and generated text are already fixed for this durable run, so
	// retrying the same request cannot bring the word count inside its bounds.
	// Without this case the code fell through to Unknown and consumed provider
	// retries even though no provider call could change the measured text.
	if code == "WORD_BUDGET_FAILED" || strings.HasPrefix(code, "EDITORIAL_") {
		return job.FailureDeterministic
	}

	// 2026-12-22 job-failure wave. The first four cases are the typed codes
	// emitted by deriveErrorCode; the text anchors keep the 11 historical rows
	// (which only carry stage/code/message) classifiable without a replay.
	if code == "VISUAL_SOURCE_DURATION_UNVERIFIED" || has("visual_source_duration_unverified") {
		return job.FailureDeterministic
	}
	if code == "FROZEN_PLAN_CHANGED" || has("frozen plan changed") {
		return job.FailureDeterministic
	}
	if code == "SOURCE_FRAME_GRID_MISMATCH" || has("align final_job source windows", " frames from asset ", "which carries") {
		return job.FailureDeterministic
	}
	if code == "REMOTE_JOB_CANCELLED" || has("cancelled by job owner", "canceled by job owner", "ended cancelled", "ended canceled") {
		return job.FailureRemoteCancelled
	}

	if code == "ASSET_NOT_REGISTERED" || has("is not admitted", "asset_not_registered") {
		return job.FailureDeterministic
	}

	// VS-13/14/15 stable codes are owned by mediapreflight.StableCodes, the
	// same list deriveErrorCode uses. One list, one verdict.
	if mediapreflight.StableCodeIn(code+" "+message) != "" {
		return job.FailureDeterministic
	}

	switch code {
	case "EMPTY_RESULT", "SEMANTIC_CERTIFICATION_FAILED", "DOCUMENT_FAILED", "IMAGE_PREFLIGHT_FAILED":
		// Certification/contract: the same inputs produce the same verdict.
		return job.FailureDeterministic
	case "GENERATING_SCENE_TEXT_FAILED":
		if has("committed scenes", "expected ", "got ") {
			// Barrier mismatch (expected N committed scenes, got M): deterministic
			// on the same scene set.
			return job.FailureDeterministic
		}
	case "PUBLISHING_DOCUMENTS_FAILED":
		// r8 (2026-12-09): the Master answered HTTP 404 `job_not_found`
		// ("job_id does not match any known creator forwarding") while the run
		// was polling a job it had already accepted. The render was complete;
		// only the remote identity was lost. Classifying it as `unknown` did
		// not stop attempt 1/3 from becoming FAILED, and the operator paid a
		// second full render. This is retryable with the SAME idempotency key.
		if has("job_not_found", "does not match any known creator forwarding") {
			return job.FailureRemoteNotFound
		}
		if has("cannot fit", "non-overlapping", "does not fit") {
			// Writer window validation: the plan cannot be laid out. Detected
			// after the render, but still deterministic.
			return job.FailureDeterministic
		}
		if has("invalid_runtime_assets", "stock window preparation capability is unavailable", "capability is unavailable") {
			// Remote FINALIZE capability drift: the same plan cannot succeed on
			// this service version. Retrying the durable job only burns another
			// full render; surface it as a configuration gap, not a provider
			// outage.
			return job.FailureConfiguration
		}
	case "LOCALIZED_RENDER_ENQUEUE_FAILED":
		// A duplicate scene id is a deterministic projection defect: another
		// attempt of the same plan would reproduce the same duplicate.
		if has("duplicate scene id", "invalid plan", "unknown, retired") {
			return job.FailureDeterministic
		}
		if has("ipc dial", "dial unix", "connection refused") {
			return job.FailureInfrastructure
		}
	case "ENQUEUE_FAILED":
		if has("context canceled", "context cancelled") {
			return job.FailureDeadline
		}
		if has("plan compilation failed", "invalid plan", "unknown, retired", "compile v2", "seal:") {
			return job.FailureDeterministic
		}
		if has("has no certified rendered clip", "requires preset_id", "STOCK_BINDING_LOST") {
			// The compiled plan references an artifact/preset the plan itself
			// should have produced: deterministic on the same plan.
			return job.FailureDeterministic
		}
		if has("ipc dial", "dial unix", "connection refused") {
			// Renderer socket absent: the host lost its daemon, not the input.
			return job.FailureInfrastructure
		}
		if has("render job failed", "render overlay item") {
			return job.FailureProvider
		}
	case "TRANSLATION_FAILED":
		if has("no provider available") {
			return job.FailureConfiguration
		}
	case "TEXT_GENERATION_FAILED":
		if has("circuit breaker") {
			// The Ollama breaker is a 15 s per-model cooldown that opens after
			// three failed calls on one worker; an open breaker means "no model
			// was even asked", not "no model can serve this request". Treating
			// it as configuration killed en/fr/pl of the r18 multilingual suite
			// at attempt 1/3 one second after submit, while the identical it
			// payload succeeded nine minutes later on another worker.
			return job.FailureProvider
		}
		if has("all models ski", "no model", "model not available") {
			return job.FailureConfiguration
		}
	case "REMOTE_CAPABILITY_PROBE_UNAVAILABLE":
		// Transport fault reading the Master capability inventory (timeout,
		// DNS, 5xx): retryable, never a configuration gap.
		return job.FailureInfrastructure
	case "REMOTE_CAPABILITY_MISSING":
		// The remote service version, not the payload, is the cause. No retry
		// of the same durable request can repair it.
		return job.FailureConfiguration
	case "PROVIDER_UNAVAILABLE", "PROVIDER_TIMEOUT":
		return job.FailureProvider
	case "OUTPUT_PROBE_TIMEOUT":
		// Probe-host verdict, never a provider or artifact verdict.
		return job.FailureInfrastructure
	case "AUDIO_COMPILE_CANCELLED", "COMPILING_AUDIO_CANCELLED":
		return job.FailureDeadline
	case "VOICEOVER_FAILED", "PACKET_COPY_FAILED":
		// TTS circuit breaker / assembly transport: worth another attempt.
		return job.FailureProvider
	case "COMPILING_AUDIO_FAILED":
		if has("context canceled", "context deadline") {
			return job.FailureDeadline
		}
	case "NO_ERROR_CODE":
		if stage == "UNKNOWN_STAGE" || stage == "FAILED" {
			// A run left RUNNING with no error recorded is an orphaned worker,
			// not a contract verdict.
			return job.FailureInfrastructure
		}
	}

	if has("context deadline exceeded", "context canceled") {
		return job.FailureDeadline
	}
	return job.FailureUnknown
}
