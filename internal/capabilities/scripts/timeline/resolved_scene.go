package timeline

import (
	"fmt"
	"math"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scenecontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/scene"
)

// ResolvedVoiceover is the canonical voiceover contract.
type ResolvedVoiceover = scenecontract.ResolvedVoiceover

// SceneEditorialSilenceAllowanceUS is how much silence a caller-supplied
// window may reserve beyond the measured narration before it is treated as
// dead air. It keeps an intentional editorial hold of up to one second while
// collapsing the 4-5s gaps seen in R34 (CODEX-09). The explicit-window
// contract test (1s supplied / 300ms TTS) stays green because its 700ms gap
// is inside this allowance.
const SceneEditorialSilenceAllowanceUS int64 = 1_000_000

// SceneDurationResolver is the single policy point for scene timeline
// duration. For COMBINED_TIMELINE scenes whose clip video is materialized, the
// scene duration is max(visual, voiceover) so a short clip freezes under a
// longer narration instead of clamping the voiceover to the clip window, and a
// long clip is never truncated to the voiceover span (CODEX-07). Without a
// materialized clip, the measured voiceover wins unless the supplied window is
// within the editorial-silence allowance; a stale planning estimate that would
// leave 4-5s of dead air is discarded (CODEX-09).
type SceneDurationResolver struct{}

func (SceneDurationResolver) Resolve(scene contract.Scene, mode audio.AudioMode, clipBound bool, intents []audio.AudioIntent, voiceoverDurationUS int64) (int64, error) {
	if mode == audio.AudioModeCombinedTimeline && voiceoverDurationUS > 0 {
		if clipBound {
			if visual := sceneVisualDurationUS(scene, intents); visual > voiceoverDurationUS {
				return visual, nil
			}
			return voiceoverDurationUS, nil
		}
		// No materialized visual span: the narration is the timeline. Preserve
		// a supplied editorial window only when it is not materially longer
		// than the speech; beyond the allowance the tail is dead air.
		explicitUS := scene.DurationUS
		if explicitUS <= 0 && scene.DurationMS > 0 {
			var err error
			explicitUS, err = checkedUS(scene.DurationMS, 1000, "duration_ms")
			if err != nil {
				return 0, err
			}
		}
		if explicitUS > voiceoverDurationUS && explicitUS-voiceoverDurationUS > SceneEditorialSilenceAllowanceUS {
			return voiceoverDurationUS, nil
		}
		if explicitUS > voiceoverDurationUS {
			return explicitUS, nil
		}
		return voiceoverDurationUS, nil
	}
	if scene.DurationUS > 0 {
		return scene.DurationUS, nil
	}
	if scene.DurationMS > 0 {
		return checkedUS(scene.DurationMS, 1000, "duration_ms")
	}
	if len(scene.Clips) > 0 {
		var total int64
		for _, clip := range scene.Clips {
			if clip != nil && clip.Duration > 0 {
				total += contract.CheckedFloatSeconds(clip.Duration, "clip duration")
			}
		}
		if total > 0 {
			return total, nil
		}
	}
	if scene.Clip != nil && scene.Clip.Duration > 0 {
		return contract.CheckedFloatSeconds(scene.Clip.Duration, "clip duration"), nil
	}
	if voiceoverDurationUS > 0 {
		return voiceoverDurationUS, nil
	}
	return 0, fmt.Errorf("scene %s has no resolved editorial duration", scene.ID)
}

// ResolveScenes seals the asset/timing projection. It is deliberately pure:
// asset acquisition belongs to the adapter/Media Registry boundary, while
// this function only accepts already-resolved references.
func ResolveScenes(scenes []contract.Scene, language contract.Language, mode audio.AudioMode, clipBound bool) ([]contract.ResolvedScene, error) {
	resolved := make([]contract.ResolvedScene, 0, len(scenes))
	durationResolver := SceneDurationResolver{}
	var startUS int64
	for i, scene := range scenes {
		if scene.Index != i || strings.TrimSpace(scene.ID) == "" {
			return nil, fmt.Errorf("scene %d has invalid id or index", i)
		}
		var vo *ResolvedVoiceover
		if ref, ok := scene.Voiceover[language]; ok && ref.ID != "" {
			durationUS := contract.CheckedFloatSeconds(ref.Duration, "voiceover duration")
			if durationUS > 0 {
				vo = &ResolvedVoiceover{AssetID: ref.ID, Path: ref.FilePath, DurationUS: durationUS}
			}
		}
		intents := append([]audio.AudioIntent(nil), scene.AudioIntents...)
		if len(intents) == 0 {
			intent := scene.Audio
			if intent.Mode == "" {
				intent.Mode = audio.AudioSilence
			}
			intents = []audio.AudioIntent{intent}
		}
		if scene.ExecutionMode.IsFixedMedia() {
			intents = protectedFixedAudioIntents(intents)
		}
		if err := validateAudioSourceWindows(scene, intents); err != nil {
			return nil, err
		}
		durationUS, err := durationResolver.Resolve(scene, mode, clipBound, intents, func() int64 {
			if vo != nil {
				return vo.DurationUS
			}
			return 0
		}())
		if err != nil {
			return nil, err
		}
		intents = fitAudioIntentsToScene(intents, durationUS)
		videos, err := resolvedVideos(scene, intents, !clipBound)
		if err != nil {
			return nil, err
		}
		videos = fitVideoSegmentsToScene(videos, durationUS)
		var video audio.VideoSegment
		if len(videos) > 0 {
			video = videos[0]
		}
		clipAudioPaths := make(map[string]string)
		clips := scene.Clips
		if len(clips) == 0 && scene.Clip != nil {
			clips = []*contract.ClipReference{scene.Clip}
		}
		for _, clip := range clips {
			if clip != nil && clip.ID != "" {
				clipAudioPaths[clip.ID] = clip.AudioPath
			}
		}
		resolved = append(resolved, contract.ResolvedScene{ID: scene.ID, Index: i, TimelineStartUS: startUS, Text: scene.Text, DurationUS: durationUS, Video: video, VideoSegments: videos, ClipAudioPaths: clipAudioPaths, Voiceover: vo, AudioIntents: intents, FixedMedia: scene.ExecutionMode.IsFixedMedia()})
		if startUS > math.MaxInt64-durationUS {
			return nil, fmt.Errorf("scene %s timeline start overflows", scene.ID)
		}
		startUS += durationUS
	}
	return resolved, nil
}

func validateAudioSourceWindows(scene contract.Scene, intents []audio.AudioIntent) error {
	clips := scene.Clips
	if len(clips) == 0 && scene.Clip != nil {
		clips = []*contract.ClipReference{scene.Clip}
	}
	durations := make(map[string]int64, len(clips))
	for _, clip := range clips {
		if clip != nil && clip.ID != "" && clip.DurationUS > 0 {
			durations[clip.ID] = clip.DurationUS
		}
	}
	for _, intent := range intents {
		if intent.Mode != audio.AudioClip || intent.ClipAssetID == "" {
			continue
		}
		duration := durations[intent.ClipAssetID]
		if duration <= 0 || intent.SourceDurationUS <= 0 {
			continue
		}
		if intent.SourceInUS < 0 || intent.SourceInUS > duration || intent.SourceDurationUS > duration-intent.SourceInUS+40_000 {
			return fmt.Errorf("scene %s clip %s: source window [%d..%d]ms exceeds physical asset duration %dms",
				scene.ID, intent.ClipAssetID, intent.SourceInUS/1000,
				(intent.SourceInUS+intent.SourceDurationUS)/1000, duration/1000)
		}
	}
	return nil
}

// fitVideoSegmentsToScene clamps the materialized clip windows to the sealed
// scene duration. A clip longer than its narration must contribute only the
// narrated span: carrying the whole clip makes the canonical timeline's video
// segment longer than its scene, which Validate rejects. When the clip is
// shorter, the remainder is covered by freezeTailedVideoSegments.
func fitVideoSegmentsToScene(videos []audio.VideoSegment, durationUS int64) []audio.VideoSegment {
	if durationUS <= 0 || len(videos) == 0 {
		return videos
	}
	out := make([]audio.VideoSegment, 0, len(videos))
	var offset int64
	for _, video := range videos {
		remaining := durationUS - offset
		if remaining <= 0 {
			break
		}
		if video.TimelineDurationUS <= 0 {
			continue
		}
		if video.TimelineDurationUS > remaining {
			video.TimelineDurationUS = remaining
			if !video.Freeze {
				video.SourceDurationUS = remaining
			}
		}
		video.TimelineOffsetUS = offset
		offset += video.TimelineDurationUS
		out = append(out, video)
	}
	return out
}

// fitAudioIntentsToScene clamps clip audio intents to the sealed scene
// duration. The clip may be longer than the narration; carrying the full clip
// audio window makes Validate reject the segment with "audio source range"
// after the video window has been trimmed.
func fitAudioIntentsToScene(intents []audio.AudioIntent, durationUS int64) []audio.AudioIntent {
	if durationUS <= 0 || len(intents) == 0 {
		return intents
	}
	out := make([]audio.AudioIntent, 0, len(intents))
	for _, original := range intents {
		intent := original
		if intent.Mode != audio.AudioClip {
			out = append(out, intent)
			continue
		}
		if intent.TimelineOffsetUS < 0 {
			intent.TimelineOffsetUS = 0
		}
		if intent.TimelineOffsetUS >= durationUS {
			continue
		}
		remaining := durationUS - intent.TimelineOffsetUS
		if intent.TimelineDurationUS <= 0 || intent.TimelineDurationUS > remaining {
			intent.TimelineDurationUS = remaining
		}
		if intent.SourceDurationUS > intent.TimelineDurationUS {
			intent.SourceDurationUS = intent.TimelineDurationUS
		}
		out = append(out, intent)
	}
	return out
}

// protectedFixedAudioIntents applies the fixed section's audio policy.
// Generated voiceover intents are discarded. Original-clip mode protects each
// clip stream from global mix policies; silence mode retains the explicit
// silence window instead.
func protectedFixedAudioIntents(intents []audio.AudioIntent) []audio.AudioIntent {
	out := make([]audio.AudioIntent, 0, len(intents))
	for _, intent := range intents {
		if intent.Mode == audio.AudioSilence {
			intent.ClipAssetID = ""
			intent.UseOriginalAudio = false
			intent.ProtectedOriginalAudio = false
			intent.GainDB = 0
			out = append(out, intent)
			continue
		}
		if intent.Mode != audio.AudioClip {
			continue
		}
		intent.UseOriginalAudio = true
		intent.ProtectedOriginalAudio = true
		intent.GainDB = 0
		out = append(out, intent)
	}
	return out
}

func checkedUS(value, multiplier int64, field string) (int64, error) {
	if value <= 0 || value > math.MaxInt64/multiplier {
		return 0, fmt.Errorf("%s is out of range", field)
	}
	return value * multiplier, nil
}

func resolvedVideos(scene contract.Scene, intents []audio.AudioIntent, skipUnusable bool) ([]audio.VideoSegment, error) {
	clips := scene.Clips
	if len(clips) == 0 && scene.Clip != nil {
		clips = []*contract.ClipReference{scene.Clip}
	}
	videos := make([]audio.VideoSegment, 0, len(clips))
	var offset int64
	for _, clip := range clips {
		if clip == nil {
			continue
		}
		// Clips marked as used-as-stock are audio-only: their video is never
		// part of the timeline, so the final video can never show them.
		if clip.UsedAsStock() {
			continue
		}
		if clip.SourceInMS < 0 || clip.SourceOutMS < 0 || clip.SourceOutMS < clip.SourceInMS {
			return nil, fmt.Errorf("scene %s has invalid clip source range", scene.ID)
		}
		inUS, durationUS := clipVisualWindowUS(clip, intents)
		if durationUS <= 0 {
			if skipUnusable {
				continue
			}
			return nil, fmt.Errorf("scene %s clip %s has no usable duration", scene.ID, clip.ID)
		}
		if clip.DurationUS > 0 && (inUS < 0 || inUS > clip.DurationUS || durationUS > clip.DurationUS-inUS+40_000) {
			return nil, fmt.Errorf("scene %s clip %s: source window [%d..%d]ms exceeds physical asset duration %dms",
				scene.ID, clip.ID, inUS/1000, (inUS+durationUS)/1000, clip.DurationUS/1000)
		}
		videos = append(videos, audio.VideoSegment{AssetID: clip.ID, SourceInUS: inUS, SourceDurationUS: durationUS, TimelineOffsetUS: offset, TimelineDurationUS: durationUS})
		offset += durationUS
	}
	return videos, nil
}

// clipVisualWindowUS returns the materialized visual window of one clip in
// microseconds: the source range when present, else the matching clip-audio
// intent's source window. It is the single derivation shared by the scene
// duration resolver and the sealed video segments, so the visual span and the
// scene duration can never diverge.
func clipVisualWindowUS(clip *contract.ClipReference, intents []audio.AudioIntent) (inUS, durationUS int64) {
	if clip == nil {
		return 0, 0
	}
	if clip.SourceInMS >= 0 && clip.SourceOutMS > clip.SourceInMS {
		return clip.SourceInMS * 1000, (clip.SourceOutMS - clip.SourceInMS) * 1000
	}
	for _, intent := range intents {
		if intent.Mode == audio.AudioClip && intent.ClipAssetID == clip.ID {
			return intent.SourceInUS, intent.SourceDurationUS
		}
	}
	// No explicit editorial window and no clip-audio intent: the clip is used
	// as its complete source. The physical duration is the authoritative bound,
	// never a WPM/scene estimate — that is exactly the v5 failure where a 70.8s
	// transcript estimate was sealed as a 49.002s clip's playback window. A
	// clip whose duration was never resolved keeps failing closed below.
	if clip.DurationUS > 0 {
		return 0, clip.DurationUS
	}
	return 0, 0
}

// sceneVisualDurationUS totals the materialized visual span of every clip in
// the scene (the same windows sealed into VideoSegments), or 0 when no clip
// carries a usable window.
func sceneVisualDurationUS(scene contract.Scene, intents []audio.AudioIntent) int64 {
	clips := scene.Clips
	if len(clips) == 0 && scene.Clip != nil {
		clips = []*contract.ClipReference{scene.Clip}
	}
	var total int64
	for _, clip := range clips {
		if clip == nil || clip.UsedAsStock() {
			continue
		}
		if _, durationUS := clipVisualWindowUS(clip, intents); durationUS > 0 {
			total += durationUS
		}
	}
	return total
}
