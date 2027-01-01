// Package jobs — failure_class_test.go pins the taxonomy against the REAL
// failure messages measured in the 2026-11-17..20 window. Each case is a
// message copied from ops/jobs, so a future change to the classifier has to
// argue with production text, not with synthetic strings.
package jobs

import (
	"errors"
	"strings"
	"testing"
	"time"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

func TestClassifyRunFailure_MeasuredMessages(t *testing.T) {
	cases := []struct {
		name    string
		stage   string
		code    string
		message string
		want    job.FailureClass
	}{
		{
			name:    "invalid overlay plan is a contract verdict",
			stage:   "COMPILING_AUDIO",
			code:    "ENQUEUE_FAILED",
			message: "overlay plan compilation failed: overlay plan: compile v2: semantic-engine editorial plan worker: editorial plan: invalid plan.items.text-phrase-rise: window [38592000,685...",
			want:    job.FailureDeterministic,
		},
		{
			name:    "unknown retired motion is a contract verdict",
			stage:   "COMPILING_AUDIO",
			code:    "DOCUMENT_FAILED",
			message: `overlay plan: item "text-phrase-reveal__x": motion "text_phrase_reveal" is unknown, retired, renderer-unsupported`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "remote stock window capability is a configuration gap",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: `remote final job: invalid_runtime_assets: stock window preparation capability is unavailable`,
			want:    job.FailureConfiguration,
		},
		{
			name:    "lost remote forwarding is retryable, not a contract verdict",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: `generate job handler: durable run failed: run=run_dab9fce5 status=FAILED stage=PUBLISHING_DOCUMENTS run attempt 1/3 code=PUBLISHING_DOCUMENTS_FAILED message=remote final job: poll remote job job_7470ab38b28afb3a: HTTP 404: {"error":"job_not_found","message":"job_id does not match any known creator forwarding","ok":false} (class=unknown stage=PUBLISHING_DOCUMENTS)`,
			want:    job.FailureRemoteNotFound,
		},
		{
			name:    "asset physical certificate conflict is an integrity verdict",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: `remote final job: final_job asset integrity conflict: asset "clip-336" conflicting physical metadata frame_count: 168 vs 336`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "non-overlapping writer window is a contract verdict",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: `remote final job: final_job overlay "typewriter-word-step-short__x" cannot fit a non-overlapping 38-frame window in scene "scene-01"`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "empty certified pool is a contract verdict",
			stage:   "COMPILING_AUDIO",
			code:    "EMPTY_RESULT",
			message: "overlay plan: compile v2: editorial plan: invalid canvas.entity_image_motions: a non-empty certified pool is required when an entity image",
			want:    job.FailureDeterministic,
		},
		{
			name:    "semantic certification shortfall is a contract verdict",
			stage:   "GENERATING_SCENE_TEXT",
			code:    "SEMANTIC_CERTIFICATION_FAILED",
			message: "vidrush semantic certification failed: CERTIFIED=false (IMAGE FANOUT: images available = 0, target at least 2)",
			want:    job.FailureDeterministic,
		},
		{
			name:    "scene barrier mismatch is a contract verdict",
			stage:   "GENERATING_SCENE_TEXT",
			code:    "GENERATING_SCENE_TEXT_FAILED",
			message: "vidrush barrier: expected 5 committed scenes, got 7 (extra indexes [5 6])",
			want:    job.FailureDeterministic,
		},
		{
			name:    "published scene shorter than certified audio is a contract verdict",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: "remote final job: final_job scene duration 261992ms does not match certified final audio 266292ms",
			want:    job.FailureDeterministic,
		},
		{
			name:    "audio longer than the timeline is a contract verdict",
			stage:   "COMPILING_AUDIO",
			code:    "COMPILING_AUDIO_FAILED",
			message: "editing timeline preflight failed: editing timeline: audio duration 266292000 exceeds timeline duration 250000000",
			want:    job.FailureDeterministic,
		},
		{
			name:    "a measured master shorter than the minimum is deterministic",
			stage:   "COMPILING_AUDIO",
			code:    "COMPILING_AUDIO_FAILED",
			message: "DURATION_SHORTFALL_AT_RUNTIME: certified audio is 330.0s but min_duration_ms=1620.0s (1290.0s short). Publication refused",
			want:    job.FailureDeterministic,
		},
		{
			name:    "word budget rejection is deterministic across durable retries",
			stage:   "GENERATING_SCENE_TEXT",
			code:    "WORD_BUDGET_FAILED",
			message: "script word budget: scene-01 generated 214 words, allowed 120..180",
			want:    job.FailureDeterministic,
		},
		{
			name:    "measured editorial budget rejection is deterministic",
			stage:   "COMPILING_AUDIO",
			code:    "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE",
			message: "EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE measured final epilogue voiceover 0.0min, want 3.0-4.5min for this duration",
			want:    job.FailureDeterministic,
		},
		{
			name:    "unusable timed cues are a source defect, not a transient render failure",
			stage:   "RENDERING_VIDEO",
			code:    "RENDERING_FAILED",
			message: `localized render failed fixed-media localized render scene hook-ris-02 clip yt_gM_7UnW1YZw_220_228_v1 language it failed: localized render: original subtitle track for "yt_gM_7UnW1YZw_220_228_v1" has no usable timed cues`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "plan references a clip it never certified",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "ENQUEUE_FAILED",
			message: `remote final job: final_job clip-only scene "scene-01" has no certified rendered clip for item "x"`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "missing renderer socket is infrastructure",
			stage:   "COMPILING_AUDIO",
			code:    "ENQUEUE_FAILED",
			message: "render job run_x failed: processor: render: ipc dial /run/chronon3d-b/chronon.sock: connect: connection refused",
			want:    job.FailureInfrastructure,
		},
		{
			name:    "missing translation provider is a configuration gap",
			stage:   "GENERATING_SCENE_TEXT",
			code:    "TRANSLATION_FAILED",
			message: "scene ready downstream failed: translate ready scene scene-01 to de: translation: no provider available for it->de",
			want:    job.FailureConfiguration,
		},
		{
			name:    "no warmable model is a configuration gap",
			stage:   "GENERATING_SCENE_TEXT",
			code:    "TEXT_GENERATION_FAILED",
			message: "engine: ollama generation failed: script generation failed: all models skipped",
			want:    job.FailureConfiguration,
		},
		{
			// r18 multilingual: the breaker was open in the worker that claimed
			// en/fr/pl, so the run failed in 0 s without a request. It is a 15 s
			// cooldown, not a configuration verdict: it must keep its retries.
			name:    "an open ollama circuit breaker is transient",
			stage:   "GENERATING_SCENE_TEXT",
			code:    "TEXT_GENERATION_FAILED",
			message: "scenetext: segment 0 generate failed: engine: ollama generation failed: script generation failed: all models skipped by circuit breaker",
			want:    job.FailureProvider,
		},
		{
			name:    "provider timeout is transient",
			stage:   "GENERATING_SCENE_TEXT",
			code:    "PROVIDER_TIMEOUT",
			message: "geocode grounded place: nominatim: request: context deadline exceeded (Client.Timeout exceeded)",
			want:    job.FailureProvider,
		},
		{
			name:    "render provider failure is transient",
			stage:   "COMPILING_AUDIO",
			code:    "PROVIDER_UNAVAILABLE",
			message: `overlay render for it failed: render overlay item "air-rise-type-on__x": render job failed`,
			want:    job.FailureProvider,
		},
		{
			name:    "tts circuit breaker is transient",
			stage:   "GENERATING_VOICEOVERS",
			code:    "VOICEOVER_FAILED",
			message: "voiceover TTS circuit breaker is open",
			want:    job.FailureProvider,
		},
		{
			name:    "cancelled audio compile is a deadline",
			stage:   "COMPILING_AUDIO",
			code:    "COMPILING_AUDIO_FAILED",
			message: "context canceled",
			want:    job.FailureDeadline,
		},
		{
			name:    "orphaned running run is infrastructure",
			stage:   "UNKNOWN_STAGE",
			code:    "NO_ERROR_CODE",
			message: "no error message recorded",
			want:    job.FailureInfrastructure,
		},
		{
			// 2026-12-08 v6: the artifact was a valid 31-minute MP4 and had
			// already been uploaded when the final probe was SIGKILLed. The
			// bytes were never disproven, so the retry must not be spent on a
			// contract verdict.
			name:    "killed final probe is infrastructure, not an invalid artifact",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: `remote final job: executor video.assemble.copy.v1@1 failed: code="FINAL_OUTPUT_INVALID" detail="final artifact ffprobe failed: ffprobe exec: signal: killed"`,
			want:    job.FailureInfrastructure,
		},
		{
			// 2026-12-23 (JOBWASTE-04): the independent output ffprobe of
			// video.assemble.copy.v1 was killed by timeout; the render was
			// valid, so the verdict is infrastructure, never provider.
			name:    "remote executor output probe timeout is infrastructure",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: `remote final job: remote job job_x ended FAILED: executor video.assemble.copy.v1@1 failed: code="OUTPUT_VALIDATION_FAILED" detail="executor returned non-success status \"failed\" (code=\"OUTPUT_VALIDATION_FAILED\" detail=\"independent output ffprobe failed: ffprobe timeout: signal: killed\")"`,
			want:    job.FailureInfrastructure,
		},
		{
			name:    "sibling cancel is a deadline",
			stage:   "COMPILING_AUDIO",
			code:    "ENQUEUE_FAILED",
			message: `combined audio render failed: rust media executor: context canceled`,
			want:    job.FailureDeadline,
		},
		{
			name:    "timed-out final probe is infrastructure",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: `remote final job: final artifact ffprobe failed: ffprobe /tmp/parent.mp4: PROBE_TIMEOUT: context deadline exceeded`,
			want:    job.FailureInfrastructure,
		},
		{
			name:    "JF-01 epilogo-finale has no certified physical source",
			stage:   "GENERATING_VOICEOVERS",
			code:    "VOICEOVER_FAILED",
			message: `voiceover generation failed: scene epilogo-finale lang it: VISUAL_SOURCE_DURATION_UNVERIFIED: scene "epilogo-finale" clip "yt_NvN20PiwvMo_44_58_v1" has a narration-estimated window but no measured physical duration; certify the source before render`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "JF-01 clip-description-003 has no certified physical source",
			stage:   "GENERATING_VOICEOVERS",
			code:    "VOICEOVER_FAILED",
			message: `voiceover generation failed: scene clip-description-003 lang it: VISUAL_SOURCE_DURATION_UNVERIFIED: scene "clip-description-003" clip "yt_teE0CHVbf18_2_10_v1" has a narration-estimated window but no measured physical duration; certify the source before render`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "JF-01 clip-description-005 has no certified physical source",
			stage:   "GENERATING_VOICEOVERS",
			code:    "VOICEOVER_FAILED",
			message: `voiceover generation failed: scene clip-description-005 lang it: VISUAL_SOURCE_DURATION_UNVERIFIED: scene "clip-description-005" clip "yt_-ED-FCFYXpA_313_324_v1" has a narration-estimated window but no measured physical duration; certify the source before render`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "JF-01 clip-description-006 has no certified physical source",
			stage:   "GENERATING_VOICEOVERS",
			code:    "VOICEOVER_FAILED",
			message: `voiceover generation failed: scene clip-description-006 lang it: VISUAL_SOURCE_DURATION_UNVERIFIED: scene "clip-description-006" clip "yt_LJetayjy8y4_11_25_v1" has a narration-estimated window but no measured physical duration; certify the source before render`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "JF-01 clip-description-007 has no certified physical source",
			stage:   "GENERATING_VOICEOVERS",
			code:    "VOICEOVER_FAILED",
			message: `voiceover generation failed: scene clip-description-007 lang it: VISUAL_SOURCE_DURATION_UNVERIFIED: scene "clip-description-007" clip "yt_LJetayjy8y4_320_334_v1" has a narration-estimated window but no measured physical duration; certify the source before render`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "JF-01 clip-description-008 has no certified physical source",
			stage:   "GENERATING_VOICEOVERS",
			code:    "VOICEOVER_FAILED",
			message: `voiceover generation failed: scene clip-description-008 lang it: VISUAL_SOURCE_DURATION_UNVERIFIED: scene "clip-description-008" clip "yt_B1j6h4yxVLk_3_17_v1" has a narration-estimated window but no measured physical duration; certify the source before render`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "JF-02 frozen plan receipt is a contract verdict",
			stage:   "RENDERING_VIDEO",
			code:    "ENQUEUE_FAILED",
			message: `audio/render DAG join: frozen plan changed: render receipt "scene-intro\x00it\x00yt_OykoWBpNl8Y_122_136_v1\x002" changed from "...\x00\x00..." to "...\x00fbb6250f...\x00..."`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "JF-03 owner cancellation of job_d4f34bddfa020fc6 is terminal",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: "remote final job: remote job job_d4f34bddfa020fc6 ended CANCELLED: cancelled by job owner",
			want:    job.FailureRemoteCancelled,
		},
		{
			name:    "JF-03 owner cancellation of job_84ddce54e7a699d1 is terminal",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: "remote final job: remote job job_84ddce54e7a699d1 ended CANCELLED: cancelled by job owner",
			want:    job.FailureRemoteCancelled,
		},
		{
			name:    "JF-03 owner cancellation of job_3c0bb74541229036 is terminal",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: "remote final job: remote job job_3c0bb74541229036 ended CANCELLED: cancelled by job owner",
			want:    job.FailureRemoteCancelled,
		},
		{
			name:    "SG-11 duplicate render scene id is deterministic at the parent",
			stage:   "RENDERING_VIDEO",
			code:    "LOCALIZED_RENDER_ENQUEUE_FAILED",
			message: `LOCALIZED_RENDER_ENQUEUE_FAILED: scene clip-description-001 language it clip yt_clip: duplicate scene id "finaljob-post-segment-clip-description-001"`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "JF-04 336 frames requested from a 168-frame asset",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "PUBLISHING_DOCUMENTS_FAILED",
			message: `remote final job: align final_job source windows to the output frame grid: segment "segment-0211" asks for 336 frames from asset "5ffef3ae70d136bef041fc2525a82d8929d336fc1fd4245c27957ea2aa537367", which carries 168 (source_in_us=0 source_duration_us=14000000 asset_duration_us=14000000 fps=24/1)`,
			want:    job.FailureDeterministic,
		},
		{
			name:    "unmatched code stays retryable",
			stage:   "PUBLISHING_DOCUMENTS",
			code:    "SOMETHING_NEW",
			message: "remote final job is still PENDING",
			want:    job.FailureUnknown,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyRunFailure(tc.stage, tc.code, tc.message); got != tc.want {
				t.Fatalf("classifyRunFailure = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestIncompleteRunError_DeterministicFailureDoesNotDefer is the retry gate:
// even with a retry scheduled by the runner, a deterministic verdict must fail
// the job instead of handing back an attempt that would replay the same input.
func TestIncompleteRunError_DeterministicFailureDoesNotDefer(t *testing.T) {
	retryAt := time.Now().UTC().Add(30 * time.Second)
	run := &scriptgen.GenerationRun{
		ID:           "run_contract",
		Status:       scriptgen.RunStatusFailed,
		FailedStage:  scriptgen.StagePublishingDocuments,
		AttemptCount: 1,
		NextRetryAt:  &retryAt,
		ErrorCode:    "PUBLISHING_DOCUMENTS_FAILED",
		ErrorMessage: `final_job overlay "x" cannot fit a non-overlapping 38-frame window`,
	}

	err := incompleteRunError(run)
	if _, deferred := job.AsDeferral(err); deferred {
		t.Fatalf("a deterministic verdict must not defer, got %v", err)
	}
	classified, ok := job.ClassifiedFailureFrom(err)
	if !ok {
		t.Fatalf("a deterministic failure must carry its class, got %v", err)
	}
	if classified.Class != job.FailureDeterministic || !classified.Permanent() {
		t.Fatalf("class = %s permanent=%v, want deterministic/permanent", classified.Class, classified.Permanent())
	}
	if !strings.Contains(err.Error(), "durable run failed") {
		t.Fatalf("terminal message must stay canonical, got %q", err.Error())
	}
}

// TestIncompleteRunError_ProviderFailureStillDefers keeps the gate from
// swallowing the legitimate wait: a transient class with a scheduled retry must
// still hand the attempt back.
func TestIncompleteRunError_ProviderFailureStillDefers(t *testing.T) {
	retryAt := time.Now().UTC().Add(30 * time.Second)
	run := &scriptgen.GenerationRun{
		ID:           "run_provider",
		Status:       scriptgen.RunStatusFailed,
		FailedStage:  scriptgen.StageGeneratingSceneText,
		AttemptCount: 1,
		NextRetryAt:  &retryAt,
		ErrorCode:    "PROVIDER_TIMEOUT",
		ErrorMessage: "nominatim: context deadline exceeded",
	}

	err := incompleteRunError(run)
	if _, ok := job.AsDeferral(err); !ok {
		t.Fatalf("a provider failure with budget must defer, got %v", err)
	}
	if !strings.Contains(err.Error(), "class=provider") {
		t.Fatalf("deferral must name its class, got %q", err.Error())
	}
}

// TestIncompleteRunError_UnknownStaysRetryable is the conservative default: a
// new, unclassified message must not become permanent.
func TestIncompleteRunError_UnknownStaysRetryable(t *testing.T) {
	retryAt := time.Now().UTC().Add(time.Second)
	run := &scriptgen.GenerationRun{
		ID: "run_unknown", Status: scriptgen.RunStatusFailed,
		FailedStage: scriptgen.StageFailed, AttemptCount: 1,
		NextRetryAt: &retryAt, ErrorCode: "SOMETHING_NEW", ErrorMessage: "new shape",
	}
	err := incompleteRunError(run)
	if _, ok := job.AsDeferral(err); !ok {
		t.Fatalf("an unknown failure with budget must defer, got %v", err)
	}
	if classified, ok := job.ClassifiedFailureFrom(err); ok {
		t.Fatalf("a deferral must not be a classified terminal failure: %v", classified)
	}
}

// TestClassifyRunFailure_EmptyInputsDoNotPanic covers the nil-ish path.
func TestClassifyRunFailure_EmptyInputsDoNotPanic(t *testing.T) {
	if got := classifyRunFailure("", "", ""); got != job.FailureUnknown {
		t.Fatalf("empty failure classified as %s, want unknown", got)
	}
	if err := incompleteRunError(nil); err == nil || errors.Is(err, job.ErrDeferred) {
		t.Fatalf("nil run must be a plain terminal error, got %v", err)
	}
}

func TestClassifyRunFailure_VSPreflightCodesAreDeterministic(t *testing.T) {
	for _, code := range []string{
		"SUBTITLE_TRANSLATOR_UNAVAILABLE", "WINDOW_BUDGET_SHORTFALL",
		"ASSET_NOT_REGISTERED", "FONT_UNAVAILABLE", "BACKEND_UNAVAILABLE",
	} {
		got := classifyRunFailure("GENERATING_VOICEOVERS", code, "preflight rejected the plan")
		if got != job.FailureDeterministic {
			t.Errorf("%s classified as %s, want deterministic", code, got)
		}
	}
}

func TestFailureClassSeparatesCoverageAndInfrastructure(t *testing.T) {
	for _, code := range []string{"RENDER_PROGRESS_STALLED", "RENDER_PREPARED_STALL", "RENDER_IPC_STALLED", "GPU_DRIVER_MISMATCH", "RENDER_DETAIL_MISSING", "RENDER_ENDPOINT_UNAVAILABLE", "RENDER_NATIVE_TIMING_MISSING"} {
		if got := classifyRunFailure("RENDERING_VIDEO", code, "failed (parallel render failures: LOCALIZED_RENDER_REPEATED_STALL)"); got != job.FailureInfrastructure {
			t.Errorf("%s=%v", code, got)
		}
	}
	for _, code := range []string{"SUBTITLE_EMPTY_FRAME_RANGE", "MEDIA_LOCATION_HASH_MISMATCH", "RENDER_FRAME_SHORTFALL", "TTS_DURATION_EXCEEDS_CLIP_SOURCE"} {
		if got := classifyRunFailure("", code, ""); got != job.FailureDeterministic {
			t.Errorf("%s=%v", code, got)
		}
	}
	if got := classifyRunFailure("GENERATING_VOICEOVERS", "VOICEOVER_FAILED", "tts provider failed"); got != job.FailureProvider {
		t.Fatal(got)
	}
}
