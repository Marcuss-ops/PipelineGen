package audio

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ClipStartWindow is one real visual clip placement on the canonical timeline.
// It is the single timing surface the clip-start SFX and light-leak selectors
// consume. The audio-only compiler strips video windows from the timeline so a
// long evidence clip never stretches the narration; this projection keeps the
// real visual starts available to the effect selectors without re-introducing
// those windows into the audio timeline (CF-01).
type ClipStartWindow struct {
	SceneID        string
	SceneIndex     int
	PlacementIndex int
	AssetID        string
	StartUS        int64
	EndUS          int64
	// Freeze marks a synthetic freeze tail (never a real cut).
	Freeze bool
}

// postSegmentScenePrefix mirrors finaljob.finalJobPostSegmentScenePrefix. The
// audio package cannot import finaljob (that would be an import cycle), so the
// wire prefix is owned here once and asserted by a test.
const postSegmentScenePrefix = "finaljob-post-segment-"

// usToSFXMS converts a microsecond clip start to the millisecond SFX placement
// grid by rounding to the nearest millisecond. The canonical timeline can
// start a clip at a non-multiple of 1000us (41667us, 41666us...). Dropping
// those clips silently was the CF-01 root cause; rounding keeps the cue on the
// cut within half a millisecond.
func usToSFXMS(us int64) int64 {
	if us < 0 {
		return 0
	}
	return (us + 500) / 1000
}

// clipStartExclusion records why an automatic clip-start effect was not
// emitted. It keeps automatic exclusions observable instead of silently
// dropping windows.
type clipStartExclusion struct {
	SceneID        string
	PlacementIndex int
	AssetID        string
	Reason         string
}

// buildClipStartWindow is the single pure intersection owner for both the
// timeline projection and the resolved-scene projection. It returns the
// window clamped to the clip, segment and timeline ends, or an exclusion
// reason when no positive quantized window survives.
func buildClipStartWindow(sceneID string, sceneIndex, placementIndex int, segmentStartUS, segmentDurationUS, timelineDurationUS int64, clip audio.VideoSegment) (ClipStartWindow, string) {
	assetID := strings.TrimSpace(clip.AssetID)
	if assetID == "" {
		return ClipStartWindow{}, "empty_asset"
	}
	if clip.TimelineOffsetUS < 0 {
		return ClipStartWindow{}, "negative_offset"
	}
	if segmentDurationUS > 0 && clip.TimelineOffsetUS >= segmentDurationUS {
		return ClipStartWindow{}, "offset_past_segment"
	}
	startUS := segmentStartUS + clip.TimelineOffsetUS
	durationUS := clip.TimelineDurationUS
	if durationUS <= 0 {
		durationUS = clip.SourceDurationUS
	}
	if durationUS <= 0 && segmentDurationUS > 0 {
		durationUS = segmentDurationUS - clip.TimelineOffsetUS
	}
	if durationUS <= 0 {
		return ClipStartWindow{}, "empty_duration"
	}
	endUS := startUS + durationUS
	segmentEndUS := startUS + durationUS
	if segmentDurationUS > 0 {
		segmentEndUS = segmentStartUS + segmentDurationUS
		if endUS > segmentEndUS {
			endUS = segmentEndUS
		}
	}
	if timelineDurationUS > 0 && endUS > timelineDurationUS {
		endUS = timelineDurationUS
	}
	if endUS <= startUS {
		return ClipStartWindow{}, "empty_intersection"
	}
	quantStartUS := usToSFXMS(startUS) * 1000
	if quantStartUS < startUS && quantStartUS+1000 > endUS {
		return ClipStartWindow{}, "rounded_start_reaches_end"
	}
	if quantStartUS >= endUS {
		return ClipStartWindow{}, "rounded_start_at_end"
	}
	if timelineDurationUS > 0 && quantStartUS >= timelineDurationUS {
		return ClipStartWindow{}, "timeline_end"
	}
	return ClipStartWindow{
		SceneID:        sceneID,
		SceneIndex:     sceneIndex,
		PlacementIndex: placementIndex,
		AssetID:        assetID,
		StartUS:        startUS,
		EndUS:          endUS,
		Freeze:         clip.Freeze,
	}, ""
}

// OccurrenceKey returns the stable identity of this visual placement across
// plan, receipt and event matching.
func (w ClipStartWindow) OccurrenceKey(language string) string {
	return strings.Join([]string{
		strings.TrimSpace(language),
		strings.TrimSpace(w.SceneID),
		strings.TrimSpace(w.AssetID),
		fmt.Sprintf("%d", w.PlacementIndex),
	}, ":")
}

// ClipStartWindowsFromTimeline builds the visual clip-start list from a
// timeline that still carries its video segments.
func ClipStartWindowsFromTimeline(timeline audio.CanonicalTimeline) []ClipStartWindow {
	windows := make([]ClipStartWindow, 0)
	for _, segment := range timeline.Segments {
		for i, clip := range segment.EffectiveVideoSegments() {
			w, reason := buildClipStartWindow(segment.ID, segment.Index, i, segment.TimelineStartUS, segment.DurationUS, timeline.DurationUS, clip)
			if reason != "" {
				continue
			}
			windows = append(windows, w)
		}
	}
	return windows
}

// VisualClipStartsForTimeline resolves the real visual clip starts that match a
// compiled canonical timeline. The timeline itself is authoritative for scene
// starts and durations; the visual segments are recovered from the resolved
// scenes (including the post-segment coda fallback used by the local final
// assembler) so the audio-only timeline stays VO-governed while the effect
// selectors still see every real cut.
func VisualClipStartsForTimeline(timeline audio.CanonicalTimeline, result contract.GenerateResult, language contract.Language) ([]ClipStartWindow, error) {
	if len(timeline.Segments) == 0 {
		return nil, nil
	}
	resolved := result.ResolvedScenes
	if len(resolved) == 0 {
		var err error
		resolved, err = ResolvedScenesFor(result, language, true)
		if err != nil {
			return nil, err
		}
	}
	byID := make(map[string]contract.ResolvedScene, len(resolved))
	for _, scene := range resolved {
		byID[strings.TrimSpace(scene.ID)] = scene
	}
	windows := make([]ClipStartWindow, 0)
	for _, segment := range timeline.Segments {
		videos := segment.EffectiveVideoSegments()
		visualID := segment.ID
		if len(videos) == 0 {
			if rs, ok := byID[strings.TrimSpace(segment.ID)]; ok {
				videos = resolvedSceneVideos(rs)
				visualID = segment.ID
			}
		}
		if len(videos) == 0 {
			postID := postSegmentScenePrefix + strings.TrimSpace(segment.ID)
			if rs, ok := byID[postID]; ok {
				if postVideos := resolvedSceneVideos(rs); len(postVideos) > 0 {
					videos = postVideos
					visualID = postID
				}
			}
		}
		if len(videos) == 0 {
			continue
		}
		for i, clip := range videos {
			w, reason := buildClipStartWindow(visualID, segment.Index, i, segment.TimelineStartUS, segment.DurationUS, timeline.DurationUS, clip)
			if reason != "" {
				continue
			}
			windows = append(windows, w)
		}
	}
	return windows, nil
}

func resolvedSceneVideos(scene contract.ResolvedScene) []audio.VideoSegment {
	if len(scene.VideoSegments) > 0 {
		return append([]audio.VideoSegment(nil), scene.VideoSegments...)
	}
	if strings.TrimSpace(scene.Video.AssetID) != "" {
		video := scene.Video
		if video.TimelineDurationUS == 0 {
			video.TimelineDurationUS = scene.DurationUS
		}
		return []audio.VideoSegment{video}
	}
	return nil
}

// VerifyClipStartSFXCoverage fails closed when clip-start SFX are requested but
// an eligible real clip received no cue. It reports every uncovered clip with
// its scene and timeline position instead of letting the run succeed with a
// silent audio plan (CF-01). When neither the explicit lane nor a policy lane
// is requested, no coverage is required.
func VerifyClipStartSFXCoverage(windows []ClipStartWindow, cues []scriptpkg.ClipStartSoundEffectIntent, policies map[string]scriptpkg.GroupSFXPolicy, legacyRandom bool, intents []scriptpkg.SoundEffectIntent) error {
	policy, configured := policies["clips"]
	if !configured {
		policy, configured = policies["default"]
	}
	policyActive := configured && strings.TrimSpace(policy.Mode) != "none"
	explicit := make(map[string]struct{}, len(cues))
	for _, cue := range cues {
		explicit[strings.TrimSpace(cue.ClipID)] = struct{}{}
	}
	if !policyActive && !legacyRandom && len(explicit) == 0 {
		return nil
	}
	coveredAt := make(map[int64]int, len(intents))
	for _, intent := range intents {
		coveredAt[intent.AtMS]++
	}
	var missing []string
	for _, w := range windows {
		if w.Freeze || strings.TrimSpace(w.AssetID) == "" {
			continue
		}
		clipID := strings.TrimSpace(w.AssetID)
		if len(explicit) > 0 {
			if _, pinned := explicit[clipID]; !pinned && !policyActive && !legacyRandom {
				continue
			}
		}
		atMS := usToSFXMS(w.StartUS)
		if coveredAt[atMS] > 0 {
			coveredAt[atMS]--
			continue
		}
		missing = append(missing, fmt.Sprintf("%s@%dms (scene %s placement %d)", clipID, atMS, w.SceneID, w.PlacementIndex))
	}
	if len(missing) > 0 {
		return fmt.Errorf("clip-start SFX requested but %d eligible clip(s) received no cue: %s", len(missing), strings.Join(missing, ", "))
	}
	return nil
}

// ClipStartUSForMS converts a millisecond SFX placement back to the canonical
// microsecond grid used by compiled audio events.
func ClipStartUSForMS(ms int64) int64 { return ms * 1000 }

// ClipStartUSRounded returns the canonical microsecond placement actually
// used by an SFX intent derived from a microsecond cut start.
func ClipStartUSRounded(startUS int64) int64 { return usToSFXMS(startUS) * 1000 }
