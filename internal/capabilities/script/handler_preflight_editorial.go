package script

// handler_preflight_editorial.go owns the editorial-slot checks: the
// media_plan.intro/post_segments promotion and the protected intro/outro
// windows, including the media_plan ones. Both answer the same question before
// TTS and ClipRender spend anything — can these clips be materialized at the
// window the payload declares? — and both fail here because the builder is the
// only path that turns them into scenes.

import (
	"fmt"
	"strings"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// collectPreflightEditorialSlots validates media_plan.intro/post_segments
// before the builder promotes them into fixed scenes. The promotion is the
// only path that makes these clips visible to TTS, SFX and ClipRender; a
// payload that cannot be promoted must fail here, not produce a master whose
// intro is raw footage and whose coda shortened the scene.
func (h *HandlerGenerate) collectPreflightEditorialSlots(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	introClips, postClips := 0, 0
	for index, item := range env.Items {
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		if !env.FinalJob && (item.MediaPlan.Intro != nil || len(item.MediaPlan.PostSegments) > 0) {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: EDITORIAL_SLOTS_REQUIRE_FINAL_JOB: media_plan.intro/post_segments sono materializzati solo con final_job=true", label))
		}
		segments := make(map[string]struct{}, len(item.ScriptParams.Segments))
		for _, segment := range item.ScriptParams.Segments {
			if id := strings.TrimSpace(segment.ID); id != "" {
				segments[id] = struct{}{}
			}
		}
		if intro := item.MediaPlan.Intro; intro != nil {
			if err := validateEditorialClips(label, "intro", intro.Clips); err != nil {
				report.Errors = append(report.Errors, err.Error())
			}
			introClips += len(intro.Clips)
			if item.Intro != nil && !sameClipSequence(item.Intro.ClipIDs, visualClipIDs(intro.Clips)) {
				report.Errors = append(report.Errors, fmt.Sprintf(
					"%s: INTRO_CONFLICT: intro envelope e media_plan.intro dichiarano clip diverse", label))
			}
		}
		posts := make(map[string]struct{}, len(item.MediaPlan.PostSegments))
		for i, post := range item.MediaPlan.PostSegments {
			segmentID := strings.TrimSpace(post.SegmentID)
			if segmentID == "" {
				report.Errors = append(report.Errors, fmt.Sprintf("%s: POST_SEGMENT_UNKNOWN: post_segments[%d] senza segment_id", label, i))
				continue
			}
			if _, duplicate := posts[segmentID]; duplicate {
				report.Errors = append(report.Errors, fmt.Sprintf("%s: POST_SEGMENT_UNKNOWN: coda duplicata per %q", label, segmentID))
			}
			posts[segmentID] = struct{}{}
			if _, ok := segments[segmentID]; !ok {
				report.Errors = append(report.Errors, fmt.Sprintf("%s: POST_SEGMENT_UNKNOWN: %q non è in script_params.segments", label, segmentID))
			}
			if err := validateEditorialClips(label, "post_segments["+segmentID+"]", post.Clips); err != nil {
				report.Errors = append(report.Errors, err.Error())
			}
			// The final-job post-segment builder (finalJobPostSegmentAudioScene)
			// skips any clip with duration_ms <= 0, which silently dropped the
			// coda from the certified audio while preflight still counted its
			// target_duration_ms. Require the explicit window here so the
			// mismatch cannot pass preflight and die at COMPILING_AUDIO.
			for i, clip := range post.Clips {
				if clip.DurationMs <= 0 {
					report.Errors = append(report.Errors, fmt.Sprintf(
						"%s: post_segments[%s][%d] %s: POST_SEGMENT_DURATION_REQUIRED: duration_ms must be positive (the final-job builder drops zero windows)",
						label, segmentID, i, strings.TrimSpace(clip.AssetID)))
				}
			}
			postClips += len(post.Clips)
		}
	}
	if introClips+postClips > 0 {
		report.RenderUnits = map[string]int{
			"intro": introClips, "post": postClips, "scenes": len(env.Items),
		}
	}
}

func validateEditorialClips(label, section string, clips []mediadomain.VisualClip) error {
	if len(clips) == 0 {
		return fmt.Errorf("%s: %s: POST_SEGMENT_EMPTY/INTRO_CLIP_UNRESOLVED: nessuna clip dichiarata", label, section)
	}
	for i, clip := range clips {
		// duration_ms == 0 is the "whole clip" spelling (ticket 16, P0-2): the
		// catalog duration fills the window. A NEGATIVE duration is still a
		// malformed payload.
		if strings.TrimSpace(clip.AssetID) == "" || clip.DurationMs < 0 || clip.StartMs < 0 {
			return fmt.Errorf("%s: %s[%d]: asset_id, duration_ms >= 0 e start_ms non negativo sono obbligatori", label, section, i)
		}
	}
	return nil
}

func visualClipIDs(clips []mediadomain.VisualClip) []string {
	ids := make([]string, len(clips))
	for i, clip := range clips {
		ids[i] = strings.TrimSpace(clip.AssetID)
	}
	return ids
}

func sameClipSequence(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if strings.TrimSpace(a[i]) != strings.TrimSpace(b[i]) {
			return false
		}
	}
	return true
}

// collectFixedSectionWindows reports every protected intro/outro window that
// exceeds a bound clip as a WARNING. The runtime clamps the window to the
// certified source, so a microclip can be used as an intro without blocking
// the submit for a length mismatch (2026-12-23 correction). Durations come
// from the same verdict the report publishes, so the note never guesses.
func collectFixedSectionWindows(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || len(report.Assets) == 0 {
		return
	}
	durations := make(map[string]int64, len(report.Assets))
	for _, check := range report.Assets {
		if check.DurationMS > 0 {
			durations[check.ClipID] = check.DurationMS
		}
	}
	if len(durations) == 0 {
		return
	}
	for index := range env.Items {
		item := &env.Items[index]
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		for _, pair := range []struct {
			name    string
			section *scriptpkg.FixedSection
		}{{name: "intro", section: item.Intro}, {name: "outro", section: item.Outro}} {
			notes := scriptpkg.FixedSectionWindowWarnings(pair.section, durations)
			if len(notes) == 0 {
				continue
			}
			report.Warnings = append(report.Warnings, label+": "+pair.name+" "+strings.Join(notes, "; "))
		}
		// media_plan.intro and post_segments are materialized by the final-job
		// builder, so their windows must obey the SAME rule (ticket 16, P0-2).
		if intro := item.MediaPlan.Intro; intro != nil {
			report.Warnings = append(report.Warnings, editorialWindowNotes(label, "media_plan.intro", intro.Clips, durations)...)
		}
		for _, post := range item.MediaPlan.PostSegments {
			section := "media_plan.post_segments[" + strings.TrimSpace(post.SegmentID) + "]"
			// duration_ms: 0 now resolves to the certified catalog duration for
			// post-segments too; the builder clamps oversized windows, so no
			// length mismatch blocks the submit.
			report.Warnings = append(report.Warnings, editorialWindowNotes(label, section, post.Clips, durations)...)
		}
	}
}

// editorialWindowNotes normalizes every visual clip window the final-job
// builder will materialize. duration_ms == 0 resolves to the catalog duration;
// an oversized window is clamped and reported, never used to reject a job.
func editorialWindowNotes(label, section string, clips []mediadomain.VisualClip, durations map[string]int64) []string {
	var out []string
	for i, clip := range clips {
		catalogMS, known := durations[strings.TrimSpace(clip.AssetID)]
		if !known {
			continue
		}
		resolved, err := scriptpkg.ResolveClipPlaybackWindow(clip.StartMs, clip.DurationMs, catalogMS)
		if err != nil {
			out = append(out, fmt.Sprintf("%s: %s[%d] %s: CLIP_WINDOW_INVALID: %s", label, section, i, clip.AssetID, err.Error()))
			continue
		}
		if resolved.DurationMS != clip.DurationMs && clip.DurationMs > 0 {
			out = append(out, fmt.Sprintf(
				"%s: %s[%d] %s: CLIP_WINDOW_CLAMPED: dichiarati %dms, certificati %dms; userò %dms",
				label, section, i, clip.AssetID, clip.DurationMs, catalogMS, resolved.DurationMS))
		}
	}
	return out
}
