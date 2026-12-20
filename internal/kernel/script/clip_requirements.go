package script

// clip_requirements.go — the canonical answer to "which clips does this
// envelope bind, and does each one need a spoken track?".
//
// Why a kernel type (2026-11-23): the Augias r42 Stage 0 gate lived only in
// `cmd/velox`, where it walked Source.ClipIDs and the segments itself. The
// server needs the same walk to answer POST /api/script/preflight, and two
// copies of a rule this small are exactly how the CLI and the server end up
// disagreeing about which clip is "expected to speak". One owner, two callers.
//
// The walk is deliberately envelope-only (no catalog, no DB): it says WHAT to
// verify, never whether the asset is healthy.

import "strings"

// ClipRequirement is one clip the envelope binds, with the strongest speech
// requirement any binding imposes and the scenes that bind it.
type ClipRequirement struct {
	// ClipID is the media asset id exactly as written in the payload.
	ClipID string
	// NeedSpeech is true when at least one binding renders subtitles over the
	// clip: a muted clip is legitimate only for no_voiceover cutaways and for
	// the protected intro/outro sections, which keep their own audio.
	NeedSpeech bool
	// Scenes lists the segment ids that bind the clip, in binding order, so a
	// failure can name where the clip is used instead of only its id.
	Scenes []string
	// Windows preserves every declared placement for this asset. One source
	// clip may be used at several offsets, so validation must never combine the
	// longest duration with another placement's start time.
	Windows []ClipRequirementWindow
	// DurationMS is the longest editorial duration the payload asks the clip
	// to fill, or 0 when no binding declares one. It is the requested window,
	// never the catalog duration: the preflight compares the two so a clip cut
	// for 52,01 s is rejected before a render uses it as 53,01 s.
	DurationMS int64
	// StartMS is the clip-local source offset of the longest declared window.
	// It pairs with DurationMS: a window is "start_ms > 0 + duration_ms" (an
	// explicit trim) or "start_ms == 0 + duration_ms" (a full-clip window).
	StartMS int64
	// SubtitleLanguages lists the languages the run will render subtitles in.
	// The subtitle preflight probes each one: a clip whose only usable track is
	// "en" cannot be rendered in "it" just because the payload declares it.
	SubtitleLanguages []string
}

// ClipRequirementWindow is one clip-local playback window and its scene.
type ClipRequirementWindow struct {
	SceneID    string
	StartMS    int64
	DurationMS int64
}

// CollectClipRequirements walks every place an envelope binds media and
// returns one entry per clip in first-binding order.
//
// Sources of bindings, in the order they are walked:
//
//   - item.source.clip_ids — the section's authoritative ordered binding;
//   - item.script_params.segments[].clip_ids — per-segment bindings, which
//     carry the no_voiceover flag (a no_voiceover cutaway shows the clip with
//     its original audio and burns no subtitles);
//   - item.intro / item.outro fixed sections — protected verbatim media whose
//     playback policy selects the original clip audio;
//   - item.media_plan intro, post-segment clips and clip/video assignments —
//     timeline references used by final-job composition.
func CollectClipRequirements(env *GenerationEnvelopeV2) []ClipRequirement {
	if env == nil {
		return nil
	}
	byID := make(map[string]*ClipRequirement)
	order := make([]string, 0, len(env.Items))

	add := func(clipID string, needSpeech bool, sceneID string, startMS, durationMS int64, languages []string) {
		clipID = strings.TrimSpace(clipID)
		if clipID == "" {
			return
		}
		req, ok := byID[clipID]
		if !ok {
			req = &ClipRequirement{ClipID: clipID}
			byID[clipID] = req
			order = append(order, clipID)
		}
		// One binding that needs speech is enough: the clip is rendered with
		// subtitles for that scene whatever the others allow.
		if needSpeech {
			req.NeedSpeech = true
		}
		// The clip must satisfy every window that binds it, so the longest
		// declared duration is the one worth comparing against the catalog.
		// StartMS follows the winning window instead of being aggregated
		// separately: mixing the longest duration with another binding's
		// offset would describe a window no scene asked for.
		if durationMS > req.DurationMS {
			req.DurationMS = durationMS
			req.StartMS = startMS
		}
		if durationMS > 0 {
			window := ClipRequirementWindow{SceneID: strings.TrimSpace(sceneID), StartMS: startMS, DurationMS: durationMS}
			foundWindow := false
			for _, existing := range req.Windows {
				if existing == window {
					foundWindow = true
					break
				}
			}
			if !foundWindow {
				req.Windows = append(req.Windows, window)
			}
		}
		for _, language := range languages {
			language = strings.TrimSpace(language)
			if language == "" || containsString(req.SubtitleLanguages, language) {
				continue
			}
			req.SubtitleLanguages = append(req.SubtitleLanguages, language)
		}
		sceneID = strings.TrimSpace(sceneID)
		if sceneID == "" {
			return
		}
		for _, existing := range req.Scenes {
			if existing == sceneID {
				return
			}
		}
		req.Scenes = append(req.Scenes, sceneID)
	}

	for i := range env.Items {
		item := &env.Items[i]
		languages := itemSubtitleLanguages(item)
		for _, clipID := range item.Source.ClipIDs {
			add(clipID, true, "", 0, 0, languages)
		}
		for _, segment := range item.ScriptParams.Segments {
			for _, clipID := range segment.ClipIDs {
				// A segment declares a render length, not a source offset: the
				// window starts at the clip head.
				add(clipID, !segment.NoVoiceover, segment.ID, 0, segment.DurationMS, languages)
			}
		}
		for _, section := range []*FixedSection{item.Intro, item.Outro} {
			if section == nil {
				continue
			}
			for _, clipID := range section.ClipIDs {
				add(clipID, false, "", 0, 0, languages)
			}
		}
		if intro := item.MediaPlan.Intro; intro != nil {
			for _, clip := range intro.Clips {
				add(clip.AssetID, false, "intro", clip.StartMs, clip.DurationMs, languages)
			}
		}
		for _, post := range item.MediaPlan.PostSegments {
			for _, clip := range post.Clips {
				add(clip.AssetID, false, post.SegmentID, clip.StartMs, clip.DurationMs, languages)
			}
		}
		for _, assignment := range item.MediaPlan.Assignments {
			kind := strings.ToLower(strings.TrimSpace(assignment.Asset.Kind))
			if kind != "clip" && kind != "video" {
				continue
			}
			clipID := strings.TrimSpace(assignment.Asset.ClipID)
			if clipID == "" {
				clipID = strings.TrimSpace(assignment.Asset.AssetID)
			}
			add(clipID, false, assignment.SegmentID, assignment.Asset.StartMs,
				max(assignment.Asset.EndMs-assignment.Asset.StartMs, 0), languages)
		}
	}

	out := make([]ClipRequirement, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out
}

// itemSubtitleLanguages is the set of languages whose subtitles this item will
// render. output.render.subtitles == nil means the render keeps its default
// subtitle lane, so the item language is the one to probe; an explicit
// subtitles block only counts when enabled. The item language is the fallback
// for a subtitled render that does not list output.languages explicitly.
func itemSubtitleLanguages(item *GenerationItemV2) []string {
	if item == nil {
		return nil
	}
	subtitlesActive := item.Output.Render.Subtitles == nil || item.Output.Render.Subtitles.Enabled
	if !subtitlesActive {
		return nil
	}
	out := make([]string, 0, len(item.Output.Languages)+1)
	for _, language := range item.Output.Languages {
		language = strings.TrimSpace(language)
		if language == "" || containsString(out, language) {
			continue
		}
		out = append(out, language)
	}
	if len(out) == 0 {
		if language := strings.TrimSpace(item.Language); language != "" {
			out = append(out, language)
		}
	}
	return out
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
