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

// collectFixedSectionWindows compares every protected intro/outro window with
// the clip durations the asset gate just measured. The section applies one
// window to all of its clips, so a window longer than the shortest clip makes
// the run fail in COMPILING_AUDIO after script, enrichment and TTS were already
// paid (ticket 16, 2026-12-06). Durations come from the same verdict the report
// publishes, so the gate never guesses.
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
			problems := scriptpkg.FixedSectionWindowErrors(pair.section, durations)
			if len(problems) == 0 {
				continue
			}
			report.Errors = append(report.Errors, label+": "+pair.name+" "+strings.Join(problems, "; "))
		}
		// media_plan.intro and post_segments are materialized by the final-job
		// builder, so their windows must obey the SAME rule (ticket 16, P0-2).
		if intro := item.MediaPlan.Intro; intro != nil {
			report.Errors = append(report.Errors, editorialWindowErrors(label, "media_plan.intro", intro.Clips, durations)...)
		}
		for _, post := range item.MediaPlan.PostSegments {
			section := "media_plan.post_segments[" + strings.TrimSpace(post.SegmentID) + "]"
			// A post-segment becomes its own audio scene before any asset is
			// resolved, so duration_ms: 0 has no catalog duration to borrow:
			// demand the window instead of silently dropping the coda.
			for i, clip := range post.Clips {
				if clip.DurationMs == 0 {
					report.Errors = append(report.Errors, fmt.Sprintf(
						"%s: %s[%d] %s: CLIP_DURATION_REQUIRED: duration_ms: 0 non è risolvibile per un post_segment; dichiara la finestra",
						label, section, i, clip.AssetID))
				}
			}
			report.Errors = append(report.Errors, editorialWindowErrors(label, section, post.Clips, durations)...)
		}
	}
}

// editorialWindowErrors applies ResolveClipPlaybackWindow to every visual clip
// the final-job builder will materialize. duration_ms == 0 resolves to the
// catalog duration, so no agent has to copy milliseconds by hand; an explicit
// short window without start_ms is refused with the exact delta.
func editorialWindowErrors(label, section string, clips []mediadomain.VisualClip, durations map[string]int64) []string {
	var out []string
	for i, clip := range clips {
		catalogMS, known := durations[strings.TrimSpace(clip.AssetID)]
		if !known {
			// The asset section already reports an unknown/missing clip; do not
			// invent a second verdict from a duration this route does not have.
			continue
		}
		if _, err := scriptpkg.ResolveClipPlaybackWindow(clip.StartMs, clip.DurationMs, catalogMS); err != nil {
			out = append(out, fmt.Sprintf("%s: %s[%d] %s: CLIP_DURATION_MISMATCH: %s", label, section, i, clip.AssetID, err.Error()))
		}
	}
	return out
}
