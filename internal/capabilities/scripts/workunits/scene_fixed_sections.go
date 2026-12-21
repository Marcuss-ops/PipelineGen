package workunits

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// runner_scene_fixed_sections.go — fixed intro/outro sections and segment-mode
// scene adjustments (no voiceover, explicit durations), split from
// runner_scene_materialization.go to stay under the per-file limit.

// ApplyFixedSections injects protected fixed-media intro/outro sections.
// Fixed sections carry optional display text only; their authoritative output
// is the bound clip media and original clip audio.
func ApplyFixedSections(req contract.GenerateRequest, scenes []contract.Scene) ([]contract.Scene, error) {
	if req.Intro == nil && req.Outro == nil {
		return scenes, nil
	}
	// Validate already done at envelope validation; re-guard the protected
	// media contract without requiring narration text.
	if req.Intro != nil {
		if !req.Intro.NormalizedPlayback().Valid() {
			return nil, fmt.Errorf("intro.playback must use audio_mode=original_clip or silence with a valid source window")
		}
		ids := req.Intro.NormalizedClipIDs()
		if len(ids) == 0 {
			return nil, fmt.Errorf("intro.clip_ids must contain at least one clip_id")
		}
	}
	if req.Outro != nil {
		if !req.Outro.NormalizedPlayback().Valid() {
			return nil, fmt.Errorf("outro.playback must use audio_mode=original_clip or silence with a valid source window")
		}
		ids := req.Outro.NormalizedClipIDs()
		if len(ids) == 0 {
			return nil, fmt.Errorf("outro.clip_ids must contain at least one clip_id")
		}
	}
	out := make([]contract.Scene, 0, len(scenes)+4)
	if req.Intro != nil {
		ids := req.Intro.NormalizedClipIDs()
		playback := req.Intro.NormalizedPlayback()
		cleanText := req.Intro.EffectiveDisplayText()
		clips, intents, durationUS := FixedMediaClipProjection(ids, playback)
		textMap := map[contract.Language]string{req.SourceLanguage: cleanText}
		intro := contract.Scene{
			ID:            "scene-intro",
			Index:         0,
			Role:          scriptpkg.SceneRoleOpening,
			Text:          textMap,
			DurationUS:    durationUS,
			DurationMS:    durationUS / 1000,
			Clip:          clips[0],
			Clips:         clips,
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
			FixedPlayback: &playback,
			Audio:         intents[0],
			AudioIntents:  intents,
		}
		out = append(out, intro)
	}
	out = append(out, scenes...)
	if req.Outro != nil {
		ids := req.Outro.NormalizedClipIDs()
		playback := req.Outro.NormalizedPlayback()
		cleanText := req.Outro.EffectiveDisplayText()
		clips, intents, durationUS := FixedMediaClipProjection(ids, playback)
		textMap := map[contract.Language]string{req.SourceLanguage: cleanText}
		outro := contract.Scene{
			ID:            "scene-outro",
			Index:         0, // reindexed below
			Role:          scriptpkg.SceneRoleClosing,
			Text:          textMap,
			DurationUS:    durationUS,
			DurationMS:    durationUS / 1000,
			Clip:          clips[0],
			Clips:         clips,
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
			FixedPlayback: &playback,
			Audio:         intents[0],
			AudioIntents:  intents,
		}
		out = append(out, outro)
	}
	// Reindex and deduplicate IDs.
	seen := make(map[string]struct{}, len(out))
	for i := range out {
		if out[i].ID == "" {
			out[i].ID = fmt.Sprintf("scene-%d", i)
		}
		base := out[i].ID
		for {
			if _, exists := seen[base]; !exists {
				break
			}
			base = fmt.Sprintf("%s-%d", out[i].ID, i)
		}
		seen[base] = struct{}{}
		out[i].ID = base
		out[i].Index = i
	}
	return out, nil
}

// ApplySegmentNoVoiceoverScenes turns every explicit no_voiceover segment into
// an editorial fixed-media clip cutaway. The scene keeps the database clip and
// its original audio, gets the exact editorial duration, and is excluded from
// TTS. When local rendering is enabled, Chronon renders the selected clip and
// the final worker assembles the resulting segment. This is deliberately
// separate from stock: the clip is the visual, while a stock binding is only
// the background of a narrated scene.
func ApplySegmentNoVoiceoverScenes(req contract.GenerateRequest, scenes []contract.Scene) {
	for i := range scenes {
		scene := &scenes[i]
		if scene.ExecutionMode.IsFixedMedia() {
			// Protected intro/outro sections are already fixed media; never
			// reinterpret them as body cutaways by positional matching.
			continue
		}
		segment, ok := segmentForScene(req.ScriptParams.Segments, scene.ID, scene.Index)
		if !ok || !segment.NoVoiceover {
			continue
		}
		durationMS := segment.DurationMS
		// Only an explicit editorial duration is a playback window. An asset's
		// total duration is the SOURCE length: promoting it here would turn an
		// unprovenanced estimate into a caller trim and push SourceOutMS past
		// the physical bytes (the v5 clip-originale-21 failure).
		playbackDurationKnown := durationMS > 0
		clips := renderunits.SceneClips(*scene)
		if len(clips) == 0 && len(segment.ClipIDs) > 0 {
			clip := &contract.ClipReference{ID: strings.TrimSpace(segment.ClipIDs[0])}
			scene.Clip = clip
			scene.Clips = []*contract.ClipReference{clip}
			clips = scene.Clips
		}
		// An omitted editorial duration means the complete source asset. Keep
		// the asset duration for provisional scene ordering only: the playback
		// window stays unset (0 sentinel) so the audio compiler derives it
		// from the certified physical duration of the probed bytes. An
		// unprovenanced estimate (materialization WPM, generated scene) is
		// never a trim window.
		if durationMS <= 0 && len(clips) > 0 && clips[0] != nil {
			if assetDuration := clips[0].AssetDuration(); assetDuration.Known() {
				durationMS = assetDuration.DurationUS / 1000
				// Only a fresh local probe is a certified physical duration.
				// Provider metadata and unprovenanced values stay usable for
				// provisional ordering but never seed a trim window.
				playbackDurationKnown = assetDuration.Source == kernelasset.DurationProbe
			}
		}
		if durationMS <= 0 {
			durationMS = scene.DurationMS
		}
		// A clip record may already carry an explicit editorial cut window.
		// That is caller data (unlike a duration estimate), so it can seed
		// the playback window when the segment omitted duration_ms.
		playbackInMS := int64(0)
		if !playbackDurationKnown && len(clips) > 0 && clips[0] != nil && clips[0].SourceOutMS > clips[0].SourceInMS {
			durationMS = clips[0].SourceOutMS
			playbackInMS = clips[0].SourceInMS
			playbackDurationKnown = true
		}
		// scene.DurationMS can be a narration/WPM estimate from materialization.
		// When the caller omitted duration_ms and catalog metadata is not hydrated
		// yet, preserve that estimate only for provisional scene ordering. Zero is
		// the fixed-playback sentinel for "resolve the complete physical clip".
		playbackOutMS := int64(0)
		if playbackDurationKnown {
			playbackOutMS = durationMS
		}

		scene.ExecutionMode = scriptpkg.SceneExecutionFixedMedia
		// Keep a caller-selected cutaway on the localized render lane whenever
		// rendering is enabled. Marking it NativeClip bypasses Chronon entirely,
		// which drops the requested bounded frame/background treatment and
		// leaves the final worker with the raw database clip.
		scene.NativeClip = !req.Render.Enabled
		scene.Role = scriptpkg.SceneRoleBody
		scene.DurationMS = durationMS
		scene.DurationUS = durationMS * 1000
		// The audio compiler requires the explicit fixed-media playback
		// contract; without it the cutaway is rejected before the final render.
		// The segment owns the audio decision: original_clip keeps the source
		// voices, silence keeps the footage as video only. An omitted value is
		// the historical original_clip behaviour.
		audioMode := segment.AudioMode
		if audioMode == "" {
			audioMode = scriptpkg.FixedPlaybackOriginalClip
		}
		scene.FixedPlayback = &scriptpkg.FixedPlaybackPolicy{
			AudioMode:   audioMode,
			SourceInMS:  playbackInMS,
			SourceOutMS: playbackOutMS,
		}
		// A cutaway must not inherit narration captions or TTS from the
		// segment brief; its only text surface is the clip's own footage.
		scene.Text = map[contract.Language]string{req.SourceLanguage: ""}
		scene.Voiceover = nil

		var clipID string
		for _, clip := range clips {
			if clip == nil {
				continue
			}
			if playbackDurationKnown {
				// The playback policy is a WINDOW over the asset, never a new
				// asset duration: replacing a known DurationUS with the trim
				// erased the physical bound the compiler validates against. Only
				// an unresolved asset uses the window as its provisional total.
				clip.SourceInMS = playbackInMS
				clip.SourceOutMS = playbackOutMS
				if clip.DurationUS <= 0 {
					clip.DurationUS = playbackOutMS * 1000
					clip.Duration = float64(playbackOutMS) / 1000
				}
			}
			if clipID == "" {
				clipID = strings.TrimSpace(clip.ID)
			}
		}
		if clipID == "" {
			continue
		}

		if audioMode == scriptpkg.FixedPlaybackSilence {
			// Video-only cutaway: no clip audio intent, so the compiled master
			// carries the generated narration and the music bed only. The silence
			// intent must cover the whole scene, otherwise the canonical timeline
			// reads the fixed segment as policy-less and rejects it.
			silenceUS := (playbackOutMS - playbackInMS) * 1000
			if silenceUS <= 0 {
				silenceUS = scene.DurationUS
			}
			scene.Audio = capabilityaudio.AudioIntent{
				Mode:               capabilityaudio.AudioSilence,
				TimelineOffsetUS:   0,
				TimelineDurationUS: silenceUS,
			}
			scene.AudioIntents = []capabilityaudio.AudioIntent{scene.Audio}
			continue
		}
		// Preserve the clip's original audio; prepareClipAudioAssets materializes
		// remote/Drive clip audio via ResolveClipAudioAsset before
		// rebuildFixedMediaTiming seals the fixed-media timeline.
		windowUS := (playbackOutMS - playbackInMS) * 1000
		// An explicit cutaway level travels with the intent; the final-job
		// handoff keeps it instead of resetting the clip to unity.
		gainDB := 0.0
		if segment.ClipAudioGainDB != nil {
			gainDB = *segment.ClipAudioGainDB
		}
		intent := capabilityaudio.AudioIntent{
			Mode: capabilityaudio.AudioClip, ClipAssetID: clipID,
			SourceInUS: playbackInMS * 1000, SourceDurationUS: windowUS,
			TimelineOffsetUS: 0, TimelineDurationUS: windowUS,
			UseOriginalAudio: true, ProtectedOriginalAudio: true,
			GainDB: gainDB,
		}
		scene.Audio = intent
		scene.AudioIntents = []capabilityaudio.AudioIntent{intent}
	}
}

// ApplySegmentClipBindings binds caller-selected clips onto their generated
// scenes before voiceover fan-out. Script segments carry the editorial source
// clip independently of the model's prose; without this projection a narrated
// clip segment keeps its text and audio window but has no visual render unit.
func ApplySegmentClipBindings(req contract.GenerateRequest, scenes []contract.Scene) {
	segments := req.ScriptParams.Segments
	for i := range scenes {
		scene := &scenes[i]
		if len(renderunits.SceneClips(*scene)) != 0 {
			continue
		}
		segment, ok := segmentForScene(segments, scene.ID, scene.Index)
		if !ok || len(segment.ClipIDs) == 0 {
			continue
		}
		// A post-segment visual plan already owns this scene's original clips
		// and their playback windows. Do not also bind the same IDs as narrated
		// visual sources here: those lightweight references carry no physical
		// duration, so the post-TTS coverage guard cannot certify them. The
		// visual-slot resolver projects the planned clips onto the scene later,
		// while final-job audio consumes the same plan and preserves clip audio.
		if hasPostSegmentVisualPlan(req.MediaPlan.PostSegments, segment.ID) {
			continue
		}
		clips := make([]*contract.ClipReference, 0, len(segment.ClipIDs))
		for _, id := range segment.ClipIDs {
			if id = strings.TrimSpace(id); id != "" {
				clips = append(clips, &contract.ClipReference{ID: id})
			}
		}
		if len(clips) == 0 {
			continue
		}
		// A verbatim segment without duration_ms has no caller cut window, but
		// its narration estimate is the only deterministic span available.
		// Use it as the window and leave DurationUS to the clip resolver:
		// guessing the asset total from the narration would hide a clip shorter
		// than the speech (ticket 11).
		durationMS := segment.DurationMS
		explicitWindow := durationMS > 0
		if durationMS <= 0 && req.ScriptParams.SourceTextVerbatim {
			durationMS = scriptpkg.EstimateSpeechDurationMS(segment.SourceText, 0)
		}
		if durationMS > 0 {
			for _, clip := range clips {
				// duration_ms is the caller's CUT WINDOW, not the asset total.
				// Overwriting a known DurationUS here made the physical source
				// duration equal to the trim, which hid the very overrun the
				// audio compiler must reject (65,200ms on a 60,000ms clip).
				clip.SourceInMS = 0
				clip.SourceOutMS = durationMS
				if explicitWindow && clip.DurationUS <= 0 {
					clip.DurationUS = durationMS * 1000
					clip.Duration = float64(durationMS) / 1000
				}
				if !explicitWindow {
					clip.SourceWindowEstimated = true
				}
			}
			scene.DurationMS = durationMS
			scene.DurationUS = durationMS * 1000
			clipAudio := capabilityaudio.AudioIntent{
				Mode: capabilityaudio.AudioClip, ClipAssetID: clips[0].ID,
				SourceDurationUS:   durationMS * 1000,
				TimelineDurationUS: durationMS * 1000,
				UseOriginalAudio:   true,
			}
			scene.Audio = clipAudio
			scene.AudioIntents = []capabilityaudio.AudioIntent{clipAudio}
		}
		scene.Clip = clips[0]
		scene.Clips = clips
	}
}

func hasPostSegmentVisualPlan(plans []mediadomain.PostSegmentVisualPlan, segmentID string) bool {
	segmentID = strings.TrimSpace(segmentID)
	if segmentID == "" {
		return false
	}
	for _, plan := range plans {
		if strings.TrimSpace(plan.SegmentID) == segmentID {
			return true
		}
	}
	return false
}

// ApplyExplicitSegmentDuration carries a caller's editorial duration onto the
// scene. This is what lets a full-length body clip keep its span while a short
// voiceover is mixed inside it; without it the TTS seal becomes the timeline
// duration. Fixed-media scenes own their playback window and are left alone.
func ApplyExplicitSegmentDuration(req contract.GenerateRequest, scene *contract.Scene) {
	if scene.ExecutionMode.IsFixedMedia() {
		return
	}
	segment, ok := segmentForScene(req.ScriptParams.Segments, scene.ID, scene.Index)
	if !ok {
		return
	}
	durationMS := segment.DurationMS
	if durationMS <= 0 && req.ScriptParams.SourceTextVerbatim {
		// A verbatim segment's SourceText IS the final narration, so its speech
		// duration can be derived deterministically. Without it the audio
		// compiler has no window for the scene and fails with
		// "has no usable duration" after generation already succeeded.
		durationMS = scriptpkg.EstimateSpeechDurationMS(segment.SourceText, 0)
	}
	if durationMS <= 0 {
		return
	}
	scene.DurationMS = durationMS
}

func segmentForScene(segments []scriptpkg.ScriptSegment, sceneID string, sceneIndex int) (scriptpkg.ScriptSegment, bool) {
	for _, segment := range segments {
		if strings.TrimSpace(segment.ID) != "" && strings.TrimSpace(segment.ID) == strings.TrimSpace(sceneID) {
			return segment, true
		}
	}
	if sceneIndex >= 0 && sceneIndex < len(segments) {
		return segments[sceneIndex], true
	}
	return scriptpkg.ScriptSegment{}, false
}
